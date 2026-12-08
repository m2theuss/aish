package main

import (
	"os"
	"testing"

	"github.com/matheusmota/aish/internal/config"
)

func TestInitProfilesAutoGeneratesAgentsJSONOnFirstRun(t *testing.T) {
	paths := config.NewAppPaths(t.TempDir())
	if err := paths.EnsureDir(); err != nil {
		t.Fatal(err)
	}
	reg := initProfiles(paths)
	if reg == nil || len(reg.Profiles) == 0 {
		t.Fatalf("expected non-empty profile registry, got %+v", reg)
	}
	if _, err := os.Stat(paths.ProfilesPath()); err != nil {
		t.Fatalf("expected agents.json to be auto-generated at %q: %v", paths.ProfilesPath(), err)
	}
}
