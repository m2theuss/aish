package ui

import (
	"context"
	"testing"
	"time"

	"github.com/matheusmota/aish/internal/clipimage"
	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/i18n"
	"github.com/matheusmota/aish/internal/terminal"
	"github.com/matheusmota/aish/internal/vault"
)

type noImageReader struct{}

func (noImageReader) Image(context.Context) (clipimage.Image, error) {
	return clipimage.Image{}, clipimage.ErrNoImage
}

// connectedTab opens a tab against the in-memory SSH test server and waits until it is connected.
func connectedTab(t *testing.T, profiles ...config.CLIProfile) (*App, *TabSession) {
	t.Helper()
	i18n.Set(i18n.EN)
	host, port := startE2ESSHServer(t, t.TempDir(), "pw")
	paths := config.NewAppPaths(t.TempDir())
	if err := paths.EnsureDir(); err != nil {
		t.Fatal(err)
	}
	cat, err := config.OpenCatalog(paths.CatalogPath())
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewMemoryVault()
	ref, _ := v.Put(vault.NewPasswordSecret("pw"))
	reg := config.DefaultProfileRegistry()
	for _, p := range profiles {
		if err := reg.Upsert(p); err != nil {
			t.Fatal(err)
		}
	}
	srv, err := cat.AddServer(config.ServerEntry{Name: "T", Color: "#10B981", Host: host, Port: port, Username: "ops", AuthMethod: config.AuthPassword, CredentialRef: ref})
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(paths, cat, reg, v)
	if err := app.OpenServerTab(srv); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.CloseAllTabs)
	sess := app.tabs[0].session
	sess.SetImageReader(noImageReader{}) // never probe the real clipboard in tests

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		st, msg, _, _, tofu, _ := sess.StatusSnapshot()
		if tofu != nil {
			tofu.Resolve(true)
		}
		if st == SessionError {
			t.Fatalf("connect failed: %s", msg)
		}
		if st == SessionConnected {
			time.Sleep(100 * time.Millisecond)
			return app, sess
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out connecting")
	return nil, nil
}

func typeLine(sess *TabSession, line string) {
	for _, r := range line {
		sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: r})
	}
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEnter})
}

func waitFor(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
