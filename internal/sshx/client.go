package sshx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/matheusmota/aish/internal/vault"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const (
	defaultConnectTimeout   = 15 * time.Second
	defaultKeepaliveEvery   = 20 * time.Second
	defaultKeepaliveMaxMiss = 3
)

var (
	ErrClientClosed = errors.New("ssh client is closed")
	ErrAuthFailed   = errors.New("ssh authentication failed")
)

// ConnectConfig specifies target endpoint, credentials, TOFU handler, and keepalive settings.
type ConnectConfig struct {
	Host           string
	Port           int
	Username       string
	Secret         vault.Secret
	KnownHostsPath string
	// UseSystemKeys enables ssh-agent and ~/.ssh default keys; implied when Secret.Kind is empty.
	UseSystemKeys bool
	// KeyPath is an optional extra private key file for the system keys method.
	KeyPath           string
	HomeDir           string // Optional override of the home directory (tests).
	HostKeyConfirm    HostKeyConfirmFunc
	HostKeyCallback   ssh.HostKeyCallback // Optional override primarily for tests.
	ConnectTimeout    time.Duration
	KeepaliveInterval time.Duration
	KeepaliveMaxMiss  int
	OnDisconnect      func(error)
}

// Client manages a single multiplexed SSH connection supporting PTY shell, persistent SFTP, and exec channels.
type Client struct {
	mu           sync.Mutex
	raw          *ssh.Client
	sftp         *sftp.Client
	closed       bool
	stopKeep     chan struct{}
	closeOnce    sync.Once
	onDisconnect func(error)
	host         string
	port         int
	user         string
}

// Connect establishes an authenticated SSH connection with TOFU host-key verification and starts keepalive probes.
func Connect(ctx context.Context, cfg ConnectConfig) (*Client, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, fmt.Errorf("ssh host cannot be empty")
	}
	if cfg.Port <= 0 {
		cfg.Port = 22
	}
	if strings.TrimSpace(cfg.Username) == "" {
		return nil, fmt.Errorf("ssh username cannot be empty")
	}
	var (
		authMethods []ssh.AuthMethod
		sysSrc      SystemKeySource
		useSystem   = cfg.UseSystemKeys || cfg.Secret.Kind == ""
	)
	if cfg.Secret.Kind != "" {
		if err := cfg.Secret.Validate(); err != nil {
			return nil, fmt.Errorf("validate ssh secret: %w", err)
		}
		m, err := buildAuthMethods(cfg.Secret)
		if err != nil {
			return nil, err
		}
		authMethods = m
	}
	if useSystem {
		sysSrc = BuildSystemAuth(cfg.HomeDir, cfg.KeyPath)
		authMethods = append(authMethods, sysSrc.Methods...)
	}
	if len(authMethods) == 0 {
		return nil, &AuthError{Skipped: sysSrc.Skipped}
	}

	hostKeyCB := cfg.HostKeyCallback
	if hostKeyCB == nil {
		if strings.TrimSpace(cfg.KnownHostsPath) == "" {
			return nil, fmt.Errorf("known_hosts path is required when HostKeyCallback is not provided")
		}
		hostKeyCB = NewKnownHostsStore(cfg.KnownHostsPath).HostKeyCallback(cfg.HostKeyConfirm)
	}

	timeout := cfg.ConnectTimeout
	if timeout <= 0 {
		timeout = defaultConnectTimeout
	}

	sshCfg := &ssh.ClientConfig{
		User:            cfg.Username,
		Auth:            authMethods,
		HostKeyCallback: hostKeyCB,
		Timeout:         timeout,
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial ssh %s: %w", addr, err)
	}

	sshConn, chans, reqs, err := ssh.NewClientConn(conn, addr, sshCfg)
	if err != nil {
		_ = conn.Close()
		if errors.Is(err, ErrHostKeyMismatch) || errors.Is(err, ErrHostKeyUnknown) {
			return nil, err
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			tried := append([]string{}, sysSrc.Tried...)
			if cfg.Secret.Kind != "" {
				tried = append([]string{string(cfg.Secret.Kind)}, tried...)
			}
			return nil, &AuthError{Tried: tried, Skipped: sysSrc.Skipped, Cause: err}
		}
		return nil, fmt.Errorf("ssh handshake %s: %w", addr, err)
	}

	rawClient := ssh.NewClient(sshConn, chans, reqs)
	c := &Client{
		raw:          rawClient,
		stopKeep:     make(chan struct{}),
		onDisconnect: cfg.OnDisconnect,
		host:         cfg.Host,
		port:         cfg.Port,
		user:         cfg.Username,
	}

	interval := cfg.KeepaliveInterval
	if interval <= 0 {
		interval = defaultKeepaliveEvery
	}
	maxMiss := cfg.KeepaliveMaxMiss
	if maxMiss <= 0 {
		maxMiss = defaultKeepaliveMaxMiss
	}
	go c.runKeepalive(interval, maxMiss)

	return c, nil
}

