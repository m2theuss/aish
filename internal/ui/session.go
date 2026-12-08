package ui

import (
	"context"
	"errors"
	"github.com/matheusmota/aish/internal/i18n"
	"io"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/matheusmota/aish/internal/clipimage"
	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/mcpbridge"
	"github.com/matheusmota/aish/internal/sshx"
	"github.com/matheusmota/aish/internal/terminal"
	"github.com/matheusmota/aish/internal/vault"
)

// SessionState describes the live connection state of a tab.
type SessionState int

const (
	SessionConnecting SessionState = iota
	SessionConnected
	SessionDisconnected
	SessionError
)

// PendingTOFU represents an in-flight SSH host-key verification awaiting user confirmation.
type PendingTOFU struct {
	Prompt sshx.HostKeyPrompt
	reply  chan bool
	once   sync.Once
}

// Resolve answers the TOFU prompt without blocking the UI thread.
func (p *PendingTOFU) Resolve(accept bool) {
	if p == nil {
		return
	}
	p.once.Do(func() {
		p.reply <- accept
	})
}

// PendingApproval represents an in-flight 1-click MCP command/sudo confirmation awaiting user input.
type PendingApproval struct {
	Req               mcpbridge.ApprovalRequest
	DefaultSudoSecret string
	reply             chan mcpbridge.ApprovalDecision
	once              sync.Once
}

// Resolve answers the 1-click MCP approval banner without blocking the UI thread.
func (p *PendingApproval) Resolve(approved bool, sudoPassword string) {
	if p == nil {
		return
	}
	p.once.Do(func() {
		p.reply <- mcpbridge.ApprovalDecision{
			Approved:     approved,
			SudoPassword: sudoPassword,
		}
	})
}

// SessionDeps injects persistent stores and the window invalidation callback into a TabSession.
type SessionDeps struct {
	Paths      config.AppPaths
	Profiles   *config.ProfileRegistry
	Vault      vault.Vault
	Invalidate func()
}

// TabSession orchestrates the multiplexed SSH shell, VT100 terminal, ephemeral AI workspace,
// loopback MCP bridge, and native local PTY for one open tab.
type TabSession struct {
	ID     string
	Server config.ServerEntry

	Engine    *terminal.Engine
	Router    *terminal.InputRouter
	Workspace *config.TabWorkspace
	Safety    *mcpbridge.SafetyGate

	deps       SessionDeps
	tabCtx     context.Context
	tabCancel  context.CancelFunc
	approvalMu sync.Mutex

	mu              sync.Mutex
	state           SessionState
	errMsg          string
	cols            int
	rows            int
	connCancel      context.CancelFunc
	sshClient       *sshx.Client
	shell           *sshx.ShellSession
	pendingTOFU     *PendingTOFU
	pendingApproval *PendingApproval

	agents          []*AgentSession
	fg              *AgentSession // foreground agent; nil means the SSH shell owns the viewport
	nextAgentID     int
	imageReader     clipimage.Reader // clipboard image source, replaced by a fake in tests
	lastTextPaste   time.Time        // last time the window system delivered clipboard text
	notice          string           // transient message over the terminal
	noticeUntil     time.Time
	validationShown bool // last Enter on an incomplete @ line; shows the localized validation hint
}

// NewTabSession initializes a tab session and immediately begins connecting asynchronously.
func NewTabSession(id string, server config.ServerEntry, deps SessionDeps) (*TabSession, error) {
	ws, err := config.NewTabWorkspace(id)
	if err != nil {
		return nil, err
	}
	if deps.Invalidate == nil {
		deps.Invalidate = func() {}
	}

	eng := terminal.NewEngine(terminal.DefaultCols, terminal.DefaultRows, terminal.DefaultScrollbackLines)
	eng.SetOnDirty(deps.Invalidate)

	tabCtx, tabCancel := context.WithCancel(context.Background())
	s := &TabSession{
		ID:          id,
		Server:      server,
		Engine:      eng,
		Router:      terminal.NewInputRouter(eng),
		Workspace:   ws,
		deps:        deps,
		tabCtx:      tabCtx,
		tabCancel:   tabCancel,
		state:       SessionConnecting,
		imageReader: clipimage.Default(),
		cols:        terminal.DefaultCols,
		rows:        terminal.DefaultRows,
	}
	s.Safety = mcpbridge.NewSafetyGate(s.confirmMCPAction)
	eng.SetResponseWriter(s.writeShellReply)
	s.Router.SetAgentNames(s.agentNames)

	s.StartConnect()
	return s, nil
}

