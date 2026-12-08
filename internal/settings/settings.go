// Package settings reads and writes the user preferences file (settings.json in the aish config directory). The
// file holds only preferences such as language and zoom, never secrets. Writers change one key and keep every
// other key, so independent preferences never erase each other.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

// FileName is the preferences file inside the config directory.
const FileName = "settings.json"

var mu sync.Mutex

func read(dir string) map[string]json.RawMessage {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	return m
}

// Get returns the raw JSON of key, or false when the file or the key is missing or the file is not valid JSON.
func Get(dir, key string) (json.RawMessage, bool) {
	mu.Lock()
	defer mu.Unlock()
	v, ok := read(dir)[key]
	return v, ok
}

// GetInt returns key as an integer. It is false for a missing key, a string, a decimal or any other non integer.
func GetInt(dir, key string) (int, bool) {
	raw, ok := Get(dir, key)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(string(raw))
	if err != nil {
		return 0, false
	}
	return n, true
}

// GetString returns key as a JSON string, or false when missing or not a string.
func GetString(dir, key string) (string, bool) {
	raw, ok := Get(dir, key)
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

// Set stores value under key, keeping the other keys. The file is replaced atomically with owner only
// permissions. A file that is not valid JSON is replaced by one that holds only this key.
func Set(dir, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	if dir == "" {
		return errors.New("settings directory is empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	m := read(dir)
	if m == nil {
		m = map[string]json.RawMessage{}
	}
	m[key] = raw
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, FileName+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() { _ = os.Remove(name) }
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(name, filepath.Join(dir, FileName)); err != nil {
		cleanup()
		return err
	}
	return nil
}
