package sshx

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

var (
	ErrHostKeyUnknown  = errors.New("ssh host key is unknown and was not approved")
	ErrHostKeyMismatch = errors.New("ssh host key mismatch: remote key does not match known_hosts")
)

// HostKeyPrompt describes an unknown or changed SSH host key requiring user verification.
type HostKeyPrompt struct {
	Hostname          string
	RemoteAddr        string
	KeyType           string
	FingerprintSHA256 string
	IsMismatch        bool
}

// HostKeyConfirmFunc asks the caller/UI whether to trust an unknown (or changed) host key.
type HostKeyConfirmFunc func(prompt HostKeyPrompt) (accept bool, err error)

// KnownHostsStore verifies SSH host keys against an OpenSSH known_hosts file using TOFU.
type KnownHostsStore struct {
	mu   sync.Mutex
	path string
}

// NewKnownHostsStore creates a KnownHostsStore backed by path.
func NewKnownHostsStore(path string) *KnownHostsStore {
	return &KnownHostsStore{path: path}
}

// HostKeyCallback returns an ssh.HostKeyCallback enforcing TOFU verification against known_hosts.
func (k *KnownHostsStore) HostKeyCallback(confirm HostKeyConfirmFunc) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		k.mu.Lock()
		defer k.mu.Unlock()

		checker, err := k.loadCheckerLocked()
		if err != nil {
			return err
		}

		err = checker(hostname, remote, key)
		if err == nil {
			return nil
		}

		var keyErr *knownhosts.KeyError
		if !errors.As(err, &keyErr) {
			return fmt.Errorf("verify known_hosts: %w", err)
		}

		isMismatch := len(keyErr.Want) > 0
		if confirm == nil {
			if isMismatch {
				return fmt.Errorf("%w for %s (%s)", ErrHostKeyMismatch, hostname, ssh.FingerprintSHA256(key))
			}
			return fmt.Errorf("%w for %s (%s)", ErrHostKeyUnknown, hostname, ssh.FingerprintSHA256(key))
		}

		remoteStr := ""
		if remote != nil {
			remoteStr = remote.String()
		}
		accepted, cbErr := confirm(HostKeyPrompt{
			Hostname:          hostname,
			RemoteAddr:        remoteStr,
			KeyType:           key.Type(),
			FingerprintSHA256: ssh.FingerprintSHA256(key),
			IsMismatch:        isMismatch,
		})
		if cbErr != nil {
			return cbErr
		}
		if !accepted {
			if isMismatch {
				return fmt.Errorf("%w for %s (%s)", ErrHostKeyMismatch, hostname, ssh.FingerprintSHA256(key))
			}
			return fmt.Errorf("%w for %s (%s)", ErrHostKeyUnknown, hostname, ssh.FingerprintSHA256(key))
		}

		if isMismatch {
			if err := k.replaceHostEntriesLocked(hostname, key); err != nil {
				return err
			}
			return nil
		}
		return k.appendHostEntryLocked(hostname, key)
	}
}

func (k *KnownHostsStore) loadCheckerLocked() (ssh.HostKeyCallback, error) {
	if _, err := os.Stat(k.path); errors.Is(err, os.ErrNotExist) {
		// No known_hosts file yet: treat all hosts as unknown so TOFU prompt triggers.
		return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			return &knownhosts.KeyError{}
		}, nil
	} else if err != nil {
		return nil, fmt.Errorf("stat known_hosts %q: %w", k.path, err)
	}
	cb, err := knownhosts.New(k.path)
	if err != nil {
		return nil, fmt.Errorf("parse known_hosts %q: %w", k.path, err)
	}
	return cb, nil
}

func (k *KnownHostsStore) appendHostEntryLocked(hostname string, key ssh.PublicKey) error {
	if err := os.MkdirAll(filepath.Dir(k.path), 0o700); err != nil {
		return fmt.Errorf("ensure known_hosts dir: %w", err)
	}
	line := knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key)
	f, err := os.OpenFile(k.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open known_hosts for append: %w", err)
	}
	defer f.Close()
	if _, err := fmt.Fprintln(f, line); err != nil {
		return fmt.Errorf("write known_hosts entry: %w", err)
	}
	return nil
}

func (k *KnownHostsStore) replaceHostEntriesLocked(hostname string, key ssh.PublicKey) error {
	norm := knownhosts.Normalize(hostname)
	existing, err := os.ReadFile(k.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read known_hosts for replacement: %w", err)
	}

	var kept []string
	scanner := bufio.NewScanner(bytes.NewReader(existing))
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			kept = append(kept, line)
			continue
		}
		_, hosts, _, _, _, parseErr := ssh.ParseKnownHosts([]byte(line))
		if parseErr != nil {
			kept = append(kept, line)
			continue
		}
		if containsNormalizedHost(hosts, norm) {
			continue
		}
		kept = append(kept, line)
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan known_hosts: %w", err)
	}

	kept = append(kept, knownhosts.Line([]string{norm}, key))
	content := strings.Join(kept, "\n") + "\n"
	if err := os.MkdirAll(filepath.Dir(k.path), 0o700); err != nil {
		return fmt.Errorf("ensure known_hosts dir: %w", err)
	}
	return os.WriteFile(k.path, []byte(content), 0o600)
}

func containsNormalizedHost(hosts []string, target string) bool {
	for _, h := range hosts {
		if knownhosts.Normalize(h) == target {
			return true
		}
	}
	return false
}
