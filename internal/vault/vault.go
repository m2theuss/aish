package vault

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// RefPrefix prefixes every opaque credential identifier stored in server metadata.
const RefPrefix = "aish:cred:"

// CredentialKind distinguishes password-based from private-key SSH secrets.
type CredentialKind string

const (
	KindPassword   CredentialKind = "password"
	KindPrivateKey CredentialKind = "private_key"
)

var (
	ErrSecretNotFound   = errors.New("credential not found in native OS vault")
	ErrInvalidRef       = errors.New("invalid credential reference (expected aish:cred:<uuidv4>)")
	ErrEmptySecret      = errors.New("credential secret cannot be empty")
	ErrInvalidSecret    = errors.New("invalid credential secret payload")
	ErrCorruptSecret    = errors.New("corrupt credential payload in native OS vault")
	ErrVaultUnavailable = errors.New("native OS credential vault is unavailable")
	ErrVaultLocked      = errors.New("native OS credential vault is locked")
)

var refRegex = regexp.MustCompile(`^aish:cred:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Secret represents sensitive SSH authentication material kept exclusively in the OS vault.
type Secret struct {
	Kind       CredentialKind `json:"kind"`
	Password   string         `json:"password,omitempty"`
	PrivateKey string         `json:"private_key,omitempty"`
	Passphrase string         `json:"passphrase,omitempty"`
}

// NewPasswordSecret constructs a password-based SSH Secret.
func NewPasswordSecret(password string) Secret {
	return Secret{
		Kind:     KindPassword,
		Password: password,
	}
}

// NewPrivateKeySecret constructs a private-key SSH Secret with an optional key passphrase.
func NewPrivateKeySecret(privateKeyPEM, passphrase string) Secret {
	return Secret{
		Kind:       KindPrivateKey,
		PrivateKey: privateKeyPEM,
		Passphrase: passphrase,
	}
}

// Validate checks that Secret contains well-formed authentication material for its Kind.
func (s Secret) Validate() error {
	switch s.Kind {
	case KindPassword:
		if s.Password == "" {
			return fmt.Errorf("%w: password is empty", ErrEmptySecret)
		}
		if s.PrivateKey != "" || s.Passphrase != "" {
			return fmt.Errorf("%w: password secret cannot carry private_key or passphrase", ErrInvalidSecret)
		}
	case KindPrivateKey:
		if strings.TrimSpace(s.PrivateKey) == "" {
			return fmt.Errorf("%w: private_key is empty", ErrEmptySecret)
		}
		if s.Password != "" {
			return fmt.Errorf("%w: private_key secret cannot carry password field", ErrInvalidSecret)
		}
	default:
		return fmt.Errorf("%w: unsupported credential kind %q", ErrInvalidSecret, s.Kind)
	}
	return nil
}

// Vault defines operations against the operating system's native credential store.
type Vault interface {
	Put(secret Secret) (ref string, err error)
	Set(ref string, secret Secret) error
	Get(ref string) (Secret, error)
	Delete(ref string) error
}

type rawBackend interface {
	writeRaw(ref string, blob []byte) error
	readRaw(ref string) ([]byte, error)
	deleteRaw(ref string) error
}

// OSVault implements Vault over a platform-native or mock rawBackend.
type OSVault struct {
	backend rawBackend
}

// NewSystemVault returns a Vault backed by Win32 Credential Manager on Windows
// or D-Bus Secret Service (org.freedesktop.secrets) on Linux.
func NewSystemVault() *OSVault {
	return &OSVault{backend: newPlatformBackend()}
}

// NewMemoryVault returns an in-memory Vault implementation for isolated unit tests.
func NewMemoryVault() *OSVault {
	return &OSVault{backend: newMemoryBackend()}
}

// NewCredentialRef generates a cryptographically random opaque reference aish:cred:<uuidv4>.
func NewCredentialRef() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate credential uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	var u [36]byte
	hex.Encode(u[0:8], b[0:4])
	u[8] = '-'
	hex.Encode(u[9:13], b[4:6])
	u[13] = '-'
	hex.Encode(u[14:18], b[6:8])
	u[18] = '-'
	hex.Encode(u[19:23], b[8:10])
	u[23] = '-'
	hex.Encode(u[24:36], b[10:16])
	return RefPrefix + string(u[:]), nil
}

// ValidateRef verifies that ref matches aish:cred:<uuidv4>.
func ValidateRef(ref string) error {
	if !refRegex.MatchString(ref) {
		return fmt.Errorf("%w: %q", ErrInvalidRef, ref)
	}
	return nil
}

// Put generates a fresh opaque UUID reference, stores secret in the vault, and returns the reference.
func (v *OSVault) Put(secret Secret) (string, error) {
	if err := secret.Validate(); err != nil {
		return "", err
	}
	ref, err := NewCredentialRef()
	if err != nil {
		return "", err
	}
	if err := v.Set(ref, secret); err != nil {
		return "", err
	}
	return ref, nil
}

// Set creates or overwrites the secret stored at an existing opaque UUID reference.
func (v *OSVault) Set(ref string, secret Secret) error {
	if err := ValidateRef(ref); err != nil {
		return err
	}
	if err := secret.Validate(); err != nil {
		return err
	}
	blob, err := json.Marshal(secret)
	if err != nil {
		return fmt.Errorf("encode secret payload: %w", err)
	}
	defer clear(blob)

	return v.backend.writeRaw(ref, blob)
}

// Get fetches and decodes the SSH secret associated with ref.
func (v *OSVault) Get(ref string) (Secret, error) {
	if err := ValidateRef(ref); err != nil {
		return Secret{}, err
	}
	blob, err := v.backend.readRaw(ref)
	if err != nil {
		return Secret{}, err
	}
	defer clear(blob)

	dec := json.NewDecoder(bytes.NewReader(blob))
	dec.DisallowUnknownFields()
	var secret Secret
	if err := dec.Decode(&secret); err != nil {
		return Secret{}, fmt.Errorf("%w: %v", ErrCorruptSecret, err)
	}
	if err := secret.Validate(); err != nil {
		return Secret{}, fmt.Errorf("%w: %v", ErrCorruptSecret, err)
	}
	return secret, nil
}

// Delete removes the secret stored under ref from the OS vault.
func (v *OSVault) Delete(ref string) error {
	if err := ValidateRef(ref); err != nil {
		return err
	}
	return v.backend.deleteRaw(ref)
}

type memoryBackend struct {
	mu    sync.RWMutex
	items map[string][]byte
}

func newMemoryBackend() *memoryBackend {
	return &memoryBackend{items: make(map[string][]byte)}
}

func (m *memoryBackend) writeRaw(ref string, blob []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(blob))
	copy(cp, blob)
	if prev, ok := m.items[ref]; ok {
		clear(prev)
	}
	m.items[ref] = cp
	return nil
}

func (m *memoryBackend) readRaw(ref string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	val, ok := m.items[ref]
	if !ok {
		return nil, ErrSecretNotFound
	}
	cp := make([]byte, len(val))
	copy(cp, val)
	return cp, nil
}

func (m *memoryBackend) deleteRaw(ref string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	prev, ok := m.items[ref]
	if !ok {
		return ErrSecretNotFound
	}
	clear(prev)
	delete(m.items, ref)
	return nil
}
