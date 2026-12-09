package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/i18n"
	"github.com/matheusmota/aish/internal/mcpbridge"
	"github.com/matheusmota/aish/internal/ptyx"
	"github.com/matheusmota/aish/internal/sandbox"
	"github.com/matheusmota/aish/internal/settings"
	"github.com/matheusmota/aish/internal/shellenv"
	"github.com/matheusmota/aish/internal/terminal"
)

const (
	agentScrollback    = 2000
	agentReadDrainWait = time.Second // wait for the PTY reader after the process exited
	agentInterruptWait = time.Second // grace between SIGINT and kill on Ctrl+C escalation
)

// AgentState is the lifecycle state of an agent session inside a tab.
type AgentState int

const (
	AgentActive AgentState = iota
	AgentSuspended
)

// AgentSession is one local agent process (with its own virtual screen) attached to a tab.
type AgentSession struct {
	ID     int
	Name   string // profile name: keys MCP, conversation continuation and ResetInvoked, never renamed
	Engine *terminal.Engine

	// DisplayName is the label shown to the user (list, tooltip, session bar, tab title, shell notices). It starts
	// as the profile name, made unique in the tab, and can be renamed. Guarded by the owning TabSession.mu.
	DisplayName string

	pty          *ptyx.Session
	bridge       *mcpbridge.Bridge
	cancel       context.CancelFunc
	cleanup      func()
	sandboxClose func() error
	state        AgentState // guarded by the owning TabSession.mu

	once sync.Once

	cmd          terminal.AtCommand
	continuation bool
	startedAt    time.Time
}

// noConversationMarkers are phrases agent CLIs print when asked to continue a conversation that does not exist.
var noConversationMarkers = []string{"no conversation found", "no previous session", "no sessions found", "no session found", "nothing to resume"}

// failedContinuation reports whether the agent was started as a continuation, ended right away and said there
// was nothing to continue (for example after the previous session was interrupted before any conversation).
func failedContinuation(ag *AgentSession, screen string) bool {
	if !ag.continuation || time.Since(ag.startedAt) > 15*time.Second {
		return false
	}
	screen = strings.ToLower(screen)
	for _, m := range noConversationMarkers {
		if strings.Contains(screen, m) {
			return true
		}
	}
	return false
}

// AgentInfo is the render-safe summary of an agent session.
type AgentInfo struct {
	ID          int
	Name        string // profile name
	DisplayName string
	Suspended   bool
	Foreground  bool
	Color       color.NRGBA // stable per session, from a palette that excludes the state colors
}

// kill forcibly ends the process (resuming it first when stopped) without blocking the caller.
func (a *AgentSession) kill() {
	if a.cancel != nil {
		a.cancel()
	}
	if a.pty != nil {
		_ = a.pty.Kill()
		go func() { _ = a.pty.Close() }()
	}
}

// shutdown synchronously releases every resource of the session; safe to call more than once.
func (a *AgentSession) shutdown() {
	a.once.Do(func() {
		if a.cancel != nil {
			a.cancel()
		}
		if a.pty != nil {
			_ = a.pty.Kill()
			_ = a.pty.Close()
		}
		if a.sandboxClose != nil {
			_ = a.sandboxClose()
		}
		if a.bridge != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = a.bridge.Close(ctx)
			cancel()
		}
		if a.cleanup != nil {
			a.cleanup()
		}
		if a.Engine != nil {
			_ = a.Engine.Close()
		}
	})
}

// resolveDefaultAgent picks the default agent from server config, settings.json, or agents.json
// without hardcoding any vendor name in the UI layer.
func resolveDefaultAgent(serverDefault, configDir string, profiles *config.ProfileRegistry) string {
	if s := strings.TrimSpace(serverDefault); s != "" {
		return s
	}
	if configDir != "" {
		if pref, ok := settings.GetString(configDir, "default_agent"); ok && strings.TrimSpace(pref) != "" {
			return strings.TrimSpace(pref)
		}
	}
	if profiles != nil {
		if d := strings.TrimSpace(profiles.DefaultAgent); d != "" {
			return d
		}
		if names := profiles.Names(); len(names) > 0 {
			return names[0]
		}
	}
	return ""
}

func (s *TabSession) agentNames() []string {
	if s.deps.Profiles == nil {
		return nil
	}
	return s.deps.Profiles.Names()
}

// ViewEngine returns the engine that owns the viewport: the foreground agent's screen or the SSH shell.
func (s *TabSession) ViewEngine() *terminal.Engine {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fg != nil {
		return s.fg.Engine
	}
	return s.Engine
}

