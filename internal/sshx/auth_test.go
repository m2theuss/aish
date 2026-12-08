package sshx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
)

func writeDefaultKey(t *testing.T, home, name, passphrase string) ssh.PublicKey {
	t.Helper()
	pemStr, pub := generateTestPEMAndPub(t, passphrase)
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(pemStr), 0o600); err != nil {
		t.Fatal(err)
	}
	return pub
}

func TestSystemKeysDefaultKeyAccepted(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	home := t.TempDir()
	pub := writeDefaultKey(t, home, "id_rsa", "")
	srv := startTestSSHServer(t, "", pub)
	c, err := Connect(context.Background(), ConnectConfig{
		Host: srv.host, Port: srv.port, Username: "ops", UseSystemKeys: true, HomeDir: home,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	_ = c.Close()
}

func TestSystemKeysNoneAvailable(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	srv := startTestSSHServer(t, "x", nil)
	_, err := Connect(context.Background(), ConnectConfig{
		Host: srv.host, Port: srv.port, Username: "ops", UseSystemKeys: true, HomeDir: t.TempDir(),
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	var ae *AuthError
	if !errors.As(err, &ae) || !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("want AuthError, got %v", err)
	}
}

func TestSystemKeysEncryptedKeySkipped(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	home := t.TempDir()
	writeDefaultKey(t, home, "id_ed25519", "secret")
	src := BuildSystemAuth(home)
	if len(src.Methods) != 0 || len(src.Skipped) != 1 {
		t.Fatalf("unexpected: %+v", src)
	}
}

func TestSystemKeysWrongKeyRejectedKeepsTOFU(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	home := t.TempDir()
	writeDefaultKey(t, home, "id_rsa", "")
	_, otherPub := generateTestPEMAndPub(t, "")
	srv := startTestSSHServer(t, "", otherPub)
	_, err := Connect(context.Background(), ConnectConfig{
		Host: srv.host, Port: srv.port, Username: "ops", UseSystemKeys: true, HomeDir: home,
		KnownHostsPath: filepath.Join(t.TempDir(), "known_hosts"),
		HostKeyConfirm: func(HostKeyPrompt) (bool, error) { return false, nil },
	})
	if err == nil || !errors.Is(err, ErrHostKeyUnknown) {
		t.Fatalf("TOFU must block before auth, got %v", err)
	}
}

func TestSystemKeysCustomKeyPathIsTried(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	home := t.TempDir()
	writeDefaultKey(t, home, "mykey", "")
	src := BuildSystemAuth(home, "~/.ssh/mykey")
	if len(src.Methods) != 1 || len(src.Tried) != 1 || src.Tried[0] != "mykey" {
		t.Fatalf("custom key not used: %+v", src)
	}
	if got := BuildSystemAuth(home, "/nonexistent/key"); len(got.Methods) != 0 {
		t.Fatalf("missing custom key must be ignored: %+v", got)
	}
}
