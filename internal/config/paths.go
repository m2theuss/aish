package config

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	appDirName      = "aish"
	catalogFileName = "servers.json"
	profilesFile    = "agents.json"
	knownHostsFile  = "known_hosts"
)

// AppPaths resolves all persistent configuration file paths for an aish instance.
type AppPaths struct {
	Dir string
}

// DefaultPaths returns the platform-standard user configuration directory for aish.
func DefaultPaths() (AppPaths, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return AppPaths{}, fmt.Errorf("resolve user config dir: %w", err)
	}
	return NewAppPaths(filepath.Join(base, appDirName)), nil
}

// NewAppPaths constructs an AppPaths rooted at dir.
func NewAppPaths(dir string) AppPaths {
	return AppPaths{Dir: filepath.Clean(dir)}
}

// EnsureDir creates the configuration directory with owner-only permissions if needed.
func (p AppPaths) EnsureDir() error {
	if p.Dir == "" {
		return fmt.Errorf("config directory path is empty")
	}
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return fmt.Errorf("create config directory %q: %w", p.Dir, err)
	}
	return nil
}

// CatalogPath returns the local server metadata catalog file path (servers.json).
func (p AppPaths) CatalogPath() string {
	return filepath.Join(p.Dir, catalogFileName)
}

// ProfilesPath returns the declarative AI CLI profiles configuration path (profiles.json).
func (p AppPaths) ProfilesPath() string {
	return filepath.Join(p.Dir, profilesFile)
}

// KnownHostsPath returns the OpenSSH-compatible TOFU known_hosts file path.
func (p AppPaths) KnownHostsPath() string {
	return filepath.Join(p.Dir, knownHostsFile)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("ensure parent dir %q: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".aish-tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file in %q: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("atomic rename to %q: %w", path, err)
	}
	cleanup = false
	return nil
}
