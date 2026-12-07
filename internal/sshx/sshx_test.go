package sshx

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/matheusmota/aish/internal/vault"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type testSSHServer struct {
	listener   net.Listener
	host       string
	port       int
	rootDir    string
	hostSigner ssh.Signer
	execMu     sync.Mutex
	lastExec   string
	lastStdin  string
	keepalives atomic.Int64
	stopCh     chan struct{}
}

func startTestSSHServer(t *testing.T, expectedPass string, expectedPub ssh.PublicKey) *testSSHServer {
	t.Helper()
	hostSigner := generateTestSigner(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen test ssh: %v", err)
	}
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	srv := &testSSHServer{
		listener:   ln,
		host:       host,
		port:       port,
		rootDir:    t.TempDir(),
		hostSigner: hostSigner,
		stopCh:     make(chan struct{}),
	}

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if string(pass) == expectedPass {
				return nil, nil
			}
			return nil, fmt.Errorf("bad password")
		},
		PublicKeyCallback: func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if expectedPub != nil && bytes.Equal(key.Marshal(), expectedPub.Marshal()) {
				return nil, nil
			}
			return nil, fmt.Errorf("unauthorized key")
		},
	}
	cfg.AddHostKey(hostSigner)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go srv.handleConn(conn, cfg)
		}
	}()

	t.Cleanup(func() {
		close(srv.stopCh)
		_ = ln.Close()
	})
	return srv
}

func (s *testSSHServer) handleConn(rawConn net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(rawConn, cfg)
	if err != nil {
		_ = rawConn.Close()
		return
	}
	go func() {
		for req := range reqs {
			if req.Type == "keepalive@openssh.com" {
				s.keepalives.Add(1)
			}
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
		}
	}()

	for newChan := range chans {
		if newChan.ChannelType() != "session" {
			_ = newChan.Reject(ssh.UnknownChannelType, "unknown channel type")
			continue
		}
		ch, requests, err := newChan.Accept()
		if err != nil {
			continue
		}
		go s.handleSession(ch, requests)
	}
}

func (s *testSSHServer) handleSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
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
			go func() {
				_, _ = io.WriteString(ch, "prompt$ ")
				buf := make([]byte, 1024)
				for {
					n, err := ch.Read(buf)
					if n > 0 {
						_, _ = ch.Write(buf[:n])
					}
					if err != nil {
						return
					}
				}
			}()
		case "subsystem":
			subsys := ""
			if len(req.Payload) >= 4 {
				n := binary.BigEndian.Uint32(req.Payload[:4])
				if int(n)+4 <= len(req.Payload) {
					subsys = string(req.Payload[4 : 4+n])
				}
			}
			if subsys == "sftp" {
				if req.WantReply {
					_ = req.Reply(true, nil)
				}
				server, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(s.rootDir))
				if err != nil {
					return
				}
				_ = server.Serve()
				return
			}
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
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
			s.handleExec(ch, cmd)
			return
		default:
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
}

func (s *testSSHServer) handleExec(ch ssh.Channel, cmd string) {
	exitCode := uint32(0)
	switch {
	case strings.HasPrefix(cmd, "echo-big"):
		chunk := strings.Repeat("0123456789ABCDEF", 1024) // 16 KB
		_, _ = io.WriteString(ch, "HEAD_MARKER\n")
		for i := 0; i < 16; i++ {
			_, _ = io.WriteString(ch, chunk)
		}
		_, _ = io.WriteString(ch, "\nTAIL_MARKER\n")
	case strings.HasPrefix(cmd, "sleep"):
		time.Sleep(500 * time.Millisecond)
		exitCode = 1
	case strings.HasPrefix(cmd, "sudo -S -p '' sh -c "):
		stdinData, _ := io.ReadAll(ch)
		s.execMu.Lock()
		s.lastExec = cmd
		s.lastStdin = string(stdinData)
		s.execMu.Unlock()
		if strings.TrimSpace(string(stdinData)) != "sudo-secret-pw" {
			_, _ = io.WriteString(ch.Stderr(), "sudo: incorrect password\n")
			exitCode = 1
		} else {
			_, _ = io.WriteString(ch, "root-action-ok\n")
		}
	case cmd == "fail":
		_, _ = io.WriteString(ch.Stderr(), "boom\n")
		exitCode = 42
	default:
		_, _ = io.WriteString(ch, "ok:"+cmd+"\n")
	}

	var status [4]byte
	binary.BigEndian.PutUint32(status[:], exitCode)
	_, _ = ch.SendRequest("exit-status", false, status[:])
}

