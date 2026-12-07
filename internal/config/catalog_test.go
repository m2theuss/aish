package config

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestOpenCatalogDirectLaunchAndPersistence(t *testing.T) {
	paths := NewAppPaths(t.TempDir())
	catPath := paths.CatalogPath()

	exists, err := CatalogExists(catPath)
	if err != nil {
		t.Fatalf("CatalogExists unexpected error: %v", err)
	}
	if exists {
		t.Fatalf("expected catalog not to exist initially")
	}

	// Direct launch without existing file opens an empty catalog immediately.
	store, err := OpenCatalog(catPath)
	if err != nil {
		t.Fatalf("OpenCatalog on missing file failed: %v", err)
	}
	if len(store.Servers()) != 0 {
		t.Fatalf("expected empty server list initially")
	}

	const validRef = "aish:cred:11111111-2222-4333-8444-555555555555"
	created, err := store.AddServer(ServerEntry{
		Name:          "Prod Nginx Edge",
		Color:         "#ef4444",
		Host:          "203.0.113.42",
		Port:          2222,
		Username:      "deploy",
		AuthMethod:    AuthPrivateKey,
		CredentialRef: validRef,
	})
	if err != nil {
		t.Fatalf("AddServer failed: %v", err)
	}

	// Reopening loads saved metadata directly without any PIN/password prompt.
	reopened, err := OpenCatalog(catPath)
	if err != nil {
		t.Fatalf("OpenCatalog reopen failed: %v", err)
	}
	got, ok := reopened.GetServer(created.ID)
	if !ok {
		t.Fatalf("saved server %q not found after reopen", created.ID)
	}
	if got.Name != "Prod Nginx Edge" || got.Color != "#EF4444" || got.Host != "203.0.113.42" || got.Port != 2222 || got.Username != "deploy" || got.CredentialRef != validRef {
		t.Fatalf("unexpected server entry after reopen: %+v", got)
	}
}

func TestCatalogRejectsRawSecretsAndPersistsOnlyOpaqueRefs(t *testing.T) {
	paths := NewAppPaths(t.TempDir())
	catPath := paths.CatalogPath()

	store, err := OpenCatalog(catPath)
	if err != nil {
		t.Fatalf("OpenCatalog failed: %v", err)
	}

	for _, forbiddenRef := range []string{
		"SuperSecretSSHPassword123!",
		"-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAABG5vbmU=",
		"",
		"aish:cred:not-a-uuid",
	} {
		_, err := store.AddServer(ServerEntry{
			Name:          "Rejected Server",
			Host:          "192.0.2.10",
			Username:      "root",
			AuthMethod:    AuthPassword,
			CredentialRef: forbiddenRef,
		})
		if !errors.Is(err, ErrInvalidCredentialRef) {
			t.Fatalf("expected ErrInvalidCredentialRef for ref %q, got %v", forbiddenRef, err)
		}
	}

	const opaqueRef = "aish:cred:aaaaaaaa-bbbb-4ccc-9ddd-eeeeeeeeeeee"
	if _, err := store.AddServer(ServerEntry{
		Name:          "Database Primary Alpha",
		Color:         "#10B981",
		Host:          "db-alpha.internal.example",
		Username:      "postgres",
		AuthMethod:    AuthPassword,
		CredentialRef: opaqueRef,
	}); err != nil {
		t.Fatalf("AddServer with valid opaque ref failed: %v", err)
	}

	raw, err := os.ReadFile(catPath)
	if err != nil {
		t.Fatalf("ReadFile(servers.json) failed: %v", err)
	}
	if !strings.Contains(string(raw), opaqueRef) {
		t.Fatalf("expected opaque vault reference %q in servers.json", opaqueRef)
	}
}

func TestCatalogCRUDFilterAndCorruptHandling(t *testing.T) {
	paths := NewAppPaths(t.TempDir())
	catPath := paths.CatalogPath()

	store, err := OpenCatalog(catPath)
	if err != nil {
		t.Fatalf("OpenCatalog failed: %v", err)
	}

	s1, err := store.AddServer(ServerEntry{
		Name:          "API Gateway",
		Host:          "10.10.1.5",
		Username:      "ubuntu",
		AuthMethod:    AuthPrivateKey,
		CredentialRef: "aish:cred:12345678-1234-4123-8123-1234567890ab",
	})
	if err != nil {
		t.Fatalf("AddServer s1 failed: %v", err)
	}
	if s1.Port != DefaultSSHPort || s1.Color != DefaultServerColor {
		t.Fatalf("expected default port 22 and color %s, got port=%d color=%s", DefaultServerColor, s1.Port, s1.Color)
	}

	s2, err := store.AddServer(ServerEntry{
		Name:          "Redis Cache",
		Host:          "cache.prod.local",
		Port:          2200,
		Username:      "admin",
		AuthMethod:    AuthPassword,
		CredentialRef: "aish:cred:87654321-4321-4321-9321-ba0987654321",
	})
	if err != nil {
		t.Fatalf("AddServer s2 failed: %v", err)
	}

	filtered := store.FilterServers("CACHE")
	if len(filtered) != 1 || filtered[0].ID != s2.ID {
		t.Fatalf("FilterServers(CACHE) = %+v, want only s2", filtered)
	}
	filteredByIP := store.FilterServers("10.10.1")
	if len(filteredByIP) != 1 || filteredByIP[0].ID != s1.ID {
		t.Fatalf("FilterServers(10.10.1) = %+v, want only s1", filteredByIP)
	}

	s1.Name = "API Gateway v2"
	updated, err := store.UpdateServer(s1)
	if err != nil {
		t.Fatalf("UpdateServer failed: %v", err)
	}
	if updated.Name != "API Gateway v2" {
		t.Fatalf("updated.Name = %q", updated.Name)
	}

	removed, err := store.DeleteServer(s2.ID)
	if err != nil {
		t.Fatalf("DeleteServer failed: %v", err)
	}
	if removed.ID != s2.ID {
		t.Fatalf("removed.ID = %q, want %q", removed.ID, s2.ID)
	}

	reopened, err := OpenCatalog(catPath)
	if err != nil {
		t.Fatalf("OpenCatalog after CRUD failed: %v", err)
	}
	all := reopened.Servers()
	if len(all) != 1 || all[0].Name != "API Gateway v2" {
		t.Fatalf("unexpected servers after reopen: %+v", all)
	}

	corruptPath := catPath + ".corrupt"
	if err := os.WriteFile(corruptPath, []byte(`{"version":999,"servers":[]}`), 0o600); err != nil {
		t.Fatalf("WriteFile(corrupt) failed: %v", err)
	}
	if _, err := OpenCatalog(corruptPath); !errors.Is(err, ErrCorruptCatalog) {
		t.Fatalf("expected ErrCorruptCatalog for unsupported version, got %v", err)
	}
}