// writeShellReply forwards emulator query replies (DSR, DA, OSC) of the shell engine to the SSH shell.
// Agent engines reply to their own PTY.
func (s *TabSession) writeShellReply(reply []byte) {
	s.mu.Lock()
	sh := s.shell
	s.mu.Unlock()
	if sh != nil {
		_, _ = sh.Write(reply)
	}
}

// StartConnect initiates (or retries) the SSH connection in a background goroutine.
func (s *TabSession) StartConnect() {
	s.mu.Lock()
	if s.tabCtx.Err() != nil {
		s.mu.Unlock()
		return
	}
	if s.connCancel != nil {
		s.connCancel()
	}
	oldShell := s.shell
	oldClient := s.sshClient
	s.shell = nil
	s.sshClient = nil
	s.pendingTOFU = nil
	s.state = SessionConnecting
	s.errMsg = ""

	connCtx, connCancel := context.WithCancel(s.tabCtx)
	s.connCancel = connCancel
	cols, rows := s.cols, s.rows
	server := s.Server
	s.mu.Unlock()

	if oldShell != nil {
		_ = oldShell.Close()
	}
	if oldClient != nil {
		_ = oldClient.Close()
	}

	s.invalidate()
	go s.connectLoop(connCtx, server, cols, rows)
}

