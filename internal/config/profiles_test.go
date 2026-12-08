package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDefaultProfileRegistryCoversBuiltInAgents(t *testing.T) {
	reg := DefaultProfileRegistry()
	if err := reg.Validate(); err != nil {
		t.Fatalf("DefaultProfileRegistry().Validate() unexpected error: %v", err)
	}
	if reg.DefaultAgent != "claude" {
		t.Fatalf("expected default agent claude, got %q", reg.DefaultAgent)
	}

	for _, expected := range []string{"agy", "claude", "gemini", "codex", "opencode"} {
		p, ok := reg.Get(expected)
		if !ok {
			t.Fatalf("missing built-in profile %q", expected)
		}
		if p.Command != expected {
			t.Fatalf("profile %q command = %q, want %q", expected, p.Command, expected)
		}
	}

	agy, _ := reg.Get("agy")
	if agy.ConfigFormat != MCPConfigFormatAgyGlobal {
		t.Fatalf("agy ConfigFormat = %q, want %q", agy.ConfigFormat, MCPConfigFormatAgyGlobal)
	}
	if !slices.Equal(agy.Args, []string{"-i", "{{prompt}}"}) {
		t.Fatalf("unexpected agy Args: %#v", agy.Args)
	}
	if !slices.Equal(agy.ContinueArgs, []string{"-c", "-i", "{{prompt}}"}) {
		t.Fatalf("unexpected agy ContinueArgs: %#v", agy.ContinueArgs)
	}

	claude, _ := reg.Get("claude")
	if !slices.Contains(claude.Args, "--strict-mcp-config") || !slices.Contains(claude.Args, "--disallowedTools") {
		t.Fatalf("claude Args missing strict local restrictions: %#v", claude.Args)
	}
	if !slices.Contains(claude.ContinueArgs, "-c") {
		t.Fatalf("claude ContinueArgs missing -c: %#v", claude.ContinueArgs)
	}

	gemini, _ := reg.Get("gemini")
	if gemini.ConfigFormat != MCPConfigFormatGeminiHTTP {
		t.Fatalf("gemini ConfigFormat = %q, want %q", gemini.ConfigFormat, MCPConfigFormatGeminiHTTP)
	}
	if !slices.Equal(gemini.Args, []string{"--skip-trust", "-i", "{{prompt}}"}) {
		t.Fatalf("unexpected gemini Args: %#v", gemini.Args)
	}
	if !slices.Equal(gemini.ContinueArgs, []string{"-r", "latest", "--skip-trust", "-i", "{{prompt}}"}) {
		t.Fatalf("unexpected gemini ContinueArgs: %#v", gemini.ContinueArgs)
	}
}

func TestProfileResolveSubstitutesArgumentsAndContinuation(t *testing.T) {
	reg := DefaultProfileRegistry()
	custom := CLIProfile{
		Name:         "my-agent",
		Description:  "Custom local wrapper",
		Command:      "{{aish_bin}}",
		Transport:    MCPTransportStdioBridge,
		ConfigFormat: MCPConfigFormatMCPServersStdio,
		ConfigPath:   "custom-mcp.json",
		Args: []string{
			"--host={{server_user}}@{{server_host}}:{{server_port}}",
			"--cwd={{remote_cwd}}",
			"--mcp={{mcp_config}}",
			"--ws={{workspace}}",
			"--mode={{mode}}",
			"{{prompt}}",
		},
		ContinueArgs: []string{
			"--continue",
			"{{prompt}}",
		},
		Env: map[string]string{
			"CUSTOM_TOKEN":  "{{mcp_token}}",
			"CUSTOM_SERVER": "{{server_name}}",
		},
	}
	if err := reg.Upsert(custom); err != nil {
		t.Fatalf("Upsert(custom) failed: %v", err)
	}

	params := InvocationParams{
		Prompt:        "verifica o que derrubou o nginx",
		MCPURL:        "http://127.0.0.1:49152/mcp",
		MCPToken:      "tok_secret_123",
		MCPConfigPath: "/tmp/aish-mcp.json",
		WorkspaceDir:  "/tmp/ws-1",
		AishBinary:    "/usr/local/bin/aish-wrapper",
		ServerName:    "Prod Web 01",
		ServerHost:    "10.0.0.12",
		ServerPort:    2222,
		ServerUser:    "ubuntu",
		RemoteCWD:     "/etc/nginx",
		ReadOnly:      true,
	}

	resolved, err := reg.Resolve("my-agent", params)
	if err != nil {
		t.Fatalf("Resolve(my-agent) failed: %v", err)
	}

	wantArgs := []string{
		"--host=ubuntu@10.0.0.12:2222",
		"--cwd=/etc/nginx",
		"--mcp=/tmp/aish-mcp.json",
		"--ws=/tmp/ws-1",
		"--mode=read-only",
		"verifica o que derrubou o nginx",
	}
	if !slices.Equal(resolved.Args, wantArgs) {
		t.Fatalf("Args = %#v, want %#v", resolved.Args, wantArgs)
	}

	params.IsContinuation = true
	cont, err := reg.Resolve("my-agent", params)
	if err != nil {
		t.Fatalf("Resolve continuation failed: %v", err)
	}
	if !slices.Equal(cont.Args, []string{"--continue", "verifica o que derrubou o nginx"}) {
		t.Fatalf("ContinueArgs = %#v", cont.Args)
	}
}

func TestSaveLoadAndParseProfilesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	paths := NewAppPaths(dir)

	loadedDefault, err := LoadProfiles(paths.ProfilesPath())
	if err != nil {
		t.Fatalf("LoadProfiles on missing file failed: %v", err)
	}
	if filepath.Base(paths.ProfilesPath()) != "agents.json" {
		t.Fatalf("expected agents.json, got %q", paths.ProfilesPath())
	}
	if len(loadedDefault.Profiles) != 5 {
		t.Fatalf("expected 5 default profiles, got %d", len(loadedDefault.Profiles))
	}

	if err := loadedDefault.Upsert(CLIProfile{
		Name:         "custom_cli",
		Command:      "custom-ai",
		Transport:    MCPTransportHTTP,
		ConfigFormat: MCPConfigFormatNone,
		Args:         []string{"--url", "{{mcp_url}}", "{{prompt}}"},
	}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	loadedDefault.DefaultAgent = "custom_cli"

	if err := SaveProfiles(paths.ProfilesPath(), loadedDefault); err != nil {
		t.Fatalf("SaveProfiles failed: %v", err)
	}

	reloaded, err := LoadProfiles(paths.ProfilesPath())
	if err != nil {
		t.Fatalf("LoadProfiles after save failed: %v", err)
	}
	if reloaded.DefaultAgent != "custom_cli" {
		t.Fatalf("DefaultAgent = %q, want custom_cli", reloaded.DefaultAgent)
	}
	if _, ok := reloaded.Get("custom_cli"); !ok {
		t.Fatalf("expected custom_cli after reload")
	}

	if err := reloaded.Delete("custom_cli"); !errors.Is(err, ErrCannotDeleteDefaultProfile) {
		t.Fatalf("expected ErrCannotDeleteDefaultProfile, got %v", err)
	}
	if err := reloaded.Delete("opencode"); err != nil {
		t.Fatalf("Delete(opencode) failed: %v", err)
	}
	if _, ok := reloaded.Get("opencode"); ok {
		t.Fatalf("opencode should have been deleted")
	}
}

func TestProfileValidationAndGeminiHTTPUrlConfigRendering(t *testing.T) {
	cases := []struct {
		name    string
		jsonStr string
		wantErr error
	}{
		{
			name:    "unknown field rejected",
			jsonStr: `{"default_agent":"claude","unexpected":true,"profiles":[{"name":"claude","command":"claude","transport":"http"}]}`,
			wantErr: ErrInvalidProfile,
		},
		{
			name:    "unknown placeholder rejected",
			jsonStr: `{"default_agent":"claude","profiles":[{"name":"claude","command":"claude","transport":"http","args":["{{unknown_var}}"]}]}`,
			wantErr: ErrInvalidPlaceholder,
		},
		{
			name:    "path traversal in config_path rejected",
			jsonStr: `{"default_agent":"claude","profiles":[{"name":"claude","command":"claude","transport":"http","config_path":"../escape.json"}]}`,
			wantErr: ErrInvalidProfile,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseProfilesJSON([]byte(tc.jsonStr))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ParseProfilesJSON() err = %v, want %v", err, tc.wantErr)
			}
		})
	}

	reg := DefaultProfileRegistry()
	gemini, _ := reg.Get("gemini")
	gemCfg, err := gemini.RenderMCPConfigJSON(InvocationParams{
		MCPURL:   "http://127.0.0.1:41000/mcp",
		MCPToken: "gem_tok_123",
	})
	if err != nil {
		t.Fatalf("RenderMCPConfigJSON(gemini) failed: %v", err)
	}
	var parsed struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(gemCfg, &parsed); err != nil {
		t.Fatalf("unmarshal gemini config: %v", err)
	}
	aishEntry := parsed.MCPServers["aish"]
	if aishEntry["httpUrl"] != "http://127.0.0.1:41000/mcp" {
		t.Fatalf("gemini config must use httpUrl, got %#v", aishEntry)
	}
	if _, hasURL := aishEntry["url"]; hasURL {
		t.Fatalf("gemini config must NOT set 'url' (reserved for SSE), got %#v", aishEntry)
	}

	codex, _ := reg.Get("codex")
	stdioCfg, err := codex.RenderMCPConfigJSON(InvocationParams{
		AishBinary: filepath.Join("C:", "bin", "aish.exe"),
		MCPURL:     "http://127.0.0.1:9999/mcp",
		MCPToken:   "secret_tok",
	})
	if err != nil {
		t.Fatalf("RenderMCPConfigJSON(stdio) failed: %v", err)
	}
	var anyDoc map[string]any
	if err := json.Unmarshal(stdioCfg, &anyDoc); err != nil {
		t.Fatalf("invalid rendered stdio config json: %v", err)
	}
}

