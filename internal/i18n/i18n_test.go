package i18n

import (
	"strings"
	"testing"

	"github.com/matheusmota/aish/internal/settings"
)

func TestKeyParity(t *testing.T) {
	for k := range catEN {
		if _, ok := catPT[k]; !ok {
			t.Errorf("pt-BR missing %q", k)
		}
	}
	for k := range catPT {
		if _, ok := catEN[k]; !ok {
			t.Errorf("en missing %q", k)
		}
	}
}

func TestFallbackAndSwitch(t *testing.T) {
	defer Set(EN)
	catPT["tmp.only.en"] = ""
	delete(catPT, "tmp.only.en")
	catEN["tmp.only.en"] = "english"
	defer delete(catEN, "tmp.only.en")
	Set(PTBR)
	if got := T("tmp.only.en"); got != "english" {
		t.Fatalf("fallback = %q", got)
	}
	if T("mode.read") != "Modo leitura" {
		t.Fatal("pt-BR not active")
	}
	Set(EN)
	if T("mode.edit") != "Edit mode" {
		t.Fatal("en not active")
	}
	if T("missing.key") != "missing.key" {
		t.Fatal("unknown key should echo key")
	}
}

func TestDetect(t *testing.T) {
	if Detect("pt_BR.UTF-8") != PTBR || Detect("fr_FR") != EN || Detect("") != EN {
		t.Fatal("detect mismatch")
	}
}

func TestPreferenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := SavePreference(dir, PTBR); err != nil {
		t.Fatal(err)
	}
	if LoadPreference(dir) != PTBR {
		t.Fatal("not restored")
	}
}

func TestNoDegreeSymbol(t *testing.T) {
	for _, l := range Languages {
		for _, k := range []string{"mode.read", "mode.edit"} {
			for _, r := range catalogs[l][k] {
				if r == '°' || r == '●' {
					t.Errorf("%s/%s has marker", l, k)
				}
			}
		}
	}
}

func TestNoDashesInFixedText(t *testing.T) {
	for _, l := range Languages {
		for k, v := range catalogs[l] {
			for _, r := range v {
				switch r {
				case '-', '‐', '‑', '‒', '–', '—', '―', '−':
					t.Errorf("%s %s contains a dash: %q", l, k, v)
				}
			}
		}
	}
}

func TestComposeHintsTranslatedAndToolNeutral(t *testing.T) {
	defer Set(EN)
	banned := []string{"agy", "claude", "gemini", "codex", "opencode", "nginx", "openai", "anthropic", "google"}
	for _, l := range Languages {
		Set(l)
		for _, k := range []string{"compose.hint.run", "compose.hint.example", "compose.validation", "compose.agents", "server.agent.ph", "server.name.ph"} {
			v := strings.ToLower(T(k, "x"))
			for _, b := range banned {
				if strings.Contains(v, b) {
					t.Errorf("%s %s mentions %q: %q", l, k, b, v)
				}
			}
		}
	}
	Set(EN)
	if got := T("compose.hint.example"); !strings.Contains(got, "@<agent> <what you want to do>") || strings.Contains(got, "Exemplo") {
		t.Errorf("english hint: %q", got)
	}
	Set(PTBR)
	if got := T("compose.hint.example"); !strings.Contains(got, "@<agente> <o que você quer fazer>") || strings.Contains(got, "Example") {
		t.Errorf("portuguese hint: %q", got)
	}
	Set(EN)
	if T("compose.hint.run") == catPT["compose.hint.run"] {
		t.Error("english run hint must differ from portuguese")
	}
}

func TestLanguageAndOtherPreferencesDoNotEraseEachOther(t *testing.T) {
	dir := t.TempDir()
	if err := settings.Set(dir, "zoom", 160); err != nil {
		t.Fatal(err)
	}
	if err := SavePreference(dir, PTBR); err != nil {
		t.Fatal(err)
	}
	if n, ok := settings.GetInt(dir, "zoom"); !ok || n != 160 {
		t.Fatalf("saving the language erased the zoom: %d %v", n, ok)
	}
	if LoadPreference(dir) != PTBR {
		t.Fatal("language not restored")
	}
	if err := settings.Set(dir, "zoom", 90); err != nil {
		t.Fatal(err)
	}
	if LoadPreference(dir) != PTBR {
		t.Fatal("saving the zoom erased the language")
	}
}
