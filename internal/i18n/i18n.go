// Package i18n provides the en / pt-BR UI text catalogs with English fallback.
package i18n

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// Lang identifies a supported UI language.
type Lang string

const (
	EN   Lang = "en"
	PTBR Lang = "pt-BR"
)

// Languages lists the supported languages in selector order.
var Languages = []Lang{EN, PTBR}

var current atomic.Value // Lang

func init() { current.Store(EN) }

// Set switches the active language; unsupported values are ignored.
func Set(l Lang) {
	if _, ok := catalogs[l]; ok {
		current.Store(l)
	}
}

// Current returns the active language.
func Current() Lang { return current.Load().(Lang) }

// Label returns the human-readable name of a language.
func (l Lang) Label() string {
	if l == PTBR {
		return "Português (BR)"
	}
	return "English"
}

// T returns the translation of key in the active language, falling back to English, then the key.
func T(key string, args ...any) string {
	s, ok := catalogs[Current()][key]
	if !ok {
		s, ok = catalogs[EN][key]
		if !ok {
			s = key
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// Keys returns all keys of a language catalog (used by tests).
func Keys(l Lang) []string {
	out := make([]string, 0, len(catalogs[l]))
	for k := range catalogs[l] {
		out = append(out, k)
	}
	return out
}

// Detect maps a locale string such as "pt_BR.UTF-8" to a supported language (English default).
func Detect(locale string) Lang {
	l := strings.ToLower(strings.TrimSpace(locale))
	if strings.HasPrefix(l, "pt") {
		return PTBR
	}
	return EN
}

// DetectFromEnv inspects LC_ALL, LC_MESSAGES and LANG.
func DetectFromEnv() Lang {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if v := os.Getenv(k); v != "" {
			return Detect(v)
		}
	}
	return EN
}

type settings struct {
	Language Lang `json:"language"`
}

// LoadPreference returns the saved language from dir/settings.json, or the detected one.
func LoadPreference(dir string) Lang {
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		var s settings
		if json.Unmarshal(data, &s) == nil {
			if _, ok := catalogs[s.Language]; ok {
				return s.Language
			}
		}
	}
	return DetectFromEnv()
}

// SavePreference persists the language to dir/settings.json.
func SavePreference(dir string, l Lang) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, _ := json.Marshal(settings{Language: l})
	return os.WriteFile(filepath.Join(dir, "settings.json"), data, 0o600)
}
