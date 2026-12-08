//go:build linux

package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxBuildFallsBackWithWarningWhenBwrapMissingOnPath(t *testing.T) {
	origPath := os.Getenv("PATH")
	emptyDir := t.TempDir()
	t.Setenv("PATH", emptyDir)
	defer os.Setenv("PATH", origPath)

	plan, err := Build(Spec{
		Level:       LevelStrict,
		ProfileName: "claude",
		Command:     "/bin/echo",
		Args:        []string{"ok"},
		Dir:         filepath.Join(emptyDir, "ws"),
		Home:        emptyDir,
	})
	if err != nil {
		t.Fatalf("Build with missing bwrap must degrade, not fail: %v", err)
	}
	if plan.Command != "/bin/echo" {
		t.Fatalf("expected fallback passthrough command /bin/echo, got %q", plan.Command)
	}
	if len(plan.Warnings) == 0 || !strings.Contains(plan.Warnings[0], "bwrap") {
		t.Fatalf("expected warning mentioning bwrap, got %v", plan.Warnings)
	}
}