// AgentsSnapshot lists the agent sessions of this tab in creation order.
func (s *TabSession) AgentsSnapshot() []AgentInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AgentInfo, 0, len(s.agents))
	for _, a := range s.agents {
		out = append(out, AgentInfo{ID: a.ID, Name: a.Name, DisplayName: a.DisplayName, Suspended: a.state == AgentSuspended, Foreground: a == s.fg, Color: sessionColor(a.ID)})
	}
	return out
}

func (s *TabSession) shellWrite(text string) {
	_, _ = s.Engine.Write([]byte(text))
}

// launchAgent runs off the UI thread: bridge startup, workspace/MCP config, executable lookup, PTY spawn,
// output pumping, and cleanup.
func (s *TabSession) launchAgent(cmd terminal.AtCommand) {
	s.mu.Lock()
	client := s.sshClient
	cols, rows := s.cols, s.rows
	server := s.Server
	s.mu.Unlock()

	if client == nil || client.IsClosed() {
		s.Router.OnAgentExited()
		s.shellWrite("\r\n\x1b[31m[aish: " + i18n.T("agent.err.notconnected") + "]\x1b[0m\r\n")
		s.invalidate()
		return
	}

	agentName := strings.TrimSpace(cmd.Agent)
	if agentName == "" {
		agentName = resolveDefaultAgent(server.DefaultAgent, s.deps.Paths.Dir, s.deps.Profiles)
	}

	agentCtx, agentCancel := context.WithCancel(s.tabCtx)
	bridge, err := mcpbridge.New(mcpbridge.Config{
		Remote:    client,
		Safety:    s.Safety,
		Workspace: s.Workspace,
		AgentName: agentName,
		GetPWD:    s.Engine.PWD,
	})
	if err != nil {
		agentCancel()
		s.finishAgentWithError(i18n.T("agent.err.bridge", err))
		return
	}
	if err := bridge.StartHTTP(); err != nil {
		agentCancel()
		s.finishAgentWithError(i18n.T("agent.err.bridgestart", err))
		return
	}

	exePath, _ := os.Executable()
	wsCtx := config.WorkspaceContext{
		ServerName:          server.Name,
		ServerHost:          server.Host,
		ServerPort:          server.Port,
		ServerUser:          server.Username,
		RemoteCWD:           s.Engine.PWD(),
		ReadOnly:            !s.Safety.IsWriteAllowed(),
		RecentTerminalLines: s.Engine.RecentLines(config.MaxWorkspaceTerminalLines),
	}

	resolved, err := s.Workspace.PrepareInvocation(s.deps.Profiles, agentName, wsCtx, config.InvocationParams{
		Prompt:     cmd.Prompt,
		MCPURL:     bridge.URL(),
		MCPToken:   bridge.Token(),
		AishBinary: exePath,
	})
	if err != nil {
		_ = bridge.Close(context.Background())
		agentCancel()
		s.finishAgentWithError(i18n.T("agent.err.profile", agentName, err))
		return
	}
	cleanup := resolved.Cleanup

	exe, lookErr := shellenv.Default.LookPath(resolved.Command)
	if lookErr != nil {
		_ = bridge.Close(context.Background())
		agentCancel()
		if cleanup != nil {
			cleanup()
		}
		s.finishAgentWithError(agentNotFoundMessage(resolved.Command, lookErr))
		return
	}

	modeName := i18n.T("mode.read")
	if s.Safety.IsWriteAllowed() {
		modeName = i18n.T("mode.edit")
	}
	s.shellWrite(fmt.Sprintf("\r\n\x1b[38;2;59;130;246m[aish → @%s (%s)]\x1b[0m %s\r\n", resolved.ProfileName, modeName, cmd.Prompt))

	sbPlan, sbErr := sandbox.Build(sandbox.Spec{
		Level:        sandbox.Level(resolved.Sandbox),
		ProfileName:  resolved.ProfileName,
		Command:      exe,
		Args:         resolved.Args,
		Dir:          s.Workspace.Dir(),
		Env:          shellenv.Default.Env(resolved.Env),
		ConfigDir:    s.deps.Paths.Dir,
		WritableDirs: resolved.WritableDirs,
	})
	if sbErr != nil {
		_ = bridge.Close(context.Background())
		agentCancel()
		if cleanup != nil {
			cleanup()
		}
		s.finishAgentWithError(i18n.T("agent.err.spawn", resolved.Command, sbErr))
		return
	}
	for _, warn := range sbPlan.Warnings {
		s.shellWrite("\x1b[33m[aish: " + warn + "]\x1b[0m\r\n")
	}

	ptySess, err := ptyx.Spawn(agentCtx, ptyx.SpawnOptions{
		Command:     sbPlan.Command,
		Args:        sbPlan.Args,
		Dir:         s.Workspace.Dir(),
		Env:         sbPlan.Env,
		Cols:        cols,
		Rows:        rows,
		SysProcAttr: sbPlan.SysProcAttr,
		PostStart:   sbPlan.PostStart,
	})
	if err != nil {
		if sbPlan.Close != nil {
			_ = sbPlan.Close()
		}
		_ = bridge.Close(context.Background())
		agentCancel()
		if cleanup != nil {
			cleanup()
		}
		s.finishAgentWithError(i18n.T("agent.err.spawn", resolved.Command, err))
		return
	}

	eng := terminal.NewEngine(cols, rows, agentScrollback)
	eng.SetOnDirty(s.deps.Invalidate)
	ag := &AgentSession{
		Name: resolved.ProfileName,
		cmd:  cmd, continuation: resolved.IsContinuation, startedAt: time.Now(),
		Engine:       eng,
		pty:          ptySess,
		bridge:       bridge,
		cancel:       agentCancel,
		cleanup:      cleanup,
		sandboxClose: sbPlan.Close,
	}
	eng.SetResponseWriter(func(b []byte) { _, _ = ptySess.Write(b) })

	s.mu.Lock()
	s.nextAgentID++
	ag.ID = s.nextAgentID
	ag.DisplayName = uniqueAgentName(ag.Name, s.agentDisplayNamesLocked())
	s.agents = append(s.agents, ag)
	s.fg = ag
	s.mu.Unlock()
	s.Router.AttachAgent()
	s.invalidate()

	s.runAgent(ag)
}

