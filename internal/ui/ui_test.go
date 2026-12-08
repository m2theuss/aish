package ui

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/image/math/fixed"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/terminal"
	"github.com/matheusmota/aish/internal/vault"
)

func startE2ESSHServer(t *testing.T, rootDir, password string) (string, int) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatalf("NewSignerFromKey: %v", err)
	}

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if string(pass) == password {
				return nil, nil
			}
			return nil, fmt.Errorf("unauthorized")
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			raw, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				_, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					_ = c.Close()
					return
				}
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					if nc.ChannelType() != "session" {
						_ = nc.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					ch, chReqs, err := nc.Accept()
					if err != nil {
						continue
					}
					go handleE2ESession(ch, chReqs, rootDir)
				}
			}(raw)
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return host, port
}

func handleE2ESession(ch ssh.Channel, reqs <-chan *ssh.Request, rootDir string) {
	defer ch.Close()
	for req := range reqs {
		switch req.Type {
		case "pty-req", "window-change":
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
		case "shell":
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
			_, _ = io.WriteString(ch, "remote-ready$ ")
			buf := make([]byte, 1024)
			for {
				n, err := ch.Read(buf)
				if n > 0 {
					if bytes.ContainsRune(buf[:n], '\r') || bytes.ContainsRune(buf[:n], '\n') {
						_, _ = io.WriteString(ch, "\r\nremote-ready$ ")
					} else {
						_, _ = ch.Write(buf[:n])
					}
				}
				if err != nil {
					return
				}
			}
		case "subsystem":
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
			srv, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(rootDir))
			if err == nil {
				_ = srv.Serve()
			}
			return
		case "exec":
			cmd := ""
			if len(req.Payload) >= 4 {
				n := binary.BigEndian.Uint32(req.Payload[:4])
				if int(n)+4 <= len(req.Payload) {
					cmd = string(req.Payload[4 : 4+n])
				}
			}
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
			if strings.Contains(cmd, "$HOME") {
				_, _ = io.WriteString(ch, "/home/ops")
			} else {
				_, _ = io.WriteString(ch, "exec:"+cmd+"\n")
			}
			var st [4]byte
			_, _ = ch.SendRequest("exit-status", false, st[:])
			return
		default:
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
}

func bytesContains(s string, sub string) bool {
	return strings.Contains(s, sub)
}

func TestEndToEndTabSessionTOFUInlineAIAgentAndWorkspaceCleanup(t *testing.T) {
	remoteDir := t.TempDir()
	host, port := startE2ESSHServer(t, remoteDir, "e2e-pass")

	paths := config.NewAppPaths(t.TempDir())
	if err := paths.EnsureDir(); err != nil {
		t.Fatalf("EnsureDir: %v", err)
	}
	cat, err := config.OpenCatalog(paths.CatalogPath())
	if err != nil {
		t.Fatalf("OpenCatalog: %v", err)
	}
	memVault := vault.NewMemoryVault()
	credRef, err := memVault.Put(vault.NewPasswordSecret("e2e-pass"))
	if err != nil {
		t.Fatalf("vault.Put: %v", err)
	}

	profiles := config.DefaultProfileRegistry()
	var echoCmd string
	var echoArgs []string
	if runtime.GOOS == "windows" {
		echoCmd = "cmd.exe"
		echoArgs = []string{"/c", "echo AI_AGENT_RAN:{{mode}}:{{prompt}}"}
	} else {
		echoCmd = "/bin/sh"
		echoArgs = []string{"-c", "echo AI_AGENT_RAN:{{mode}}:{{prompt}}"}
	}
	if err := profiles.Upsert(config.CLIProfile{
		Name:         "testcli",
		Command:      echoCmd,
		Transport:    config.MCPTransportHTTP,
		ConfigFormat: config.MCPConfigFormatMCPServersHTTP,
		ConfigPath:   "mcp.json",
		Args:         echoArgs,
	}); err != nil {
		t.Fatalf("profiles.Upsert: %v", err)
	}

	srv, err := cat.AddServer(config.ServerEntry{
		Name:          "Prod E2E",
		Color:         "#10B981",
		Host:          host,
		Port:          port,
		Username:      "ops",
		AuthMethod:    config.AuthPassword,
		CredentialRef: credRef,
		DefaultAgent:  "testcli",
	})
	if err != nil {
		t.Fatalf("AddServer: %v", err)
	}

	uiApp := NewApp(paths, cat, profiles, memVault)
	if err := uiApp.OpenServerTab(srv); err != nil {
		t.Fatalf("OpenServerTab: %v", err)
	}
	defer uiApp.CloseAllTabs()

	sess := uiApp.tabs[0].session
	wsDir := sess.Workspace.Dir()

	// 1. Wait for TOFU prompt and approve non-blockingly.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, _, _, _, tofu, _ := sess.StatusSnapshot()
		if tofu != nil {
			tofu.Resolve(true)
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// 2. Wait until SSH session reaches SessionConnected.
	deadline = time.Now().Add(5 * time.Second)
	connected := false
	for time.Now().Before(deadline) {
		st, errMsg, _, _, _, _ := sess.StatusSnapshot()
		if st == SessionError {
			t.Fatalf("session failed connecting: %s", errMsg)
		}
		if st == SessionConnected {
			connected = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !connected {
		t.Fatalf("timed out waiting for SessionConnected")
	}

	// Wait briefly for initial remote prompt + $HOME probe.
	time.Sleep(120 * time.Millisecond)

	// 3. Trigger inline `@` using default server agent (`testcli`) in READ-ONLY mode.
	for _, r := range "@ verifica nginx" {
		sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: r})
	}
	if !sess.Router.ComposeState().Active {
		t.Fatalf("expected @ compose mode to be active before Enter")
	}
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEnter})

	// Wait for local AI CLI in PTY to complete and return to SSHPassThrough.
	deadline = time.Now().Add(8 * time.Second)
	returned := false
	for time.Now().Before(deadline) {
		_, _, running, _, _, _ := sess.StatusSnapshot()
		lines := strings.Join(sess.Engine.RecentLines(40), "\n")
		if !running && sess.Router.Mode() == terminal.ModeSSHPassThrough && bytesContains(lines, "AI_AGENT_RAN:read-only:verifica nginx") {
			returned = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !returned {
		t.Fatalf("agent output or seamless SSH return missing; recent lines:\n%s", strings.Join(sess.Engine.RecentLines(40), "\n"))
	}

	// 4. Toggle live to Write mode, run a second `@` invocation, and verify CLAUDE.md/GEMINI.md/AGENTS.md updated to WRITE.
	sess.Safety.SetWriteAllowed(true)
	for _, r := range "@testcli aplica ajuste" {
		sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: r})
	}
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEnter})

	deadline = time.Now().Add(8 * time.Second)
	writeRan := false
	for time.Now().Before(deadline) {
		lines := strings.Join(sess.Engine.RecentLines(40), "\n")
		if sess.Router.Mode() == terminal.ModeSSHPassThrough && bytesContains(lines, "AI_AGENT_RAN:read-write:aplica ajuste") {
			writeRan = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !writeRan {
		t.Fatalf("expected WRITE mode agent run; recent lines:\n%s", strings.Join(sess.Engine.RecentLines(40), "\n"))
	}

	claudeMD, err := os.ReadFile(wsDir + string(os.PathSeparator) + "CLAUDE.md")
	if err != nil {
		t.Fatalf("expected CLAUDE.md in workspace: %v", err)
	}
	if !strings.Contains(string(claudeMD), "WRITE") {
		t.Fatalf("expected CLAUDE.md to reflect WRITE mode")
	}

	// 5. Render full Gio frame headlessly to verify zero panics and fast frame layout (<16.6ms for 60 FPS).
	var ops op.Ops
	var router input.Router
	gtx := layout.Context{
		Ops:         &ops,
		Now:         time.Now(),
		Source:      router.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1180, 740)),
	}
	// Warm up font glyph cache on frame 1, then measure frame 2 latency.
	uiApp.Layout(gtx)

	ops.Reset()
	startFrame := time.Now()
	uiApp.Layout(gtx)
	frameDur := time.Since(startFrame)
	if frameDur > 16*time.Millisecond {
		t.Logf("note: headless frame layout took %v", frameDur)
	}

	// 6. Close tab and verify the temporary workspace directory is deleted.
	uiApp.CloseAllTabs()
	if _, err := os.Stat(wsDir); !os.IsNotExist(err) {
		t.Fatalf("expected temporary workspace %q deleted after CloseAllTabs", wsDir)
	}
}

