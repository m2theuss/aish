package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetKeepsOtherKeysAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	if err := Set(dir, "language", "pt-BR"); err != nil {
		t.Fatal(err)
	}
	if err := Set(dir, "zoom", 160); err != nil {
		t.Fatal(err)
	}
	if err := Set(dir, "language", "en"); err != nil {
		t.Fatal(err)
	}
	if n, ok := GetInt(dir, "zoom"); !ok || n != 160 {
		t.Fatalf("zoom lost: %d %v", n, ok)
	}
	if raw, ok := Get(dir, "language"); !ok || string(raw) != `"en"` {
		t.Fatalf("language: %s %v", raw, ok)
	}
	if s, ok := GetString(dir, "language"); !ok || s != "en" {
		t.Fatalf("GetString(language) = (%q, %v), want (en, true)", s, ok)
	}
	if _, ok := GetString(dir, "zoom"); ok {
		t.Fatal("GetString must return false for integer values")
	}
}

func TestSetKeepsUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(`{"future":{"a":1},"language":"en"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Set(dir, "zoom", 120); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, FileName))
	if !strings.Contains(string(b), `"future"`) || !strings.Contains(string(b), `"zoom": 120`) {
		t.Fatalf("unknown key lost: %s", b)
	}
}

func TestSetIsPrivateAtomicAndLeavesNoTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		if err := Set(dir, "zoom", 100+i); err != nil {
			t.Fatal(err)
		}
	}
	fi, err := os.Stat(filepath.Join(dir, FileName))
	if err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("want settings.json regular file, got %v %v", fi, err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("want mode 0600, got %v", fi.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("only settings.json may remain, got %v", entries)
	}
}

func TestSetCreatesTheDirectoryAndReplacesACorruptFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "aish")
	if err := Set(dir, "zoom", 90); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := Get(dir, "zoom"); ok {
		t.Fatal("a corrupt file has no values")
	}
	if err := Set(dir, "zoom", 110); err != nil {
		t.Fatal(err)
	}
	if n, ok := GetInt(dir, "zoom"); !ok || n != 110 {
		t.Fatalf("got %d %v", n, ok)
	}
}

func TestGetIntRejectsNonIntegers(t *testing.T) {
	dir := t.TempDir()
	for _, body := range []string{`{"zoom":"abc"}`, `{"zoom":160.5}`, `{"zoom":null}`, `{"zoom":"160"}`, `{}`, `[]`} {
		_ = os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o600)
		if n, ok := GetInt(dir, "zoom"); ok {
			t.Errorf("%s must not give an integer, got %d", body, n)
		}
	}
	if _, ok := GetInt(filepath.Join(dir, "missing"), "zoom"); ok {
		t.Fatal("missing file has no values")
	}
	_ = os.WriteFile(filepath.Join(dir, FileName), []byte(`{"zoom":-5}`), 0o600)
	if n, ok := GetInt(dir, "zoom"); !ok || n != -5 {
		t.Fatal("range checking belongs to the caller")
	}
}
