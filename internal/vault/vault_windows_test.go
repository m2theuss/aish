//go:build windows

package vault

import (
	"errors"
	"testing"
)

func TestWin32CredentialManagerIntegration(t *testing.T) {
	v := NewSystemVault()

	rsaPEM := generateRSA4096PEM(t)
	if len(rsaPEM) <= 2560 {
		t.Fatalf("expected RSA-4096 PEM > 2560 bytes to exercise Win32 chunking, got %d bytes", len(rsaPEM))
	}

	ref, err := v.Put(NewPrivateKeySecret(rsaPEM, "Win32Passphrase!2026"))
	if err != nil {
		t.Fatalf("Win32 Put(RSA-4096 + passphrase) failed: %v", err)
	}
	t.Cleanup(func() {
		_ = v.Delete(ref)
	})

	gotKey, err := v.Get(ref)
	if err != nil {
		t.Fatalf("Win32 Get(RSA-4096) failed: %v", err)
	}
	if gotKey.Kind != KindPrivateKey || gotKey.PrivateKey != rsaPEM || gotKey.Passphrase != "Win32Passphrase!2026" {
		t.Fatalf("Win32 RSA-4096 secret mismatch after read")
	}

	// Verify auxiliary chunk #1 exists in Win32 Credential Manager while multi-chunk secret is active.
	if _, err := credReadEntry(chunkTarget(ref, 1)); err != nil {
		t.Fatalf("expected chunk #1 in Win32 Credential Manager for >2560B payload: %v", err)
	}

	// Overwrite same ref with a short password (1 chunk) and verify stale chunk #1 is cleaned up.
	if err := v.Set(ref, NewPasswordSecret("ShortWinPassword#99")); err != nil {
		t.Fatalf("Win32 Set(password overwrite) failed: %v", err)
	}
	if _, err := credReadEntry(chunkTarget(ref, 1)); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("expected stale chunk #1 to be purged after shrinking payload, got %v", err)
	}

	gotPW, err := v.Get(ref)
	if err != nil {
		t.Fatalf("Win32 Get(password) failed: %v", err)
	}
	if gotPW.Kind != KindPassword || gotPW.Password != "ShortWinPassword#99" {
		t.Fatalf("unexpected password from Win32 vault: %+v", gotPW)
	}

	// Delete and confirm complete removal from Win32 Credential Manager.
	if err := v.Delete(ref); err != nil {
		t.Fatalf("Win32 Delete(ref) failed: %v", err)
	}
	if _, err := v.Get(ref); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("expected ErrSecretNotFound after Win32 Delete, got %v", err)
	}
}
