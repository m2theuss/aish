package ptyx

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLocalPTYSpawnDirEnvANSIAndResize(t *testing.T) {
	wsDir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var (
		cmd  string
		args []string
	)
	if runtime.GOOS == "windows" {
		cmd = "cmd.exe"
		args = []string{"/c", "cd && echo %AISH_TEST_VAR%"}
	} else {
		cmd = "/bin/sh"
		args = []string{"-c", `pwd && printf '\033[32m%s\033[0m\n' "$AISH_TEST_VAR"`}
	}

	sess, err := Spawn(ctx, SpawnOptions{
		Command: cmd,
		Args:    args,
		Dir:     wsDir,
		Env:     []string{"AISH_TEST_VAR=pty_ok_2026"},
		Cols:    100,
		Rows:    30,
	})
	if err != nil {
		t.Fatalf("Spawn failed: %v", err)
	}
	defer sess.Close()

	if err := sess.Resize(120, 40); err != nil {
		t.Fatalf("Resize failed: %v", err)
	}

	var out bytes.Buffer
	buf := make([]byte, 4096)
	for {
		n, readErr := sess.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if readErr != nil {
			if readErr != io.EOF {
				// On Linux /dev/ptmx returns EIO once slave side closes.
				if runtime.GOOS == "windows" && !strings.Contains(out.String(), "pty_ok_2026") {
					t.Fatalf("unexpected Read error: %v", readErr)
				}
			}
			break
		}
	}

	if err := sess.Wait(); err != nil {
		t.Fatalf("Wait returned error: %v", err)
	}

	text := out.String()
	if !strings.Contains(text, "pty_ok_2026") {
		t.Fatalf("PTY output missing env var value; got %q", text)
	}
	baseDir := filepath.Base(wsDir)
	if !strings.Contains(strings.ToLower(text), strings.ToLower(baseDir)) {
		t.Fatalf("PTY output missing workspace dir %q; got %q", baseDir, text)
	}
}

func TestLocalPTYCloseTerminatesHangingChildWithoutLeak(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var (
		cmd  string
		args []string
	)
	if runtime.GOOS == "windows" {
		cmd = "cmd.exe"
		args = []string{"/c", "ping -n 30 127.0.0.1 >nul"}
	} else {
		cmd = "/bin/sh"
		args = []string{"-c", "sleep 30"}
	}

	before := runtime.NumGoroutine()
	sess, err := Spawn(ctx, SpawnOptions{
		Command: cmd,
		Args:    args,
		Dir:     os.TempDir(),
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatalf("Spawn hanging child failed: %v", err)
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 1024)
		for {
			if _, err := sess.Read(buf); err != nil {
				return
			}
		}
	}()

	time.Sleep(150 * time.Millisecond)
	_ = sess.Close()

	select {
	case <-sess.Done():
	case <-time.After(3 * time.Second):
		t.Fatalf("child process did not exit after Close()")
	}

	select {
	case <-readDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("PTY reader goroutine leaked after Close()")
	}

	time.Sleep(50 * time.Millisecond)
	after := runtime.NumGoroutine()
	if after > before+2 {
		t.Fatalf("unexpected goroutine growth: before=%d after=%d", before, after)
	}
}