func (s *TabSession) connectLoop(ctx context.Context, server config.ServerEntry, cols, rows int) {
	var secret vault.Secret
	useSystem := server.AuthMethod == config.AuthSystemKeys || server.CredentialRef == ""
	if server.CredentialRef != "" && server.AuthMethod != config.AuthSystemKeys {
		var err error
		secret, err = s.deps.Vault.Get(server.CredentialRef)
		if err != nil {
			s.failConnect(ctx, i18n.T("conn.vault", err))
			return
		}
	}

	client, err := sshx.Connect(ctx, sshx.ConnectConfig{
		Host:           server.Host,
		Port:           server.Port,
		Username:       server.Username,
		Secret:         secret,
		UseSystemKeys:  useSystem,
		KeyPath:        server.KeyPath,
		KnownHostsPath: s.deps.Paths.KnownHostsPath(),
		HostKeyConfirm: func(prompt sshx.HostKeyPrompt) (bool, error) {
			return s.awaitTOFU(ctx, prompt)
		},
		OnDisconnect: func(discErr error) {
			s.onRemoteDisconnect(ctx, discErr)
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		s.failConnect(ctx, authErrorMessage(err))
		return
	}

	s.mu.Lock()
	if ctx.Err() != nil {
		s.mu.Unlock()
		_ = client.Close()
		return
	}
	curCols, curRows := s.cols, s.rows
	if curCols > 0 {
		cols = curCols
	}
	if curRows > 0 {
		rows = curRows
	}
	s.mu.Unlock()

	shell, err := client.OpenShell(sshx.ShellOptions{
		Term: "xterm-256color",
		Cols: cols,
		Rows: rows,
	})
	if err != nil {
		_ = client.Close()
		s.failConnect(ctx, i18n.T("conn.shell", err))
		return
	}

	s.mu.Lock()
	if ctx.Err() != nil {
		s.mu.Unlock()
		_ = shell.Close()
		_ = client.Close()
		return
	}
	s.sshClient = client
	s.shell = shell
	s.state = SessionConnected
	s.errMsg = ""
	s.mu.Unlock()
	s.invalidate()

	// Seed initial remote $HOME without remote footprint.
	go func() {
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		res, probeErr := client.Exec(probeCtx, sshx.ExecOptions{
			Command:        `printf %s "$HOME"`,
			Timeout:        5 * time.Second,
			MaxOutputBytes: 1024,
		})
		if probeErr == nil && res.ExitCode == 0 {
			if home := strings.TrimSpace(res.Stdout); strings.HasPrefix(home, "/") {
				s.Engine.SetHomeDir(home)
				s.invalidate()
			}
		}
	}()

	go s.pumpSSHStream(ctx, shell.Stdout())
	go s.pumpSSHStream(ctx, shell.Stderr())

	waitErr := shell.Wait()
	if ctx.Err() == nil {
		s.onRemoteDisconnect(ctx, waitErr)
	}
}

func (s *TabSession) pumpSSHStream(ctx context.Context, r io.Reader) {
	if r == nil {
		return
	}
	buf := make([]byte, 16*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			_, _ = s.Engine.Write(buf[:n])
		}
		if err != nil || ctx.Err() != nil {
			return
		}
	}
}

func (s *TabSession) awaitTOFU(ctx context.Context, prompt sshx.HostKeyPrompt) (bool, error) {
	pending := &PendingTOFU{
		Prompt: prompt,
		reply:  make(chan bool, 1),
	}
	s.mu.Lock()
	s.pendingTOFU = pending
	s.mu.Unlock()
	s.invalidate()

	defer func() {
		s.mu.Lock()
		if s.pendingTOFU == pending {
			s.pendingTOFU = nil
		}
		s.mu.Unlock()
		s.invalidate()
	}()

	select {
	case accept := <-pending.reply:
		return accept, nil
	case <-ctx.Done():
		return false, ctx.Err()
	case <-s.tabCtx.Done():
		return false, s.tabCtx.Err()
	}
}

func (s *TabSession) confirmMCPAction(ctx context.Context, req mcpbridge.ApprovalRequest) (mcpbridge.ApprovalDecision, error) {
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()

	defaultSudo := ""
	if req.Kind == mcpbridge.ApprovalSudo && s.Server.AuthMethod == config.AuthPassword {
		if sec, err := s.deps.Vault.Get(s.Server.CredentialRef); err == nil && sec.Kind == vault.KindPassword {
			defaultSudo = sec.Password
		}
	}

	pending := &PendingApproval{
		Req:               req,
		DefaultSudoSecret: defaultSudo,
		reply:             make(chan mcpbridge.ApprovalDecision, 1),
	}

	s.mu.Lock()
	s.pendingApproval = pending
	s.mu.Unlock()
	s.invalidate()

	defer func() {
		s.mu.Lock()
		if s.pendingApproval == pending {
			s.pendingApproval = nil
		}
		s.mu.Unlock()
		s.invalidate()
	}()

	select {
	case dec := <-pending.reply:
		return dec, nil
	case <-ctx.Done():
		return mcpbridge.ApprovalDecision{}, ctx.Err()
	case <-s.tabCtx.Done():
		return mcpbridge.ApprovalDecision{}, s.tabCtx.Err()
	}
}

func (s *TabSession) failConnect(ctx context.Context, msg string) {
	if ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	s.state = SessionError
	s.errMsg = msg
	s.mu.Unlock()
	s.invalidate()
}

func (s *TabSession) onRemoteDisconnect(ctx context.Context, err error) {
	if ctx.Err() != nil || s.tabCtx.Err() != nil {
		return
	}
	s.mu.Lock()
	if s.state == SessionDisconnected || s.state == SessionError {
		s.mu.Unlock()
		return
	}
	s.state = SessionDisconnected
	if err != nil && !errors.Is(err, io.EOF) {
		s.errMsg = i18n.T("conn.disconnected", err)
	} else {
		s.errMsg = i18n.T("conn.ended")
	}
	s.mu.Unlock()
	s.invalidate()
}

// HandleKey routes a terminal key/paste event through InputRouter to SSH, local compose, or local AI PTY.
func (s *TabSession) HandleKey(ev terminal.KeyEvent) {
	act := s.Router.HandleKey(ev)
	switch act.Kind {
	case terminal.ActionSendSSH:
		if len(act.Bytes) == 0 {
			return
		}
		if ev.Kind == terminal.KeyPaste {
			act.Bytes = terminal.PasteBytes(ev.Text, s.Engine.BracketedPaste())
		}
		s.Engine.ScrollToBottom()
		s.mu.Lock()
		sh := s.shell
		s.mu.Unlock()
		if sh != nil {
			_, _ = sh.Write(act.Bytes)
		}
		s.invalidate()

	case terminal.ActionSendPTY:
		if len(act.Bytes) == 0 {
			return
		}
		s.Engine.ScrollToBottom()
		s.mu.Lock()
		fg := s.fg
		s.mu.Unlock()
		if fg != nil && ev.Kind == terminal.KeyPaste {
			act.Bytes = terminal.PasteBytes(ev.Text, fg.Engine.BracketedPaste())
		}
		if fg != nil && fg.pty != nil {
			_, _ = fg.pty.Write(act.Bytes)
		}
		s.invalidate()

	case terminal.ActionEscalateAgent:
		s.escalateForeground()

	case terminal.ActionUpdateCompose, terminal.ActionCancelCompose:
		s.mu.Lock()
		s.validationShown = act.Validation == terminal.ValidationNeedAgentOrPrompt
		s.mu.Unlock()
		s.invalidate()

	case terminal.ActionInvokeAI:
		s.Engine.ScrollToBottom()
		go s.launchAgent(act.Command)
		s.invalidate()
	}
}

// Resize updates the terminal viewport and propagates dimensions to both SSH PTY and active local PTY.
func (s *TabSession) Resize(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	s.mu.Lock()
	if s.cols == cols && s.rows == rows {
		s.mu.Unlock()
		return
	}
	s.cols = cols
	s.rows = rows
	sh := s.shell
	agents := append([]*AgentSession(nil), s.agents...)
	s.mu.Unlock()

	s.Engine.Resize(cols, rows)
	if sh != nil {
		_ = sh.Resize(cols, rows)
	}
	for _, ag := range agents {
		ag.Engine.Resize(cols, rows)
		if ag.pty != nil {
			_ = ag.pty.Resize(cols, rows)
		}
	}
}

// StatusSnapshot returns a thread-safe summary of the tab's connection and agent state for rendering.
func (s *TabSession) StatusSnapshot() (state SessionState, errMsg string, agentRunning bool, activeAgent string, tofu *PendingTOFU, approval *PendingApproval) {
	s.mu.Lock()
	defer s.mu.Unlock()
	running, name := s.fg != nil, ""
	if s.fg != nil {
		name = s.fg.DisplayName
	}
	return s.state, s.errMsg, running, name, s.pendingTOFU, s.pendingApproval
}

// Close terminates active AI processes, tears down SSH/MCP channels, and deletes the ephemeral TabWorkspace.
func (s *TabSession) Close() {
	s.tabCancel()
	s.mu.Lock()
	if s.pendingTOFU != nil {
		s.pendingTOFU.Resolve(false)
		s.pendingTOFU = nil
	}
	if s.pendingApproval != nil {
		s.pendingApproval.Resolve(false, "")
		s.pendingApproval = nil
	}
	agents := append([]*AgentSession(nil), s.agents...)
	sh := s.shell
	cl := s.sshClient
	s.shell = nil
	s.sshClient = nil
	s.mu.Unlock()

	for _, ag := range agents {
		ag.shutdown()
	}
	if sh != nil {
		_ = sh.Close()
	}
	if cl != nil {
		_ = cl.Close()
	}
	if s.Workspace != nil {
		_ = s.Workspace.Close()
	}
	_ = s.Engine.Close()
}

func (s *TabSession) invalidate() {
	if s.deps.Invalidate != nil {
		s.deps.Invalidate()
	}
}

// authErrorMessage converts connection errors into localized, user-facing text.
func authErrorMessage(err error) string {
	var ae *sshx.AuthError
	if errors.As(err, &ae) {
		if len(ae.Tried) == 0 && len(ae.Skipped) == 0 {
			return i18n.T("auth.none")
		}
		var tried []string
		for _, t := range ae.Tried {
			if t == "ssh-agent" {
				t = i18n.T("auth.src.agent")
			}
			tried = append(tried, t)
		}
		for _, t := range ae.Skipped {
			tried = append(tried, strings.Replace(t, "(requires passphrase)", "("+i18n.T("auth.src.passphrase")+")", 1))
		}
		return i18n.T("auth.failed", strings.Join(tried, ", "))
	}
	return err.Error()
}

// composeHint returns the localized hint shown in the compose bar for the current text.
func (s *TabSession) composeHint(c terminal.ComposeState) string {
	s.mu.Lock()
	shown := s.validationShown
	s.mu.Unlock()
	if shown {
		return i18n.T("compose.validation")
	}
	if sug := terminal.AgentSuggestions(c.Text, s.agentNames()); len(sug) > 0 {
		return i18n.T("compose.agents", strings.Join(sug, ", "))
	}
	if utf8.RuneCountInString(c.Text) <= 1 {
		return i18n.T("compose.hint.example")
	}
	return i18n.T("compose.hint.run")
}