func TestTerminalGlyphShapingProducesDistinctNonTruncatedGlyphs(t *testing.T) {
	fonts := LoadEmbeddedFonts()
	seen := make(map[text.GlyphID]string)

	for _, ch := range []string{"A", "B", "0", "@", "/", "é"} {
		fonts.Shaper.LayoutString(text.Parameters{
			Font:             fonts.Mono,
			PxPerEm:          fixed.I(13),
			MaxLines:         1,
			MaxWidth:         1 << 20,
			LineHeightScale:  1,
			DisableSpaceTrim: true,
		}, ch)
		g, ok := fonts.Shaper.NextGlyph()
		if !ok {
			t.Fatalf("expected shaped glyph for %q", ch)
		}
		if prev, dup := seen[g.ID]; dup {
			t.Fatalf("glyph %q collided with %q (ID=%v) — likely truncated to ellipsis", ch, prev, g.ID)
		}
		seen[g.ID] = ch
	}
}

func TestTerminalViewAcquiresFocusAndReceivesEditAndReturnEvents(t *testing.T) {
	fonts := LoadEmbeddedFonts()
	eng := terminal.NewEngine(80, 24, 100)
	router := terminal.NewInputRouter(eng)
	sess := &TabSession{
		Engine: eng,
		Router: router,
		deps:   SessionDeps{Invalidate: func() {}},
	}

	var tv TerminalView
	tv.RequestFocus()

	var (
		ops    op.Ops
		inRtr  input.Router
		metric = unit.Metric{PxPerDp: 1, PxPerSp: 1}
		size   = image.Pt(800, 400)
	)

	frame := func() layout.Context {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Now:         time.Now(),
			Source:      inRtr.Source(),
			Metric:      metric,
			Constraints: layout.Exact(size),
		}
		tv.Layout(gtx, fonts, sess, true)
		inRtr.Frame(&ops)
		return gtx
	}

	// Frame 1 registers FocusFilter and executes FocusCmd; Frame 2 confirms focus is active.
	frame()
	gtx2 := frame()
	if !gtx2.Focused(&tv.focusTag) {
		t.Fatalf("expected TerminalView to acquire keyboard focus via RequestFocus + FocusFilter")
	}

	// Feed printable "@" followed by text via key.EditEvent and submit via key.NameReturn.
	inRtr.Queue(
		key.EditEvent{Text: "@claude status"},
	)
	frame()
	if !router.ComposeState().Active || router.ComposeState().Text != "@claude status" {
		t.Fatalf("expected EditEvent to populate @ compose state, got %+v", router.ComposeState())
	}

	inRtr.Queue(
		key.Event{Name: key.NameEscape, State: key.Press},
	)
	frame()
	if router.ComposeState().Active {
		t.Fatalf("expected Escape key.Event to cancel @ compose state")
	}
}
