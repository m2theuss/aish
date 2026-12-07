package vault

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
)

func generateRSA4096PEM(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		t.Fatalf("rsa.GenerateKey(4096) failed: %v", err)
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	block := &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: der,
	}
	return string(pem.EncodeToMemory(block))
}

func TestVaultContractWithMockMemoryBackend(t *testing.T) {
	v := NewMemoryVault()

	// 1. Password credential lifecycle
	pwRef, err := v.Put(NewPasswordSecret("SshP@ssw0rd!2026"))
	if err != nil {
		t.Fatalf("Put(password) failed: %v", err)
	}
	if !strings.HasPrefix(pwRef, RefPrefix) {
		t.Fatalf("expected opaque ref prefix %q, got %q", RefPrefix, pwRef)
	}

	gotPW, err := v.Get(pwRef)
	if err != nil {
		t.Fatalf("Get(pwRef) failed: %v", err)
	}
	if gotPW.Kind != KindPassword || gotPW.Password != "SshP@ssw0rd!2026" {
		t.Fatalf("unexpected password secret: %+v", gotPW)
	}

	// 2. Private key + passphrase credential lifecycle (RSA-4096 > 3 KB)
	rsaPEM := generateRSA4096PEM(t)
	keyRef, err := v.Put(NewPrivateKeySecret(rsaPEM, "KeyPassphrase#42"))
	if err != nil {
		t.Fatalf("Put(private_key) failed: %v", err)
	}

	gotKey, err := v.Get(keyRef)
	if err != nil {
		t.Fatalf("Get(keyRef) failed: %v", err)
	}
	if gotKey.Kind != KindPrivateKey || gotKey.PrivateKey != rsaPEM || gotKey.Passphrase != "KeyPassphrase#42" {
		t.Fatalf("private key round-trip mismatch")
	}

	// 3. Overwrite in place via Set (e.g. rotating private key to unencrypted key)
	if err := v.Set(keyRef, NewPrivateKeySecret("-----BEGIN OPENSSH PRIVATE KEY-----\ned25519-sample\n-----END OPENSSH PRIVATE KEY-----", "")); err != nil {
		t.Fatalf("Set(keyRef) overwrite failed: %v", err)
	}
	gotUpdated, err := v.Get(keyRef)
	if err != nil {
		t.Fatalf("Get(keyRef) after overwrite failed: %v", err)
	}
	if gotUpdated.Passphrase != "" || !strings.Contains(gotUpdated.PrivateKey, "ed25519-sample") {
		t.Fatalf("unexpected secret after overwrite: %+v", gotUpdated)
	}

	// 4. Delete and verify ErrSecretNotFound
	if err := v.Delete(pwRef); err != nil {
		t.Fatalf("Delete(pwRef) failed: %v", err)
	}
	if _, err := v.Get(pwRef); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("expected ErrSecretNotFound after delete, got %v", err)
	}
	if err := v.Delete(pwRef); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("expected ErrSecretNotFound on double delete, got %v", err)
	}
}

type faultyBackend struct {
	inner   *memoryBackend
	readErr error
	corrupt bool
}

func (f *faultyBackend) writeRaw(ref string, blob []byte) error {
	return f.inner.writeRaw(ref, blob)
}

func (f *faultyBackend) readRaw(ref string) ([]byte, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	if f.corrupt {
		return []byte("{not-json"), nil
	}
	return f.inner.readRaw(ref)
}

func (f *faultyBackend) deleteRaw(ref string) error {
	return f.inner.deleteRaw(ref)
}

func TestVaultValidationAndErrorHandling(t *testing.T) {
	v := NewMemoryVault()

	if _, err := v.Put(NewPasswordSecret("")); !errors.Is(err, ErrEmptySecret) {
		t.Fatalf("expected ErrEmptySecret for empty password, got %v", err)
	}
	if _, err := v.Put(NewPrivateKeySecret("  ", "pass")); !errors.Is(err, ErrEmptySecret) {
		t.Fatalf("expected ErrEmptySecret for empty private key, got %v", err)
	}
	if _, err := v.Put(Secret{Kind: "oauth"}); !errors.Is(err, ErrInvalidSecret) {
		t.Fatalf("expected ErrInvalidSecret for invalid kind, got %v", err)
	}
	if _, err := v.Get("plaintext-ref"); !errors.Is(err, ErrInvalidRef) {
		t.Fatalf("expected ErrInvalidRef, got %v", err)
	}
	if err := v.Set("aish:cred:invalid", NewPasswordSecret("abc")); !errors.Is(err, ErrInvalidRef) {
		t.Fatalf("expected ErrInvalidRef on Set, got %v", err)
	}
	if err := v.Delete("aish:cred:invalid"); !errors.Is(err, ErrInvalidRef) {
		t.Fatalf("expected ErrInvalidRef on Delete, got %v", err)
	}

	fb := &faultyBackend{inner: newMemoryBackend()}
	fv := &OSVault{backend: fb}
	ref, err := fv.Put(NewPasswordSecret("secret"))
	if err != nil {
		t.Fatalf("fv.Put failed: %v", err)
	}

	fb.corrupt = true
	if _, err := fv.Get(ref); !errors.Is(err, ErrCorruptSecret) {
		t.Fatalf("expected ErrCorruptSecret, got %v", err)
	}

	fb.corrupt = false
	fb.readErr = ErrVaultLocked
	if _, err := fv.Get(ref); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
}
