//go:build windows

package sandbox

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matheusmota/aish/internal/ptyx"
)

func TestWindowsSandboxJobObjectAndLowIntegrityBlocksSensitiveDirs(t *testing.T) {
	if os.Getenv("AISH_SANDBOX_WIN_CHILD") == "1" {
		secretFile := os.Getenv("AISH_SANDBOX_SECRET_FILE")
		wsOut := os.Getenv("AISH_SANDBOX_WS_OUT")
		if _, err := os.ReadFile(secretFile); err != nil {
			os.Stdout.WriteString("SECRET_DENIED\n")
		} else {
			os.Stdout.WriteString("SECRET_LEAKED\n")
		}
		if err := os.WriteFile(wsOut, []byte("ws-ok"), 0o600); err != nil {
			os.Stdout.WriteString("WS_WRITE_FAIL:" + err.Error() + "\n")
		} else {
			os.Stdout.WriteString("WS_WRITE_OK\n")
		}
		return
	}

	fakeHome := t.TempDir()
	sshDir := filepath.Join(fakeHome, ".ssh")
	cfgDir := filepath.Join(fakeHome, "AppData", "Roaming", "aish")
	wsDir := t.TempDir()

	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	secretKey := filepath.Join(sshDir, "id_ed25519")
	if err := os.WriteFile(secretKey, []byte("PRIVATE_KEY_DATA"), 0o600); err != nil {
		t.Fatal(err)
	}

	testExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	wsOut := filepath.Join(wsDir, "probe.txt")
	plan, err := Build(Spec{
		Level:       LevelStrict,
		ProfileName: "claude",
		Command:     testExe,
		Args:        []string{"-test.run=^TestWindowsSandboxJobObjectAndLowIntegrityBlocksSensitiveDirs$"},
		Dir:         wsDir,
		Home:        fakeHome,
		ConfigDir:   cfgDir,
		Env: []string{
			"AISH_SANDBOX_WIN_CHILD=1",
			"AISH_SANDBOX_SECRET_FILE=" + secretKey,
			"AISH_SANDBOX_WS_OUT=" + wsOut,
		},
	})
	if err != nil {
		t.Fatalf("Build(strict) on Windows failed: %v", err)
	}
	if plan.Close != nil {
		defer plan.Close()
	}
	if plan.PostStart == nil {
		t.Fatalf("expected non-nil Job Object PostStart hook on Windows")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sess, err := ptyx.Spawn(ctx, ptyx.SpawnOptions{
		Command:     plan.Command,
		Args:        plan.Args,
		Dir:         wsDir,
		Env:         plan.Env,
		Cols:        100,
		Rows:        24,
		SysProcAttr: plan.SysProcAttr,
		PostStart:   plan.PostStart,
	})
	if err != nil {
		t.Fatalf("ptyx.Spawn under Windows sandbox failed: %v", err)
	}
	defer sess.Close()

	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, rerr := sess.Read(buf)
			if n > 0 {
				out.Write(buf[:n])
			}
			if rerr != nil {
				return
			}
		}
	}()

	_ = sess.Wait()
	_ = sess.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}

	got := out.String()
	if plan.SysProcAttr != nil {
		if !strings.Contains(got, "SECRET_DENIED") {
			t.Fatalf("expected Low-Integrity child to be denied reading ~/.ssh secret; output=%q warnings=%v", got, plan.Warnings)
		}
		if !strings.Contains(got, "WS_WRITE_OK") {
			t.Fatalf("expected Low-Integrity child to write inside workspace; output=%q warnings=%v", got, plan.Warnings)
		}
	} else if len(plan.Warnings) == 0 {
		t.Fatalf("expected explicit partial-isolation warning when SysProcAttr.Token is unavailable")
	}
}