// runAgent pumps PTY output into the agent's screen and finalizes the session when it ends. It returns
// even when the PTY never reports EOF after the process exits.
func (s *TabSession) runAgent(ag *AgentSession) {
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 16*1024)
		for {
			n, err := ag.pty.Read(buf)
			if n > 0 {
				_, _ = ag.Engine.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()

	select {
	case <-ag.pty.Done():
		select {
		case <-readDone:
		case <-time.After(agentReadDrainWait):
		}
	case <-readDone:
		select {
		case <-ag.pty.Done():
		case <-time.After(2 * time.Second):
			ag.kill()
		}
	}

	if failedContinuation(ag, strings.Join(ag.Engine.RecentLines(s.rowsSnapshot()), "\n")) && s.tabCtx.Err() == nil {
		// Nothing to continue: forget the earlier run and start a fresh session instead of leaving the error on screen.
		s.Workspace.ResetInvoked(ag.Name)
		s.finishAgentQuiet(ag)
		s.launchAgent(ag.cmd)
		return
	}
	s.finishAgent(ag)
}

// finishAgent releases the session, copies its last visible output into the shell scrollback, and
// returns input to the SSH shell when it was the foreground agent.
func (s *TabSession) finishAgent(ag *AgentSession) { s.finishAgentOpt(ag, false) }

// finishAgentQuiet releases the session without echoing its output or a footer into the shell.
func (s *TabSession) finishAgentQuiet(ag *AgentSession) { s.finishAgentOpt(ag, true) }

func (s *TabSession) finishAgentOpt(ag *AgentSession, quiet bool) {
	lines := ag.Engine.RecentLines(int(s.rowsSnapshot()))
	ag.shutdown()

	s.mu.Lock()
	wasFG := s.fg == ag
	if wasFG {
		s.fg = nil
	}
	for i, a := range s.agents {
		if a == ag {
			s.agents = append(s.agents[:i], s.agents[i+1:]...)
			break
		}
	}
	s.mu.Unlock()

	if wasFG {
		s.Router.OnAgentExited()
	}
	if s.tabCtx.Err() != nil || quiet {
		return
	}

	var sb strings.Builder
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		sb.WriteString("\r\n" + l)
	}
	s.shellWrite(sb.String())
	s.shellWrite("\r\n\x1b[90m[aish: " + i18n.T("agent.footer", s.displayName(ag)) + "]\x1b[0m\r\n")
	s.invalidate()
}

func (s *TabSession) rowsSnapshot() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rows <= 0 {
		return terminal.DefaultRows
	}
	return s.rows
}

func (s *TabSession) finishAgentWithError(msg string) {
	s.Router.OnAgentExited()
	s.shellWrite("\r\n\x1b[31m[aish: " + msg + "]\x1b[0m\r\n")
	s.invalidate()
}

func agentNotFoundMessage(command string, err error) string {
	var nf *shellenv.NotFoundError
	if errors.As(err, &nf) {
		return i18n.T("agent.err.notfound", command)
	}
	return i18n.T("agent.err.spawn", command, err)
}