// Target returns the connected user@host:port description.
func (c *Client) Target() string {
	return fmt.Sprintf("%s@%s:%d", c.user, c.host, c.port)
}

// IsClosed reports whether the underlying SSH connection has been closed.
func (c *Client) IsClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// Close shuts down the keepalive loop, persistent SFTP channel, and underlying SSH connection.
func (c *Client) Close() error {
	var closeErr error
	c.closeOnce.Do(func() {
		close(c.stopKeep)
		c.mu.Lock()
		c.closed = true
		sftpClient := c.sftp
		c.sftp = nil
		raw := c.raw
		c.mu.Unlock()

		if sftpClient != nil {
			_ = sftpClient.Close()
		}
		if raw != nil {
			closeErr = raw.Close()
		}
	})
	return closeErr
}

func (c *Client) getRaw() (*ssh.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.raw == nil {
		return nil, ErrClientClosed
	}
	return c.raw, nil
}

func (c *Client) runKeepalive(interval time.Duration, maxMiss int) {
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- c.raw.Wait()
	}()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	missed := 0
	for {
		select {
		case <-c.stopKeep:
			return
		case waitErr := <-waitDone:
			c.handleDisconnect(waitErr)
			return
		case <-ticker.C:
			raw, err := c.getRaw()
			if err != nil {
				return
			}
			_, _, reqErr := raw.SendRequest("keepalive@openssh.com", true, nil)
			if reqErr != nil {
				missed++
				if missed >= maxMiss {
					_ = raw.Close()
					c.handleDisconnect(fmt.Errorf("ssh keepalive failed %d times: %w", missed, reqErr))
					return
				}
			} else {
				missed = 0
			}
		}
	}
}

func (c *Client) handleDisconnect(err error) {
	c.mu.Lock()
	alreadyClosed := c.closed
	cb := c.onDisconnect
	c.mu.Unlock()

	_ = c.Close()
	if !alreadyClosed && cb != nil {
		cb(err)
	}
}

func buildAuthMethods(secret vault.Secret) ([]ssh.AuthMethod, error) {
	switch secret.Kind {
	case vault.KindPassword:
		pw := secret.Password
		return []ssh.AuthMethod{
			ssh.Password(pw),
			ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					answers[i] = pw
				}
				return answers, nil
			}),
		}, nil
	case vault.KindPrivateKey:
		var (
			signer ssh.Signer
			err    error
		)
		keyBytes := []byte(secret.PrivateKey)
		defer clear(keyBytes)

		if secret.Passphrase != "" {
			passBytes := []byte(secret.Passphrase)
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyBytes, passBytes)
			clear(passBytes)
		} else {
			signer, err = ssh.ParsePrivateKey(keyBytes)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: parse private key: %v", ErrAuthFailed, err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	default:
		return nil, fmt.Errorf("%w: unsupported credential kind %q", ErrAuthFailed, secret.Kind)
	}
}
