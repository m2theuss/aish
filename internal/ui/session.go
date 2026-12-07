package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/mcpbridge"
	"github.com/matheusmota/aish/internal/ptyx"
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

	agentRunning bool
	activeAgent  string
	agentPTY     *ptyx.Session
	agentBridge  *mcpbridge.Bridge
	agentCancel  context.CancelFunc
	agentCleanup func()
	sshHoldBuf   bytes.Buffer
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
		ID:        id,
		Server:    server,
		Engine:    eng,
		Router:    terminal.NewInputRouter(eng),
		Workspace: ws,
		deps:      deps,
		tabCtx:    tabCtx,
		tabCancel: tabCancel,
		state:     SessionConnecting,
		cols:      terminal.DefaultCols,
		rows:      terminal.DefaultRows,
	}
	s.Safety = mcpbridge.NewSafetyGate(s.confirmMCPAction)
	eng.SetResponseWriter(s.writeTerminalReply)

	s.StartConnect()
	return s, nil
}

// writeTerminalReply forwards emulator query replies (DSR, DA, OSC) to whichever
// process owns the terminal: the local AI CLI PTY while running, otherwise the SSH shell.
func (s *TabSession) writeTerminalReply(reply []byte) {
	s.mu.Lock()
	p := s.agentPTY
	sh := s.shell
	s.mu.Unlock()

	switch {
	case p != nil:
		_, _ = p.Write(reply)
	case sh != nil:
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
	secret, err := s.deps.Vault.Get(server.CredentialRef)
	if err != nil {
		s.failConnect(ctx, fmt.Sprintf("Falha ao ler credencial no cofre do SO: %v", err))
		return
	}

	client, err := sshx.Connect(ctx, sshx.ConnectConfig{
		Host:           server.Host,
		Port:           server.Port,
		Username:       server.Username,
		Secret:         secret,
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
		s.failConnect(ctx, err.Error())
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
		s.failConnect(ctx, fmt.Sprintf("Falha ao abrir shell PTY remoto: %v", err))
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
			chunk := buf[:n]
			s.mu.Lock()
			holding := s.agentRunning
			if holding {
				_, _ = s.sshHoldBuf.Write(chunk)
			}
			s.mu.Unlock()

			if !holding {
				_, _ = s.Engine.Write(chunk)
			}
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
		s.errMsg = fmt.Sprintf("Sessão desconectada: %v", err)
	} else {
		s.errMsg = "Sessão SSH encerrada."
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
		p := s.agentPTY
		s.mu.Unlock()
		if p != nil {
			_, _ = p.Write(act.Bytes)
		}
		s.invalidate()

	case terminal.ActionUpdateCompose, terminal.ActionCancelCompose:
		s.invalidate()

	case terminal.ActionInvokeAI:
		s.Engine.ScrollToBottom()
		go s.launchAgent(act.Command)
		s.invalidate()
	}
}

// launchAgent runs entirely off the UI thread: bridge startup, workspace/MCP config writes,
// PATH lookup, PTY spawn, output pumping, and cleanup.
func (s *TabSession) launchAgent(cmd terminal.AtCommand) {
	s.mu.Lock()
	client := s.sshClient
	cols, rows := s.cols, s.rows
	server := s.Server
	s.mu.Unlock()

	if client == nil || client.IsClosed() {
		s.Router.OnAgentExited()
		_, _ = s.Engine.Write([]byte("\r\n\x1b[31m[aish: conecte ao servidor SSH antes de invocar @]\x1b[0m\r\n"))
		s.invalidate()
		return
	}

	agentName := strings.TrimSpace(cmd.Agent)
	if agentName == "" {
		agentName = strings.TrimSpace(server.DefaultAgent)
	}
	if agentName == "" && s.deps.Profiles != nil {
		agentName = s.deps.Profiles.DefaultAgent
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
		s.finishAgentWithError(fmt.Sprintf("falha ao criar ponte MCP: %v", err))
		return
	}
	if err := bridge.StartHTTP(); err != nil {
		agentCancel()
		s.finishAgentWithError(fmt.Sprintf("falha ao iniciar ponte MCP loopback: %v", err))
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
		s.finishAgentWithError(fmt.Sprintf("perfil @%s inválido: %v", agentName, err))
		return
	}
	if resolved.Cleanup != nil {
		defer resolved.Cleanup()
	}

	modeTag := "READ-ONLY"
	if s.Safety.IsWriteAllowed() {
		modeTag = "WRITE"
	}
	header := fmt.Sprintf("\r\n\x1b[38;2;59;130;246m[aish → @%s (%s)]\x1b[0m %s\r\n", resolved.ProfileName, modeTag, cmd.Prompt)
	_, _ = s.Engine.Write([]byte(header))

	ptySess, err := ptyx.Spawn(agentCtx, ptyx.SpawnOptions{
		Command: resolved.Command,
		Args:    resolved.Args,
		Dir:     s.Workspace.Dir(),
		Env:     resolved.Env,
		Cols:    cols,
		Rows:    rows,
	})
	if err != nil {
		_ = bridge.Close(context.Background())
		agentCancel()
		s.finishAgentWithError(fmt.Sprintf("não foi possível executar CLI %q: %v", resolved.Command, err))
		return
	}

	s.mu.Lock()
	s.agentRunning = true
	s.activeAgent = resolved.ProfileName
	s.agentPTY = ptySess
	s.agentBridge = bridge
	s.agentCancel = agentCancel
	s.agentCleanup = resolved.Cleanup
	s.mu.Unlock()
	s.invalidate()

	buf := make([]byte, 16*1024)
	for {
		n, readErr := ptySess.Read(buf)
		if n > 0 {
			_, _ = s.Engine.Write(buf[:n])
		}
		if readErr != nil {
			break
		}
	}

	_ = ptySess.Wait()
	_ = ptySess.Close()

	closeCtx, closeCancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = bridge.Close(closeCtx)
	closeCancel()
	agentCancel()

	s.mu.Lock()
	s.agentRunning = false
	s.activeAgent = ""
	s.agentPTY = nil
	s.agentBridge = nil
	s.agentCancel = nil
	heldSSH := append([]byte(nil), s.sshHoldBuf.Bytes()...)
	s.sshHoldBuf.Reset()
	sh := s.shell
	s.mu.Unlock()

	s.Router.OnAgentExited()
	if s.tabCtx.Err() != nil {
		return
	}

	footer := fmt.Sprintf("\r\n\x1b[90m[aish: @%s concluído — retornando ao SSH]\x1b[0m\r\n", resolved.ProfileName)
	_, _ = s.Engine.Write([]byte(footer))
	if len(heldSSH) > 0 {
		_, _ = s.Engine.Write(heldSSH)
	}
	if sh != nil {
		_, _ = sh.Write([]byte("\r"))
	}
	s.invalidate()
}

func (s *TabSession) finishAgentWithError(msg string) {
	s.Router.OnAgentExited()
	_, _ = s.Engine.Write([]byte(fmt.Sprintf("\r\n\x1b[31m[aish: %s]\x1b[0m\r\n", msg)))
	s.mu.Lock()
	sh := s.shell
	s.mu.Unlock()
	if sh != nil {
		_, _ = sh.Write([]byte("\r"))
	}
	s.invalidate()
}

// StopAgent interrupts the currently attached local AI CLI process, if any.
func (s *TabSession) StopAgent() {
	s.mu.Lock()
	cancel := s.agentCancel
	p := s.agentPTY
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if p != nil {
		_ = p.Close()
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
	p := s.agentPTY
	s.mu.Unlock()

	s.Engine.Resize(cols, rows)
	if sh != nil {
		_ = sh.Resize(cols, rows)
	}
	if p != nil {
		_ = p.Resize(cols, rows)
	}
}

// StatusSnapshot returns a thread-safe summary of the tab's connection and agent state for rendering.
func (s *TabSession) StatusSnapshot() (state SessionState, errMsg string, agentRunning bool, activeAgent string, tofu *PendingTOFU, approval *PendingApproval) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, s.errMsg, s.agentRunning, s.activeAgent, s.pendingTOFU, s.pendingApproval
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
	p := s.agentPTY
	br := s.agentBridge
	cleanupFn := s.agentCleanup
	s.agentCleanup = nil
	sh := s.shell
	cl := s.sshClient
	s.shell = nil
	s.sshClient = nil
	s.mu.Unlock()

	if cleanupFn != nil {
		cleanupFn()
	}
	if p != nil {
		_ = p.Close()
	}
	if br != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = br.Close(ctx)
		cancel()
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