func generateTestSigner(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey failed: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatalf("NewSignerFromKey failed: %v", err)
	}
	return signer
}

func generateTestPEMAndPub(t *testing.T, passphrase string) (string, ssh.PublicKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey failed: %v", err)
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: der}
	if passphrase != "" {
		var encErr error
		block, encErr = x509.EncryptPEMBlock(rand.Reader, block.Type, block.Bytes, []byte(passphrase), x509.PEMCipherAES256) //nolint:staticcheck
		if encErr != nil {
			t.Fatalf("EncryptPEMBlock failed: %v", encErr)
		}
	}
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("NewPublicKey failed: %v", err)
	}
	return string(pem.EncodeToMemory(block)), pub
}

func TestSSHTOFUVerificationAndMismatchBlocking(t *testing.T) {
	srv1 := startTestSSHServer(t, "pass123", nil)
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")

	prompts := 0
	cfg := ConnectConfig{
		Host:           srv1.host,
		Port:           srv1.port,
		Username:       "ops",
		Secret:         vault.NewPasswordSecret("pass123"),
		KnownHostsPath: knownHosts,
		HostKeyConfirm: func(p HostKeyPrompt) (bool, error) {
			prompts++
			if p.IsMismatch {
				return false, nil
			}
			return true, nil
		},
	}

	c1, err := Connect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("1st TOFU Connect failed: %v", err)
	}
	_ = c1.Close()
	if prompts != 1 {
		t.Fatalf("expected 1 TOFU prompt on first connection, got %d", prompts)
	}

	// Second connection to same host key succeeds with zero prompts.
	c2, err := Connect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("2nd Connect should trust persisted host key: %v", err)
	}
	_ = c2.Close()
	if prompts != 1 {
		t.Fatalf("expected 0 additional prompts on repeat connection, got %d total", prompts)
	}

	// Start another server with a different host key on a new port, OR overwrite known_hosts for srv2's port with srv1's key!
	srv2 := startTestSSHServer(t, "pass123", nil)
	// Seed known_hosts entry for srv2's address using srv1's different host key to trigger mismatch.
	khData, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatalf("ReadFile known_hosts failed: %v", err)
	}
	oldAddr := fmt.Sprintf("[%s]:%d", srv1.host, srv1.port)
	newAddr := fmt.Sprintf("[%s]:%d", srv2.host, srv2.port)
	mismatchedKH := strings.ReplaceAll(string(khData), oldAddr, newAddr)
	if err := os.WriteFile(knownHosts, []byte(mismatchedKH), 0o600); err != nil {
		t.Fatalf("WriteFile mismatched known_hosts failed: %v", err)
	}

	mismatchPrompted := false
	cfg2 := cfg
	cfg2.Host = srv2.host
	cfg2.Port = srv2.port
	cfg2.HostKeyConfirm = func(p HostKeyPrompt) (bool, error) {
		mismatchPrompted = p.IsMismatch
		return false, nil
	}

	if _, err := Connect(context.Background(), cfg2); !errors.Is(err, ErrHostKeyMismatch) {
		t.Fatalf("expected ErrHostKeyMismatch when host key changed, got %v", err)
	}
	if !mismatchPrompted {
		t.Fatalf("expected HostKeyPrompt.IsMismatch == true")
	}
}

