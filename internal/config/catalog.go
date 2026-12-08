package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	catalogFormatVersion = 1

	DefaultServerColor = "#3B82F6"
	DefaultSSHPort     = 22
)

// AuthMethod specifies how an SSH server authenticates using its OS vault credential reference.
type AuthMethod string

const (
	AuthPassword   AuthMethod = "password"
	AuthPrivateKey AuthMethod = "private_key"
	// AuthSystemKeys uses ssh-agent and the default ~/.ssh keys; no secret is stored.
	AuthSystemKeys AuthMethod = "system_keys"
)

var (
	ErrCorruptCatalog       = errors.New("corrupt or unsupported server catalog")
	ErrServerNotFound       = errors.New("server entry not found")
	ErrInvalidServer        = errors.New("invalid server entry")
	ErrInvalidCredentialRef = errors.New("credential_ref must be an opaque vault reference (aish:cred:<uuid>)")
)

var (
	hexColorRegex      = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	credentialRefRegex = regexp.MustCompile(`^aish:cred:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	uuidV4Regex        = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

// ServerEntry stores non-secret metadata for a saved SSH server.
// Sensitive credentials (passwords, private keys, passphrases) live exclusively in the OS vault.
type ServerEntry struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Color         string     `json:"color"`
	Host          string     `json:"host"`
	Port          int        `json:"port"`
	Username      string     `json:"username"`
	AuthMethod    AuthMethod `json:"auth_method"`
	CredentialRef string     `json:"credential_ref"`
	DefaultAgent  string     `json:"default_agent,omitempty"`
	// KeyPath is an optional private key file tried in addition to the default keys (system keys method).
	KeyPath   string    `json:"key_path,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type catalogPayload struct {
	Version int           `json:"version"`
	Servers []ServerEntry `json:"servers"`
}

// CatalogStore manages saved server metadata persisted directly in servers.json without a PIN gate.
type CatalogStore struct {
	mu      sync.RWMutex
	path    string
	payload catalogPayload
}

// CatalogExists reports whether a server catalog file already exists at path.
func CatalogExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("stat catalog %q: %w", path, err)
	}
	if info.IsDir() {
		return false, fmt.Errorf("%w: %q is a directory", ErrCorruptCatalog, path)
	}
	return true, nil
}

// OpenCatalog opens the local server metadata catalog at path directly on launch.
// If the file does not exist yet, an empty catalog ready for use is returned.
func OpenCatalog(path string) (*CatalogStore, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &CatalogStore{
				path: path,
				payload: catalogPayload{
					Version: catalogFormatVersion,
					Servers: []ServerEntry{},
				},
			}, nil
		}
		return nil, fmt.Errorf("read catalog %q: %w", path, err)
	}

	if len(bytes.TrimSpace(raw)) == 0 {
		return &CatalogStore{
			path: path,
			payload: catalogPayload{
				Version: catalogFormatVersion,
				Servers: []ServerEntry{},
			},
		}, nil
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var payload catalogPayload
	if err := dec.Decode(&payload); err != nil {
		return nil, fmt.Errorf("%w: decode catalog json: %v", ErrCorruptCatalog, err)
	}
	if payload.Version == 0 {
		payload.Version = catalogFormatVersion
	}
	if payload.Version != catalogFormatVersion {
		return nil, fmt.Errorf("%w: unsupported catalog version %d", ErrCorruptCatalog, payload.Version)
	}
	if payload.Servers == nil {
		payload.Servers = []ServerEntry{}
	}
	for i := range payload.Servers {
		if err := payload.Servers[i].Validate(); err != nil {
			return nil, fmt.Errorf("%w: entry %d: %v", ErrCorruptCatalog, i, err)
		}
	}

	return &CatalogStore{
		path:    path,
		payload: payload,
	}, nil
}

// Servers returns a copy of all saved server entries.
func (s *CatalogStore) Servers() []ServerEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ServerEntry, len(s.payload.Servers))
	copy(out, s.payload.Servers)
	return out
}

// GetServer retrieves a server entry by ID.
func (s *CatalogStore) GetServer(id string) (ServerEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, srv := range s.payload.Servers {
		if srv.ID == id {
			return srv, true
		}
	}
	return ServerEntry{}, false
}

// FilterServers narrows saved servers case-insensitively by Name, Host, or Username.
func (s *CatalogStore) FilterServers(query string) []ServerEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		out := make([]ServerEntry, len(s.payload.Servers))
		copy(out, s.payload.Servers)
		return out
	}

	out := make([]ServerEntry, 0, len(s.payload.Servers))
	for _, srv := range s.payload.Servers {
		if strings.Contains(strings.ToLower(srv.Name), q) ||
			strings.Contains(strings.ToLower(srv.Host), q) ||
			strings.Contains(strings.ToLower(srv.Username), q) {
			out = append(out, srv)
		}
	}
	return out
}

// AddServer validates, assigns an ID and timestamps, appends the entry, and persists servers.json.
func (s *CatalogStore) AddServer(entry ServerEntry) (ServerEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(entry.ID) == "" {
		id, err := newUUIDv4()
		if err != nil {
			return ServerEntry{}, err
		}
		entry.ID = id
	}
	entry = normalizeServerEntry(entry)
	now := time.Now().UTC().Truncate(time.Millisecond)
	entry.CreatedAt = now
	entry.UpdatedAt = now

	if err := entry.Validate(); err != nil {
		return ServerEntry{}, err
	}
	for _, existing := range s.payload.Servers {
		if existing.ID == entry.ID {
			return ServerEntry{}, fmt.Errorf("%w: duplicate server id %q", ErrInvalidServer, entry.ID)
		}
	}

	s.payload.Servers = append(s.payload.Servers, entry)
	if err := s.saveLocked(); err != nil {
		s.payload.Servers = s.payload.Servers[:len(s.payload.Servers)-1]
		return ServerEntry{}, err
	}
	return entry, nil
}