// WheelToAgent forwards a wheel scroll (lines > 0 scrolls up, 1 line per notch) to the foreground agent when it
// runs on the alternate screen, where the emulator keeps no history. It reports whether the agent took it.
func (s *TabSession) WheelToAgent(lines, col, row int) bool {
	s.mu.Lock()
	fg := s.fg
	s.mu.Unlock()
	if fg == nil || fg.pty == nil || !fg.Engine.IsAltScreen() {
		return false
	}
	if col < 0 {
		col = 0
	}
	if row < 0 {
		row = 0
	}
	notches := lines
	tracking, sgr := fg.Engine.MouseReporting()
	if b := terminal.WheelBytes(notches, col, row, 1, tracking, sgr); len(b) > 0 {
		_, _ = fg.pty.Write(b)
	}
	return true
}

// StopAgent ends the foreground agent, if any.
func (s *TabSession) StopAgent() {
	s.mu.Lock()
	fg := s.fg
	s.mu.Unlock()
	if fg != nil {
		fg.kill()
	}
}

// EndAgent ends the agent session with the given id (foreground or suspended).
func (s *TabSession) EndAgent(id int) {
	if ag := s.agentByID(id); ag != nil {
		ag.kill()
	}
}

func (s *TabSession) agentByID(id int) *AgentSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.agents {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// SuspendAgent pauses the foreground agent and gives the viewport back to the SSH shell. The SSH
// connection and the agent's screen are preserved.
func (s *TabSession) SuspendAgent() {
	s.mu.Lock()
	ag := s.fg
	if ag == nil {
		s.mu.Unlock()
		return
	}
	ag.state = AgentSuspended
	s.fg = nil
	s.mu.Unlock()

	_ = ag.pty.Suspend() // unsupported on Windows: the agent then only detaches and keeps running
	s.Router.DetachAgent()
	s.shellWrite("\r\n\x1b[90m[aish: " + i18n.T("agent.suspended", s.displayName(ag)) + "]\x1b[0m\r\n")
	s.invalidate()
}

// ResumeAgent brings a suspended agent back to the foreground (suspending any current foreground agent).
func (s *TabSession) ResumeAgent(id int) {
	ag := s.agentByID(id)
	if ag == nil {
		return
	}
	s.mu.Lock()
	if s.fg == ag {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	if s.fg != nil {
		s.SuspendAgent()
	}

	s.mu.Lock()
	ag.state = AgentActive
	s.fg = ag
	cols, rows := s.cols, s.rows
	s.mu.Unlock()

	_ = ag.pty.Resume()
	_ = ag.pty.Resize(cols, rows)
	ag.Engine.Resize(cols, rows)
	s.Router.AttachAgent()
	s.invalidate()
}

// escalateForeground handles a repeated Ctrl+C: interrupt the foreground agent, then kill it if it stays alive.
func (s *TabSession) escalateForeground() {
	s.mu.Lock()
	ag := s.fg
	s.mu.Unlock()
	if ag == nil {
		return
	}
	go func() {
		_ = ag.pty.Interrupt()
		select {
		case <-ag.pty.Done():
		case <-time.After(agentInterruptWait):
			ag.kill()
		}
	}()
}

// ErrAgentNameEmpty and ErrAgentNameInUse are the reasons RenameAgent refuses a name.
var (
	ErrAgentNameEmpty = errors.New("agent session name is empty")
	ErrAgentNameInUse = errors.New("agent session name is already used in this connection")
)

// uniqueAgentName returns base when no used name equals it (ignoring case), otherwise "base N" with the lowest N
// not in use: agy, agy 1, agy 2.
func uniqueAgentName(base string, used []string) string {
	taken := make(map[string]bool, len(used))
	for _, u := range used {
		taken[strings.ToLower(strings.TrimSpace(u))] = true
	}
	if !taken[strings.ToLower(base)] {
		return base
	}
	for n := 1; ; n++ {
		if cand := fmt.Sprintf("%s %d", base, n); !taken[strings.ToLower(cand)] {
			return cand
		}
	}
}

// agentDisplayNamesLocked lists the display names of the tab sessions. The caller holds s.mu.
func (s *TabSession) agentDisplayNamesLocked() []string {
	out := make([]string, 0, len(s.agents))
	for _, a := range s.agents {
		out = append(out, a.DisplayName)
	}
	return out
}

// displayName returns the current display name of the session.
func (s *TabSession) displayName(ag *AgentSession) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ag.DisplayName
}

// RenameAgent renames the agent session with the given id. The name is trimmed; an empty name or one used by
// another session of the same connection (ignoring case) is refused. Keeping the session's own name is accepted.
// Only the label changes: the session, its state and its profile are untouched.
func (s *TabSession) RenameAgent(id int, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrAgentNameEmpty
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var target *AgentSession
	for _, a := range s.agents {
		if a.ID == id {
			target = a
			continue
		}
		if strings.EqualFold(strings.TrimSpace(a.DisplayName), name) {
			return ErrAgentNameInUse
		}
	}
	if target == nil {
		return fmt.Errorf("agent session %d not found", id)
	}
	target.DisplayName = name
	return nil
}
