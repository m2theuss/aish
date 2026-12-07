package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const agySessionServerName = "aish_session"

var agyMCPConfigMu sync.Mutex

// DefaultAgyMCPConfigPath returns ~/.gemini/config/mcp_config.json for Antigravity CLI (agy).
func DefaultAgyMCPConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir for agy mcp_config.json: %w", err)
	}
	return filepath.Join(home, ".gemini", "config", "mcp_config.json"), nil
}

// RegisterAgyMCPSession atomically upserts only the "aish_session" entry inside mcp_config.json,
// preserving all other user-configured MCP servers and top-level fields.
func RegisterAgyMCPSession(configPath, serverURL, bearerToken string) error {
	if configPath == "" {
		var err error
		configPath, err = DefaultAgyMCPConfigPath()
		if err != nil {
			return err
		}
	}

	agyMCPConfigMu.Lock()
	defer agyMCPConfigMu.Unlock()

	root, err := readJSONObject(configPath)
	if err != nil {
		return err
	}

	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		servers = make(map[string]any)
	}
	servers[agySessionServerName] = map[string]any{
		"serverUrl": serverURL,
		"headers": map[string]string{
			"Authorization": "Bearer " + bearerToken,
		},
	}
	root["mcpServers"] = servers

	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal agy mcp_config.json: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(configPath, data, 0o600)
}

// UnregisterAgyMCPSession atomically removes only "aish_session" from mcp_config.json,
// leaving all other user MCP entries intact.
func UnregisterAgyMCPSession(configPath string) error {
	if configPath == "" {
		var err error
		configPath, err = DefaultAgyMCPConfigPath()
		if err != nil {
			return err
		}
	}

	agyMCPConfigMu.Lock()
	defer agyMCPConfigMu.Unlock()

	if _, err := os.Stat(configPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	root, err := readJSONObject(configPath)
	if err != nil {
		return err
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok {
		return nil
	}
	if _, exists := servers[agySessionServerName]; !exists {
		return nil
	}
	delete(servers, agySessionServerName)
	root["mcpServers"] = servers

	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal agy mcp_config.json on cleanup: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(configPath, data, 0o600)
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