func TestSSHMultiplexingSFTPPaginationExecTruncationAndSudo(t *testing.T) {
	pemKey, pubKey := generateTestPEMAndPub(t, "key-pass-99")
	srv := startTestSSHServer(t, "ignored", pubKey)
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")

	client, err := Connect(context.Background(), ConnectConfig{
		Host:              srv.host,
		Port:              srv.port,
		Username:          "deploy",
		Secret:            vault.NewPrivateKeySecret(pemKey, "key-pass-99"),
		KnownHostsPath:    knownHosts,
		KeepaliveInterval: 40 * time.Millisecond,
		HostKeyConfirm:    func(HostKeyPrompt) (bool, error) { return true, nil },
	})
	if err != nil {
		t.Fatalf("Connect with passphrase private key failed: %v", err)
	}
	defer client.Close()

	// 1. Open interactive PTY shell channel and verify echo + resize
	shell, err := client.OpenShell(ShellOptions{Cols: 100, Rows: 30})
	if err != nil {
		t.Fatalf("OpenShell failed: %v", err)
	}
	defer shell.Close()

	if err := shell.Resize(120, 40); err != nil {
		t.Fatalf("shell.Resize failed: %v", err)
	}
	if _, err := shell.Write([]byte("uname\n")); err != nil {
		t.Fatalf("shell.Write failed: %v", err)
	}
	buf := make([]byte, 128)
	n, err := shell.Stdout().Read(buf)
	if err != nil || n == 0 {
		t.Fatalf("shell stdout read failed: n=%d err=%v", n, err)
	}

	// 2. SFTP operations over the SAME *ssh.Client connection: Write, Stat, ListDir, ReadFileWindow, TailFile (Seek), PatchFile
	ctx := context.Background()
	var bigLog strings.Builder
	for i := 1; i <= 500; i++ {
		bigLog.WriteString(fmt.Sprintf("2026-12-07 log-entry-%04d: padding-payload-to-grow-file\n", i))
	}
	if err := client.WriteFile(ctx, "app.log", []byte(bigLog.String())); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	entries, err := client.ListDir(ctx, ".")
	if err != nil || len(entries) == 0 {
		t.Fatalf("ListDir failed: entries=%d err=%v", len(entries), err)
	}

	win, err := client.ReadFileWindow(ctx, "app.log", 10, 5, 4096)
	if err != nil {
		t.Fatalf("ReadFileWindow failed: %v", err)
	}
	if win.LinesRead != 5 || !strings.Contains(win.Content, "log-entry-0010") || !strings.Contains(win.Content, "log-entry-0014") {
		t.Fatalf("unexpected ReadFileWindow result: %+v", win)
	}

	// TailFile uses Seek() from end so it does not download the early lines.
	tail, err := client.TailFile(ctx, "app.log", 1024, 10)
	if err != nil {
		t.Fatalf("TailFile failed: %v", err)
	}
	if !tail.Truncated || tail.LinesRead != 10 || !strings.Contains(tail.Content, "log-entry-0500") || strings.Contains(tail.Content, "log-entry-0001") {
		t.Fatalf("unexpected TailFile result: %+v", tail)
	}

	if err := client.WriteFile(ctx, "nginx.conf", []byte("worker_processes 1;\nlisten 80;\n")); err != nil {
		t.Fatalf("WriteFile(nginx.conf) failed: %v", err)
	}
	if _, err := client.PatchFile(ctx, "nginx.conf", "worker_processes 1;", "worker_processes auto;", 0); err != nil {
		t.Fatalf("PatchFile failed: %v", err)
	}

	// 3. Exec truncation (head+tail), exit code, timeout, and sudo -S
	bigRes, err := client.Exec(ctx, ExecOptions{Command: "echo-big", MaxOutputBytes: 1024})
	if err != nil {
		t.Fatalf("Exec(echo-big) failed: %v", err)
	}
	if !bigRes.Truncated || bigRes.OmittedBytes <= 0 || !strings.Contains(bigRes.Stdout, "HEAD_MARKER") || !strings.Contains(bigRes.Stdout, "TAIL_MARKER") || !strings.Contains(bigRes.Stdout, "bytes omitted") {
		t.Fatalf("unexpected truncated Exec result: %+v", bigRes)
	}

	failRes, err := client.Exec(ctx, ExecOptions{Command: "fail"})
	if err != nil {
		t.Fatalf("Exec(fail) returned unexpected transport error: %v", err)
	}
	if failRes.ExitCode != 42 {
		t.Fatalf("expected ExitCode 42, got %d", failRes.ExitCode)
	}

	if _, err := client.Exec(ctx, ExecOptions{Command: "sleep", Timeout: 80 * time.Millisecond}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded on slow exec, got %v", err)
	}

	sudoRes, err := client.ExecWithSudo(ctx, ExecOptions{Command: "systemctl restart nginx"}, "sudo-secret-pw")
	if err != nil {
		t.Fatalf("ExecWithSudo failed: %v", err)
	}
	if sudoRes.ExitCode != 0 || !strings.Contains(sudoRes.Stdout, "root-action-ok") {
		t.Fatalf("unexpected sudo result: %+v", sudoRes)
	}

	// Confirm keepalive probes were received on the connection.
	time.Sleep(110 * time.Millisecond)
	if srv.keepalives.Load() == 0 {
		t.Fatalf("expected keepalive@openssh.com requests on active connection")
	}
}
