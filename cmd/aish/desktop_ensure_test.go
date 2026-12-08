package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/matheusmota/aish/internal/ui"
)

func TestEnsureDesktopToIsIdempotentAndUpdatesMovedBinary(t *testing.T) {
	home := t.TempDir()
	exe1 := filepath.Join(home, "bin", "aish")
	var cacheCalls int
	run := func(name string, args ...string) error {
		cacheCalls++
		return nil
	}

	updated, err := ensureDesktopTo(home, exe1, ui.LogoPNG(), run)
	if err != nil || !updated {
		t.Fatalf("first ensureDesktopTo = (%v, %v), want (true, nil)", updated, err)
	}
	if cacheCalls == 0 {
		t.Fatal("expected icon/desktop caches to refresh on first sync")
	}

	// Second call with identical path must be a fast no-op.
	cacheCalls = 0
	updated, err = ensureDesktopTo(home, exe1, ui.LogoPNG(), run)
	if err != nil || updated {
		t.Fatalf("second ensureDesktopTo = (%v, %v), want (false, nil)", updated, err)
	}
	if cacheCalls != 0 {
		t.Fatalf("second idempotent sync must not re-run cache tools (got %d calls)", cacheCalls)
	}

	// Moving portable binary to another path triggers re-sync.
	exe2 := filepath.Join(home, "downloads", "aish")
	updated, err = ensureDesktopTo(home, exe2, ui.LogoPNG(), run)
	if err != nil || !updated {
		t.Fatalf("moved binary ensureDesktopTo = (%v, %v), want (true, nil)", updated, err)
	}
	desktopBytes, err := os.ReadFile(filepath.Join(home, ".local", "share", "applications", "aish.desktop"))
	if err != nil || string(desktopBytes) != desktopEntry(exe2) {
		t.Fatalf("desktop entry not updated for moved executable: err=%v\n%s", err, desktopBytes)
	}
}
