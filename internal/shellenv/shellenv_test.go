package shellenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeExe(t *testing.T, dir, name string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func emptyPath() *string { s := ""; return &s }

func TestFindsAgentInCommonDirWhenProcessPathIsEmpty(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix layout")
	}
	home := t.TempDir()
	want := writeExe(t, filepath.Join(home, ".local", "bin"), "claude")
	r := &Resolver{Home: home, ProcessPath: emptyPath(), LoginPath: func(context.Context) (string, error) { return "", errors.New("no shell") }}
	got, err := r.LookPath("claude")
	if err != nil || got != want {
		t.Fatalf("LookPath = %q, %v; want %q", got, err, want)
	}
	if !strings.Contains(r.Path(), filepath.Join(home, ".local", "bin")) {
		t.Fatalf("extended PATH missing common dir: %s", r.Path())
	}
}

func TestFindsAgentOnLoginShellPath(t *testing.T) {
	dir := t.TempDir()
	want := writeExe(t, dir, "myagent")
	r := &Resolver{Home: t.TempDir(), ProcessPath: emptyPath(), LoginPath: func(context.Context) (string, error) { return dir, nil }}
	if got, err := r.LookPath("myagent"); err != nil || got != want {
		t.Fatalf("LookPath = %q, %v", got, err)
	}
}

func TestLoginShellFailureDoesNotBlock(t *testing.T) {
	r := &Resolver{Home: t.TempDir(), ProcessPath: emptyPath(), LoginPath: func(ctx context.Context) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}
	start := time.Now()
	_, err := r.LookPath("definitely-missing-agent")
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Name != "definitely-missing-agent" {
		t.Fatalf("want NotFoundError, got %v", err)
	}
	if time.Since(start) > loginShellTimeout+2*time.Second {
		t.Fatal("login shell lookup must be bounded by its timeout")
	}
}

func TestEnvReplacesPathAndDeduplicates(t *testing.T) {
	r := &Resolver{Home: "/h", ProcessPath: func() *string { s := "/a:/a:/b"; return &s }(), LoginPath: func(context.Context) (string, error) { return "/b:/c", nil }}
	env := r.Env([]string{"FOO=1", "PATH=/old"})
	var paths int
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			paths++
			if !strings.HasPrefix(kv, "PATH=/a:/b:/c") {
				t.Fatalf("unexpected PATH %q", kv)
			}
		}
	}
	if paths != 1 {
		t.Fatalf("PATH entries = %d", paths)
	}
}

func TestExtractMarkedIgnoresShellNoise(t *testing.T) {
	got, err := extractMarked("motd garbage\n" + beginMarker + "/x:/y" + endMarker + "\nbye")
	if err != nil || got != "/x:/y" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := extractMarked("nothing"); err == nil {
		t.Fatal("expected error without markers")
	}
}
