package config

import (
	"slices"
	"testing"
)

func TestResolvedWritableDirsUsesBuiltinDefaultWhenOmitted(t *testing.T) {
	reg, err := ParseProfilesJSON([]byte(`{"version":1,"default_agent":"agy","profiles":[{"name":"agy","command":"agy"}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	got := resolvedWritableDirs(reg.Profiles[0])
	want := []string{".gemini", ".config/antigravity"}
	if !slices.Equal(got, want) {
		t.Fatalf("omitted writable_dirs = %v, want built-in default %v", got, want)
	}
}

func TestResolvedWritableDirsExplicitListWins(t *testing.T) {
	reg, err := ParseProfilesJSON([]byte(`{"version":1,"default_agent":"agy","profiles":[{"name":"agy","command":"agy","writable_dirs":[".mine"]},{"name":"agy2","command":"agy","writable_dirs":[]}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := resolvedWritableDirs(reg.Profiles[0]); !slices.Equal(got, []string{".mine"}) {
		t.Fatalf("explicit writable_dirs = %v, want [.mine]", got)
	}
	if got := resolvedWritableDirs(reg.Profiles[1]); len(got) != 0 {
		t.Fatalf("explicit empty writable_dirs = %v, want none", got)
	}
}

func TestResolvedWritableDirsCustomProfileHasNone(t *testing.T) {
	if got := resolvedWritableDirs(CLIProfile{Name: "my-agent"}); len(got) != 0 {
		t.Fatalf("custom profile without writable_dirs = %v, want none", got)
	}
}