func TestResolveWithoutPromptOmitsPromptArgs(t *testing.T) {
	reg := DefaultProfileRegistry()
	for _, name := range []string{"agy", "claude", "gemini", "codex", "opencode"} {
		res, err := reg.Resolve(name, InvocationParams{Prompt: "", MCPURL: "http://127.0.0.1:1/mcp", MCPToken: "t", MCPConfigPath: "/tmp/x.json"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for i, a := range res.Args {
			if a == "" || a == "{{prompt}}" {
				t.Fatalf("%s: empty or placeholder arg at %d: %q", name, i, res.Args)
			}
			if (a == "-i" || a == "--prompt") && i == len(res.Args)-1 {
				t.Fatalf("%s: dangling prompt flag: %q", name, res.Args)
			}
		}
		withPrompt, err := reg.Resolve(name, InvocationParams{Prompt: "oi", MCPURL: "http://127.0.0.1:1/mcp", MCPToken: "t", MCPConfigPath: "/tmp/x.json"})
		if err != nil {
			t.Fatal(err)
		}
		if len(withPrompt.Args) <= len(res.Args) {
			t.Fatalf("%s: prompt invocation should have more args: %q vs %q", name, withPrompt.Args, res.Args)
		}
	}
}

func TestImagePasteDefaultsFollowThePresetAndCustomProfilesAreOff(t *testing.T) {
	want := map[string]ImagePasteMode{"claude": ImagePastePath, "agy": ImagePastePath, "gemini": ImagePastePath, "codex": ImagePasteNone, "opencode": ImagePasteNone}
	reg := DefaultProfileRegistry()
	for name, mode := range want {
		p, ok := reg.Get(name)
		if !ok {
			t.Fatalf("preset %q missing", name)
		}
		if got := p.EffectiveImagePaste(); got != mode {
			t.Errorf("%s: effective mode %q, want %q", name, got, mode)
		}
	}
	custom := CLIProfile{Name: "mine", Command: "mine", Transport: MCPTransportHTTP}
	if got := custom.EffectiveImagePaste(); got != ImagePasteNone {
		t.Fatalf("custom profile: %q, want none", got)
	}
	custom.ImagePaste = ImagePastePath
	if got := custom.EffectiveImagePaste(); got != ImagePastePath {
		t.Fatalf("declared mode must win: %q", got)
	}
	override := CLIProfile{Name: "claude", Command: "claude", Transport: MCPTransportHTTP, ImagePaste: ImagePasteNone}
	if override.EffectiveImagePaste() != ImagePasteNone {
		t.Fatal("a preset can be switched off")
	}
}

func TestImagePasteValueIsValidated(t *testing.T) {
	p := CLIProfile{Name: "mine", Command: "mine", Transport: MCPTransportHTTP}
	for _, ok := range []ImagePasteMode{"", ImagePasteNone, ImagePastePath} {
		p.ImagePaste = ok
		if err := p.Validate(); err != nil {
			t.Errorf("%q must be valid: %v", ok, err)
		}
	}
	p.ImagePaste = "clipboard"
	err := p.Validate()
	if err == nil || !errors.Is(err, ErrInvalidProfile) || !strings.Contains(err.Error(), "clipboard") {
		t.Fatalf("unknown value must be refused naming it, got %v", err)
	}
}

func TestImagePasteFieldRoundTripsThroughJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agents.json")
	reg := DefaultProfileRegistry()
	if err := reg.Upsert(CLIProfile{Name: "mine", Command: "mine", Transport: MCPTransportHTTP, ImagePaste: ImagePastePath}); err != nil {
		t.Fatal(err)
	}
	if err := SaveProfiles(path, reg); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"image_paste": "path"`) {
		t.Fatalf("declared field must be saved: %s", raw)
	}
	back, err := LoadProfiles(path)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := back.Get("mine"); p.ImagePaste != ImagePastePath {
		t.Fatalf("round trip lost the field: %+v", p)
	}
	if strings.Count(string(raw), "image_paste") != 1 {
		t.Fatal("presets without the field must not write it")
	}
}