// UpdateServer replaces an existing server entry by ID and persists servers.json.
func (s *CatalogStore) UpdateServer(entry ServerEntry) (ServerEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry = normalizeServerEntry(entry)
	idx := -1
	for i, existing := range s.payload.Servers {
		if existing.ID == entry.ID {
			idx = i
			entry.CreatedAt = existing.CreatedAt
			break
		}
	}
	if idx < 0 {
		return ServerEntry{}, fmt.Errorf("%w: %q", ErrServerNotFound, entry.ID)
	}

	entry.UpdatedAt = time.Now().UTC().Truncate(time.Millisecond)
	if err := entry.Validate(); err != nil {
		return ServerEntry{}, err
	}

	prev := s.payload.Servers[idx]
	s.payload.Servers[idx] = entry
	if err := s.saveLocked(); err != nil {
		s.payload.Servers[idx] = prev
		return ServerEntry{}, err
	}
	return entry, nil
}

// DeleteServer removes a server entry by ID, persists servers.json, and returns the removed entry.
func (s *CatalogStore) DeleteServer(id string) (ServerEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	var removed ServerEntry
	for i, existing := range s.payload.Servers {
		if existing.ID == id {
			idx = i
			removed = existing
			break
		}
	}
	if idx < 0 {
		return ServerEntry{}, fmt.Errorf("%w: %q", ErrServerNotFound, id)
	}

	backup := append([]ServerEntry(nil), s.payload.Servers...)
	s.payload.Servers = append(s.payload.Servers[:idx], s.payload.Servers[idx+1:]...)
	if err := s.saveLocked(); err != nil {
		s.payload.Servers = backup
		return ServerEntry{}, err
	}
	return removed, nil
}

// Validate checks all required fields of a ServerEntry and ensures CredentialRef is an opaque vault reference.
func (e ServerEntry) Validate() error {
	if !uuidV4Regex.MatchString(e.ID) {
		return fmt.Errorf("%w: invalid id %q (expected UUIDv4)", ErrInvalidServer, e.ID)
	}
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("%w: server name cannot be empty", ErrInvalidServer)
	}
	if !hexColorRegex.MatchString(e.Color) {
		return fmt.Errorf("%w: invalid color %q (expected #RRGGBB)", ErrInvalidServer, e.Color)
	}
	if strings.TrimSpace(e.Host) == "" || strings.ContainsAny(e.Host, " \t\r\n") {
		return fmt.Errorf("%w: invalid host %q", ErrInvalidServer, e.Host)
	}
	if e.Port < 1 || e.Port > 65535 {
		return fmt.Errorf("%w: port %d out of range [1, 65535]", ErrInvalidServer, e.Port)
	}
	if strings.TrimSpace(e.Username) == "" || strings.ContainsAny(e.Username, "\r\n") {
		return fmt.Errorf("%w: invalid username %q", ErrInvalidServer, e.Username)
	}
	switch e.AuthMethod {
	case AuthPassword, AuthPrivateKey:
		if !IsValidCredentialRef(e.CredentialRef) {
			return ErrInvalidCredentialRef
		}
	case AuthSystemKeys:
		if e.CredentialRef != "" && !IsValidCredentialRef(e.CredentialRef) {
			return ErrInvalidCredentialRef
		}
	default:
		return fmt.Errorf("%w: unsupported auth_method %q", ErrInvalidServer, e.AuthMethod)
	}
	if e.DefaultAgent != "" && strings.ContainsAny(e.DefaultAgent, " \t\r\n") {
		return fmt.Errorf("%w: invalid default_agent %q", ErrInvalidServer, e.DefaultAgent)
	}
	return nil
}

// IsValidCredentialRef checks that ref matches the opaque vault reference format aish:cred:<uuidv4>.
func IsValidCredentialRef(ref string) bool {
	return credentialRefRegex.MatchString(ref)
}

func normalizeServerEntry(e ServerEntry) ServerEntry {
	e.ID = strings.ToLower(strings.TrimSpace(e.ID))
	e.Name = strings.TrimSpace(e.Name)
	e.Host = strings.TrimSpace(e.Host)
	e.Username = strings.TrimSpace(e.Username)
	e.CredentialRef = strings.TrimSpace(e.CredentialRef)
	e.DefaultAgent = strings.TrimSpace(e.DefaultAgent)
	e.KeyPath = strings.TrimSpace(e.KeyPath)
	if strings.TrimSpace(e.Color) == "" {
		e.Color = DefaultServerColor
	} else {
		e.Color = strings.ToUpper(strings.TrimSpace(e.Color))
	}
	if e.Port == 0 {
		e.Port = DefaultSSHPort
	}
	return e
}

func (s *CatalogStore) saveLocked() error {
	if s.payload.Version == 0 {
		s.payload.Version = catalogFormatVersion
	}
	data, err := json.MarshalIndent(s.payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal catalog payload: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(s.path, data, 0o600)
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuidv4: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	var dst [36]byte
	hex.Encode(dst[0:8], b[0:4])
	dst[8] = '-'
	hex.Encode(dst[9:13], b[4:6])
	dst[13] = '-'
	hex.Encode(dst[14:18], b[6:8])
	dst[18] = '-'
	hex.Encode(dst[19:23], b[8:10])
	dst[23] = '-'
	hex.Encode(dst[24:36], b[10:16])
	return string(dst[:]), nil
}
