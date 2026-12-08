package sshx

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// DefaultKeyNames are the default private keys tried, in order, under ~/.ssh.
var DefaultKeyNames = []string{"id_ed25519", "id_ecdsa", "id_rsa"}

// AuthError reports that no authentication method worked, listing what was tried.
type AuthError struct {
	// Tried lists sources attempted or skipped (e.g. "ssh-agent", "id_rsa (requires passphrase)").
	Tried   []string
	Skipped []string // found but unusable, e.g. "id_rsa (requires passphrase)"
	Cause   error
}

func (e *AuthError) Error() string {
	all := append(append([]string{}, e.Tried...), e.Skipped...)
	if len(all) == 0 {
		return "ssh authentication failed: no authentication method available"
	}
	return "ssh authentication failed; tried: " + strings.Join(all, ", ")
}

func (e *AuthError) Unwrap() []error { return []error{ErrAuthFailed, e.Cause} }

// SystemKeySource describes the signers found for the system-keys method.
type SystemKeySource struct {
	Methods []ssh.AuthMethod
	Tried   []string // sources that produced signers
	Skipped []string // sources found but unusable (e.g. encrypted)
}

// BuildSystemAuth collects the ssh-agent and default key signers. home may be empty to use $HOME.
// extraKeys are additional private key files (a leading ~ is expanded) tried before the defaults.
func BuildSystemAuth(home string, extraKeys ...string) SystemKeySource {
	var src SystemKeySource
	var getters []func() ([]ssh.Signer, error)

	if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" {
		if conn, err := net.Dial("unix", sock); err == nil {
			ag := agent.NewClient(conn)
			getters = append(getters, ag.Signers)
			src.Tried = append(src.Tried, "ssh-agent")
		}
	}

	if home == "" {
		home, _ = os.UserHomeDir()
	}
	var fileSigners []ssh.Signer
	type keyFile struct{ label, path string }
	var files []keyFile
	for _, k := range extraKeys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if k == "~" || strings.HasPrefix(k, "~/") || strings.HasPrefix(k, `~\`) {
			k = filepath.Join(home, k[1:])
		}
		files = append(files, keyFile{filepath.Base(k), k})
	}
	for _, name := range DefaultKeyNames {
		files = append(files, keyFile{name, filepath.Join(home, ".ssh", name)})
	}
	for _, kf := range files {
		name := kf.label
		data, err := os.ReadFile(kf.path)
		if err != nil {
			continue
		}
		signer, err := ssh.ParsePrivateKey(data)
		clear(data)
		if err != nil {
			var pm *ssh.PassphraseMissingError
			if errors.As(err, &pm) {
				src.Skipped = append(src.Skipped, name+" (requires passphrase)")
			} else {
				src.Skipped = append(src.Skipped, name+" (unreadable)")
			}
			continue
		}
		fileSigners = append(fileSigners, signer)
		src.Tried = append(src.Tried, name)
	}
	if len(fileSigners) > 0 {
		getters = append(getters, func() ([]ssh.Signer, error) { return fileSigners, nil })
	}
	if len(getters) > 0 {
		src.Methods = append(src.Methods, ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
			var all []ssh.Signer
			for _, g := range getters {
				if s, err := g(); err == nil {
					all = append(all, s...)
				}
			}
			return all, nil
		}))
	}
	return src
}
