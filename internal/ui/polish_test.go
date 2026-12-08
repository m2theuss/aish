package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/i18n"
	"github.com/matheusmota/aish/internal/sshx"
	"github.com/matheusmota/aish/internal/vault"
)

func TestZoomLimitsAndShortcuts(t *testing.T) {
	ResetZoom()
	defer ResetZoom()
	for i := 0; i < 100; i++ {
		AdjustZoom(zoomStep)
	}
	if ZoomPercent() != zoomMax {
		t.Fatalf("max zoom = %d", ZoomPercent())
	}
	for i := 0; i < 100; i++ {
		AdjustZoom(-zoomStep)
	}
	if ZoomPercent() != zoomMin {
		t.Fatalf("min zoom = %d", ZoomPercent())
	}
	if d, _, ok := zoomKey("="); !ok || d != zoomStep {
		t.Fatal("= should zoom in")
	}
	if d, _, ok := zoomKey("-"); !ok || d != -zoomStep {
		t.Fatal("- should zoom out")
	}
	if _, reset, ok := zoomKey("0"); !ok || !reset {
		t.Fatal("0 should reset")
	}
	if _, _, ok := zoomKey("a"); ok {
		t.Fatal("a is not a zoom key")
	}
	ResetZoom()
	if float32(terminalFontSize()) != baseFontSp {
		t.Fatal("default font size mismatch")
	}
}

func TestModeLabelsNoDegreeAndDistinctColors(t *testing.T) {
	for _, l := range i18n.Languages {
		i18n.Set(l)
		for _, k := range []string{"mode.read", "mode.edit"} {
			v := i18n.T(k)
			if strings.ContainsAny(v, "°●º") {
				t.Errorf("%s %s has marker: %q", l, k, v)
			}
		}
		if i18n.T("mode.read") == i18n.T("mode.edit") {
			t.Errorf("%s modes identical", l)
		}
	}
	i18n.Set(i18n.EN)
	if colReadOnly == colWriteMode || colReadOnlyBg == colWriteModeBg {
		t.Fatal("mode colors must differ")
	}
}

func TestServerFormHasNoHardcodedWindowsPath(t *testing.T) {
	src, err := os.ReadFile("modals.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, bad := range []string{"C:\\\\Users", "Caminho da chave", "Prod Nginx"} {
		if strings.Contains(s, bad) {
			t.Errorf("modals.go still contains %q", bad)
		}
	}
}

func TestNoLegacyHardcodedLabels(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`IA local|IA LOCAL|Somente Leitura|prod nginx`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		if re.Match(b) {
			t.Errorf("%s has a legacy label", f)
		}
	}
	for _, l := range i18n.Languages {
		i18n.Set(l)
		if strings.Contains(strings.ToLower(i18n.T("agent.label")), "ia local") {
			t.Error("agent label not renamed")
		}
		if strings.Contains(strings.ToLower(i18n.T("server.name.ph")), "nginx 01") {
			t.Error("example not replaced")
		}
	}
	i18n.Set(i18n.EN)
}

func TestDeleteServerRemovesCredential(t *testing.T) {
	dir := t.TempDir()
	cat, err := config.OpenCatalog(filepath.Join(dir, "servers.json"))
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewMemoryVault()
	ref, _ := v.Put(vault.NewPasswordSecret("x"))
	srv, err := cat.AddServer(config.ServerEntry{Name: "a", Color: "#3B82F6", Host: "h", Port: 22, Username: "u", AuthMethod: config.AuthPassword, CredentialRef: ref})
	if err != nil {
		t.Fatal(err)
	}
	if err := deleteServer(cat, v, srv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Get(ref); err == nil {
		t.Fatal("credential should be gone")
	}
	// Server with missing credential and a system_keys server (no ref) delete fine.
	s2, err := cat.AddServer(config.ServerEntry{Name: "b", Color: "#3B82F6", Host: "h", Port: 22, Username: "u", AuthMethod: config.AuthSystemKeys})
	if err != nil {
		t.Fatalf("system_keys without ref must be valid: %v", err)
	}
	if err := deleteServer(cat, v, s2.ID); err != nil {
		t.Fatal(err)
	}
}

func TestCancelKeepsServer(t *testing.T) {
	var s serverActions
	s.askDelete(config.ServerEntry{ID: "x", Name: "n"})
	if !s.active() || s.confirmFor == nil {
		t.Fatal("confirmation should be pending")
	}
	s.confirmFor = nil
	if s.active() {
		t.Fatal("cancel should clear state")
	}
}

func TestAuthErrorMessageLocalized(t *testing.T) {
	i18n.Set(i18n.PTBR)
	defer i18n.Set(i18n.EN)
	msg := authErrorMessage(&sshx.AuthError{})
	if strings.Contains(msg, "attempted methods") || !strings.Contains(msg, "Nenhum método") {
		t.Fatalf("unexpected: %q", msg)
	}
	msg = authErrorMessage(&sshx.AuthError{Tried: []string{"ssh-agent"}, Skipped: []string{"id_rsa (requires passphrase)"}})
	if !strings.Contains(msg, "agente SSH") || !strings.Contains(msg, "id_rsa") {
		t.Fatalf("unexpected: %q", msg)
	}
}
