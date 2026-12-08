package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const agySessionServerName = "aish_session"

var (
	agyMCPConfigMu      sync.Mutex
	externalMCPFileRefs = make(map[string]map[string]struct{})
)

// DefaultAgyMCPConfigPath returns ~/.gemini/config/mcp_config.json for Antigravity CLI (agy).
func DefaultAgyMCPConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir for external mcp_config.json: %w", err)
	}
	return filepath.Join(home, ".gemini", "config", "mcp_config.json"), nil
}

func resolveExternalMCPPath(configPath string) (string, error) {
	p := configPath
	if p == "" {
		return DefaultAgyMCPConfigPath()
	}
	if p == "~" || len(p) >= 2 && (p[:2] == "~/" || p[:2] == `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir for %q: %w", configPath, err)
		}
		if p == "~" {
			return home, nil
		}
		return filepath.Join(home, filepath.FromSlash(p[2:])), nil
	}
	return filepath.Clean(filepath.FromSlash(p)), nil
}

func newExternalSessionID() (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate external mcp session id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// RegisterExternalMCPSession allocates a unique per-session server key (<baseKey>_<sessionID>)
// inside configPath's mcpServers object, preserving all other user-configured MCP servers and
// active sibling tab sessions, and returns the registered effective key.
func RegisterExternalMCPSession(configPath, baseKey, serverURL, bearerToken string) (string, error) {
	resolvedPath, err := resolveExternalMCPPath(configPath)
	if err != nil {
		return "", err
	}
	baseKey = strings.TrimSpace(baseKey)
	if baseKey == "" {
		baseKey = agySessionServerName
	}

	agyMCPConfigMu.Lock()
	defer agyMCPConfigMu.Unlock()

	root, err := readJSONObject(resolvedPath)
	if err != nil {
		return "", err
	}

	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		servers = make(map[string]any)
	}

	var effectiveKey string
	for {
		sid, idErr := newExternalSessionID()
		if idErr != nil {
			return "", idErr
		}
		cand := baseKey + "_" + sid
		if _, exists := servers[cand]; !exists {
			effectiveKey = cand
			break
		}
	}

	// Clean up any stale un-suffixed legacy "aish_session" entry if no active session owns it.
	active := externalMCPFileRefs[resolvedPath]
	if _, activeLegacy := active[agySessionServerName]; !activeLegacy {
		delete(servers, agySessionServerName)
	}

	servers[effectiveKey] = map[string]any{
		"serverUrl": serverURL,
		"headers": map[string]string{
			"Authorization": "Bearer " + bearerToken,
		},
	}
	root["mcpServers"] = servers

	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal external mcp_config.json: %w", err)
	}
	data = append(data, '\n')
	if err := writeFileAtomic(resolvedPath, data, 0o600); err != nil {
		return "", err
	}
	if externalMCPFileRefs[resolvedPath] == nil {
		externalMCPFileRefs[resolvedPath] = make(map[string]struct{})
	}
	externalMCPFileRefs[resolvedPath][effectiveKey] = struct{}{}
	return effectiveKey, nil
}

// RegisterOrUpdateExternalMCPSession updates sessionKey in-place when sessionKey is already an active
// per-tab key, or allocates a fresh <baseKey>_<sessionID> key on first registration for the tab.
// Any legacy unsuffixed "aish_session" entry is removed safely.
func RegisterOrUpdateExternalMCPSession(configPath, baseKey, existingSessionKey, serverURL, bearerToken string) (string, error) {
	if strings.TrimSpace(existingSessionKey) == "" {
		return RegisterExternalMCPSession(configPath, baseKey, serverURL, bearerToken)
	}
	resolvedPath, err := resolveExternalMCPPath(configPath)
	if err != nil {
		return "", err
	}

	agyMCPConfigMu.Lock()
	defer agyMCPConfigMu.Unlock()

	root, err := readJSONObject(resolvedPath)
	if err != nil {
		return "", err
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		servers = make(map[string]any)
	}

	active := externalMCPFileRefs[resolvedPath]
	if _, activeLegacy := active[agySessionServerName]; !activeLegacy {
		delete(servers, agySessionServerName)
	}

	effectiveKey := strings.TrimSpace(existingSessionKey)
	servers[effectiveKey] = map[string]any{
		"serverUrl": serverURL,
		"headers": map[string]string{
			"Authorization": "Bearer " + bearerToken,
		},
	}
	root["mcpServers"] = servers

	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal external mcp_config.json: %w", err)
	}
	data = append(data, '\n')
	if err := writeFileAtomic(resolvedPath, data, 0o600); err != nil {
		return "", err
	}
	if externalMCPFileRefs[resolvedPath] == nil {
		externalMCPFileRefs[resolvedPath] = make(map[string]struct{})
	}
	externalMCPFileRefs[resolvedPath][effectiveKey] = struct{}{}
	return effectiveKey, nil
}

// UnregisterExternalMCPSession atomically removes only sessionKey (and any leftover legacy "aish_session"
// entry) from configPath's mcpServers object, preserving all other user servers and active sibling sessions.
func UnregisterExternalMCPSession(configPath, sessionKey string) error {
	resolvedPath, err := resolveExternalMCPPath(configPath)
	if err != nil {
		return err
	}
	sessionKey = strings.TrimSpace(sessionKey)
	if sessionKey == "" {
		return nil
	}

	agyMCPConfigMu.Lock()
	defer agyMCPConfigMu.Unlock()

	if active := externalMCPFileRefs[resolvedPath]; active != nil {
		delete(active, sessionKey)
		if len(active) == 0 {
			delete(externalMCPFileRefs, resolvedPath)
		}
	}

	if _, err := os.Stat(resolvedPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	root, err := readJSONObject(resolvedPath)
	if err != nil {
		return err
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok {
		return nil
	}

	changed := false
	if _, exists := servers[sessionKey]; exists {
		delete(servers, sessionKey)
		changed = true
	}
	// Remove legacy unsuffixed "aish_session" on cleanup as well.
	if _, hasLegacy := servers[agySessionServerName]; hasLegacy {
		if active := externalMCPFileRefs[resolvedPath]; active == nil {
			delete(servers, agySessionServerName)
			changed = true
		} else if _, legacyActive := active[agySessionServerName]; !legacyActive {
			delete(servers, agySessionServerName)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	root["mcpServers"] = servers

	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal external mcp_config.json on cleanup: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(resolvedPath, data, 0o600)
}

// RegisterAgyMCPSession allocates a unique per-session entry based on "aish_session" inside mcp_config.json,
// preserving all other user-configured MCP servers and top-level fields.
func RegisterAgyMCPSession(configPath, serverURL, bearerToken string) (string, error) {
	return RegisterExternalMCPSession(configPath, agySessionServerName, serverURL, bearerToken)
}

// UnregisterAgyMCPSession atomically removes sessionKey from mcp_config.json,
// leaving all other user MCP entries and sibling sessions intact.
func UnregisterAgyMCPSession(configPath, sessionKey string) error {
	return UnregisterExternalMCPSession(configPath, sessionKey)
}

func readJSONObject(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return make(map[string]any), nil
		}
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	if len(raw) == 0 {
		return make(map[string]any), nil
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("parse %q: %w", path, err)
	}
	if root == nil {
		root = make(map[string]any)
	}
	return root, nil
}
