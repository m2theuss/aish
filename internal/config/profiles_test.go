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
	if got := custom.EffectiveImagePaste(); got != ImagePastePath {
		t.Fatalf("custom profile default: %q, want path", got)
	}
	custom.ImagePaste = ImagePasteNone
	if got := custom.EffectiveImagePaste(); got != ImagePasteNone {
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
}

func TestUniversalFallbackPreparesWorkspaceAndEnvOffline(t *testing.T) {
	reg := DefaultProfileRegistry()
	prof, err := reg.GetOrFallback("ia-ultra-hight")
	if err != nil {
		t.Fatalf("GetOrFallback failed: %v", err)
	}
	if prof.Command != "ia-ultra-hight" || prof.ConfigPath != "mcp.json" {
		t.Fatalf("unexpected fallback profile: %+v", prof)
	}

	ws, err := NewTabWorkspace("tab-fallback")
	if err != nil {
		t.Fatalf("NewTabWorkspace failed: %v", err)
	}
	defer ws.Close()

	prepared, err := ws.PrepareInvocation(reg, "ia-ultra-hight", WorkspaceContext{
		ServerName: "prod-web",
		ServerHost: "10.0.0.5",
		ServerPort: 22,
		ServerUser: "ops",
		RemoteCWD:  "/var/log/nginx",
		ReadOnly:   true,
	}, InvocationParams{
		Prompt:   "inspect nginx",
		MCPURL:   "http://127.0.0.1:43210/mcp",
		MCPToken: "tok-xyz",
	})
	if err != nil {
		t.Fatalf("PrepareInvocation failed: %v", err)
	}
	if prepared.Command != "ia-ultra-hight" || len(prepared.Args) != 1 || prepared.Args[0] != "inspect nginx" {
		t.Fatalf("unexpected invocation args: cmd=%q args=%v", prepared.Command, prepared.Args)
	}
	hasEnv := func(want string) bool {
		for _, kv := range prepared.Env {
			if kv == want {
				return true
			}
		}
		return false
	}
	if !hasEnv("AISH_MCP_URL=http://127.0.0.1:43210/mcp") || !hasEnv("AISH_MCP_TOKEN=tok-xyz") || !hasEnv("AISH_MODE=read-only") {
		t.Fatalf("missing expected MCP env vars: %v", prepared.Env)
	}
	for _, doc := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", "mcp.json"} {
		if _, err := os.Stat(filepath.Join(ws.Dir(), doc)); err != nil {
			t.Fatalf("expected %s in tab workspace: %v", doc, err)
		}
	}

	// Empty prompt on universal fallback must launch interactively with zero args.
	interactive, err := reg.Resolve("ia-ultra-hight", InvocationParams{
		Prompt:   "",
		MCPURL:   "http://127.0.0.1:43210/mcp",
		MCPToken: "tok-xyz",
	})
	if err != nil {
		t.Fatalf("Resolve(empty prompt) failed: %v", err)
	}
	if len(interactive.Args) != 0 {
		t.Fatalf("expected empty interactive args for fallback, got %v", interactive.Args)
	}
}

func TestEnsureProfilesCreatesOnFirstRunAndPreservesUserEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agents.json")
	reg, err := EnsureProfiles(path)
	if err != nil {
		t.Fatalf("EnsureProfiles first run failed: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("agents.json must be created on disk: %v", err)
	}
	if err := reg.Upsert(CLIProfile{
		Name:            "my-custom-ai",
		Command:         "my-custom-ai",
		MCPMode:         MCPModeEnvVars,
		Args:            []string{"--ask", "{{prompt}}"},
		EmptyPromptArgs: strSlicePtr("--repl"),
		ImagePaste:      ImagePastePath,
	}); err != nil {
		t.Fatalf("Upsert custom profile failed: %v", err)
	}
	if err := SaveProfiles(path, reg); err != nil {
		t.Fatalf("SaveProfiles failed: %v", err)
	}

	reloaded, err := EnsureProfiles(path)
	if err != nil {
		t.Fatalf("EnsureProfiles reload failed: %v", err)
	}
	p, ok := reloaded.Get("my-custom-ai")
	if !ok || p.MCPMode != MCPModeEnvVars || p.EffectiveImagePaste() != ImagePastePath {
		t.Fatalf("custom profile not preserved: ok=%v profile=%+v", ok, p)
	}
	resEmpty, err := reloaded.Resolve("my-custom-ai", InvocationParams{Prompt: "", MCPURL: "http://127.0.0.1:1/mcp", MCPToken: "t"})
	if err != nil || len(resEmpty.Args) != 1 || resEmpty.Args[0] != "--repl" {
		t.Fatalf("expected empty_prompt_args [--repl], got %v (err=%v)", resEmpty.Args, err)
	}
}

func TestExternalJSONPerSessionKeysMultiTabAndConcurrency(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "mcp_config.json")
	seed := `{
  "mcpServers": {
    "user_custom": {"serverUrl": "https://user.example/mcp"},
    "aish_session": {"serverUrl": "http://127.0.0.1:9999/stale"}
  }
}`
	if err := writeFileAtomic(cfgPath, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	key1, err := RegisterExternalMCPSession(cfgPath, "aish_session", "http://127.0.0.1:1111/mcp", "tok1")
	if err != nil {
		t.Fatal(err)
	}
	key2, err := RegisterExternalMCPSession(cfgPath, "aish_session", "http://127.0.0.1:2222/mcp", "tok2")
	if err != nil {
		t.Fatal(err)
	}
	if key1 == "" || key2 == "" || key1 == key2 {
		t.Fatalf("expected distinct non-empty session keys, got %q and %q", key1, key2)
	}

	rawBoth, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	textBoth := string(rawBoth)
	for _, want := range []string{key1, "http://127.0.0.1:1111/mcp", "Bearer tok1", key2, "http://127.0.0.1:2222/mcp", "Bearer tok2", "user_custom"} {
		if !strings.Contains(textBoth, want) {
			t.Fatalf("expected %q while both tabs active, got:\n%s", want, textBoth)
		}
	}
	if strings.Contains(textBoth, `"aish_session":`) {
		t.Fatalf("stale legacy aish_session should be removed on registration:\n%s", textBoth)
	}

	// First tab closes: its entry disappears, while second tab's URL/token and user_custom remain intact.
	if err := UnregisterExternalMCPSession(cfgPath, key1); err != nil {
		t.Fatal(err)
	}
	rawAfterFirst, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	textAfterFirst := string(rawAfterFirst)
	if strings.Contains(textAfterFirst, key1) || strings.Contains(textAfterFirst, "tok1") {
		t.Fatalf("first session %q should be removed after closing tab 1:\n%s", key1, textAfterFirst)
	}
	for _, want := range []string{key2, "http://127.0.0.1:2222/mcp", "Bearer tok2", "user_custom"} {
		if !strings.Contains(textAfterFirst, want) {
			t.Fatalf("second session %q must stay valid after tab 1 closes; missing %q in:\n%s", key2, want, textAfterFirst)
		}
	}

	// Second tab closes: no aish session entries remain, user_custom stays preserved.
	if err := UnregisterExternalMCPSession(cfgPath, key2); err != nil {
		t.Fatal(err)
	}
	rawAfterLast, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	textAfterLast := string(rawAfterLast)
	if strings.Contains(textAfterLast, "aish_session") {
		t.Fatalf("expected zero aish_session entries after last tab closes:\n%s", textAfterLast)
	}
	if !strings.Contains(textAfterLast, "user_custom") {
		t.Fatalf("expected user_custom preserved:\n%s", textAfterLast)
	}
}

func TestSandboxFieldDefaultValidAndInvalidInProfilesAndFallback(t *testing.T) {
	reg := DefaultProfileRegistry()
	for _, name := range []string{"agy", "claude", "gemini", "codex", "opencode"} {
		p, ok := reg.Get(name)
		if !ok {
			t.Fatalf("missing preset %q", name)
		}
		if got := p.EffectiveSandbox(); got != SandboxStrict {
			t.Fatalf("%s: default EffectiveSandbox() = %q, want %q", name, got, SandboxStrict)
		}
	}
	fb, err := reg.GetOrFallback("unlisted-cli")
	if err != nil {
		t.Fatal(err)
	}
	if got := fb.EffectiveSandbox(); got != SandboxStrict {
		t.Fatalf("fallback default EffectiveSandbox() = %q, want %q", got, SandboxStrict)
	}

	for _, lvl := range []SandboxLevel{SandboxStrict, SandboxStandard, SandboxOff} {
		raw := `{"default_agent":"claude","fallback":{"sandbox":"` + string(lvl) + `"},"profiles":[{"name":"claude","command":"claude","sandbox":"` + string(lvl) + `"}]}`
		parsed, err := ParseProfilesJSON([]byte(raw))
		if err != nil {
			t.Fatalf("ParseProfilesJSON(sandbox=%q) failed: %v", lvl, err)
		}
		p, _ := parsed.Get("claude")
		if p.EffectiveSandbox() != lvl {
			t.Fatalf("profile EffectiveSandbox() = %q, want %q", p.EffectiveSandbox(), lvl)
		}
		fbProf, _ := parsed.GetOrFallback("my-bin")
		if fbProf.EffectiveSandbox() != lvl {
			t.Fatalf("fallback EffectiveSandbox() = %q, want %q", fbProf.EffectiveSandbox(), lvl)
		}
	}

	// Invalid value on profile -> ErrInvalidProfile
	badProfile := `{"default_agent":"claude","profiles":[{"name":"claude","command":"claude","sandbox":"paranoid"}]}`
	if _, err := ParseProfilesJSON([]byte(badProfile)); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("expected ErrInvalidProfile for sandbox=paranoid on profile, got %v", err)
	}

	// Invalid value on fallback -> ErrInvalidProfile
	badFallback := `{"default_agent":"claude","fallback":{"sandbox":"paranoid"},"profiles":[{"name":"claude","command":"claude"}]}`
	if _, err := ParseProfilesJSON([]byte(badFallback)); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("expected ErrInvalidProfile for sandbox=paranoid on fallback, got %v", err)
	}
}

// legacyAgentsJSON mirrors an agents.json generated before empty_prompt_args, mcp_mode and writable_dirs existed.
const legacyAgentsJSON = `{
  "version": 1,
  "default_agent": "claude",
  "profiles": [
    {
      "name": "agy",
      "description": "Antigravity CLI (agy)",
      "command": "agy",
      "transport": "http",
      "config_format": "agy-mcp-config",
      "args": ["-i", "{{prompt}}"],
      "continue_args": ["-c", "-i", "{{prompt}}"],
      "env": {"AISH_MODE": "{{mode}}"}
    },
    {
      "name": "claude",
      "command": "claude",
      "transport": "http",
      "config_format": "mcp-servers-http",
      "config_path": "mcp.json",
      "args": ["--mcp-config", "{{mcp_config}}", "--strict-mcp-config", "--disallowedTools", "Bash,Edit,Write,NotebookEdit", "{{prompt}}"],
      "continue_args": ["-c", "--mcp-config", "{{mcp_config}}", "--strict-mcp-config", "--disallowedTools", "Bash,Edit,Write,NotebookEdit", "{{prompt}}"]
    },
    {
      "name": "gemini",
      "command": "gemini",
      "transport": "http",
      "config_format": "gemini-http-url",
      "config_path": ".gemini/settings.json",
      "args": ["--skip-trust", "-i", "{{prompt}}"],
      "continue_args": ["-r", "latest", "--skip-trust", "-i", "{{prompt}}"]
    },
    {
      "name": "opencode",
      "command": "opencode",
      "transport": "http",
      "config_format": "mcp-servers-http",
      "config_path": "opencode.json",
      "args": ["--prompt", "{{prompt}}"],
      "continue_args": ["--continue", "--prompt", "{{prompt}}"]
    }
  ]
}`

func resolveArgs(t *testing.T, reg *ProfileRegistry, name, prompt string, continuation bool) []string {
	t.Helper()
	res, err := reg.Resolve(name, InvocationParams{
		Prompt: prompt, IsContinuation: continuation,
		MCPURL: "http://127.0.0.1:1/mcp", MCPToken: "t", MCPConfigPath: "/tmp/x.json",
	})
	if err != nil {
		t.Fatalf("Resolve(%s): %v", name, err)
	}
	return res.Args
}

func TestLegacyEmptyPromptLaunchesWithoutDanglingFlags(t *testing.T) {
	reg, err := ParseProfilesJSON([]byte(legacyAgentsJSON))
	if err != nil {
		t.Fatalf("ParseProfilesJSON(legacy): %v", err)
	}
	want := map[string][]string{
		"agy":      {},
		"gemini":   {"--skip-trust"},
		"opencode": {},
	}
	for name, exp := range want {
		got := resolveArgs(t, reg, name, "", false)
		if len(got) != len(exp) || (len(exp) > 0 && !slices.Equal(got, exp)) {
			t.Fatalf("%s without prompt: got %#v, want %#v", name, got, exp)
		}
	}
}

func TestWithBuiltinEmptyPromptArgs(t *testing.T) {
	builtin := func(name string) CLIProfile {
		p, ok := DefaultProfileRegistry().Get(name)
		if !ok {
			t.Fatalf("missing built-in %q", name)
		}
		return p
	}
	legacy := func(name string) CLIProfile {
		p := builtin(name)
		p.EmptyPromptArgs = nil
		return p
	}

	t.Run("unchanged args inherit preset", func(t *testing.T) {
		got := withBuiltinEmptyPromptArgs(legacy("gemini"))
		if got.EmptyPromptArgs == nil || !slices.Equal(*got.EmptyPromptArgs, []string{"--skip-trust"}) {
			t.Fatalf("gemini must inherit --skip-trust, got %#v", got.EmptyPromptArgs)
		}
		agy := withBuiltinEmptyPromptArgs(legacy("agy"))
		if agy.EmptyPromptArgs == nil || len(*agy.EmptyPromptArgs) != 0 {
			t.Fatalf("agy must inherit an explicit empty list, got %#v", agy.EmptyPromptArgs)
		}
	})
	t.Run("edited args", func(t *testing.T) {
		p := legacy("agy")
		p.Args = []string{"--effort", "high", "-i", "{{prompt}}"}
		if got := withBuiltinEmptyPromptArgs(p); got.EmptyPromptArgs != nil {
			t.Fatalf("edited args must not inherit, got %#v", got.EmptyPromptArgs)
		}
	})
	t.Run("edited continue_args", func(t *testing.T) {
		p := legacy("agy")
		p.ContinueArgs = []string{"--continue", "-i", "{{prompt}}"}
		if got := withBuiltinEmptyPromptArgs(p); got.EmptyPromptArgs != nil {
			t.Fatalf("edited continue_args must not inherit, got %#v", got.EmptyPromptArgs)
		}
	})
	t.Run("unknown name", func(t *testing.T) {
		p := CLIProfile{Name: "meu-cli", Command: "meu-cli", Args: []string{"-i", "{{prompt}}"}}
		if got := withBuiltinEmptyPromptArgs(p); got.EmptyPromptArgs != nil {
			t.Fatalf("unknown profile must not inherit, got %#v", got.EmptyPromptArgs)
		}
	})
	t.Run("declared empty_prompt_args wins", func(t *testing.T) {
		p := legacy("agy")
		p.EmptyPromptArgs = strSlicePtr("--model", "x")
		if got := withBuiltinEmptyPromptArgs(p); !slices.Equal(*got.EmptyPromptArgs, []string{"--model", "x"}) {
			t.Fatalf("declared value must win, got %#v", *got.EmptyPromptArgs)
		}
	})
	t.Run("declared continue_empty_prompt_args wins", func(t *testing.T) {
		p := legacy("agy")
		p.ContinueEmptyPromptArgs = strSlicePtr("-c")
		if got := withBuiltinEmptyPromptArgs(p); got.EmptyPromptArgs != nil {
			t.Fatalf("explicit continue_empty_prompt_args must disable inheritance, got %#v", got.EmptyPromptArgs)
		}
	})
}

func TestLegacyProfilesWithPromptKeepOriginalArgs(t *testing.T) {
	reg, err := ParseProfilesJSON([]byte(legacyAgentsJSON))
	if err != nil {
		t.Fatal(err)
	}
	const prompt = "verifica os logs"
	if got := resolveArgs(t, reg, "agy", prompt, false); !slices.Equal(got, []string{"-i", prompt}) {
		t.Fatalf("agy with prompt: %#v", got)
	}
	if got := resolveArgs(t, reg, "agy", prompt, true); !slices.Equal(got, []string{"-c", "-i", prompt}) {
		t.Fatalf("agy continuation with prompt: %#v", got)
	}
	if got := resolveArgs(t, reg, "gemini", prompt, false); !slices.Equal(got, []string{"--skip-trust", "-i", prompt}) {
		t.Fatalf("gemini with prompt: %#v", got)
	}
}

func TestLegacyInheritanceRespectsUserCustomization(t *testing.T) {
	t.Run("declared empty_prompt_args wins", func(t *testing.T) {
		reg, err := ParseProfilesJSON([]byte(`{"default_agent":"agy","profiles":[{"name":"agy","command":"agy","args":["-i","{{prompt}}"],"continue_args":["-c","-i","{{prompt}}"],"empty_prompt_args":["--model","x"]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := resolveArgs(t, reg, "agy", "", false); !slices.Equal(got, []string{"--model", "x"}) {
			t.Fatalf("got %#v", got)
		}
	})
	t.Run("edited args do not inherit", func(t *testing.T) {
		reg, err := ParseProfilesJSON([]byte(`{"default_agent":"agy","profiles":[{"name":"agy","command":"agy","args":["--effort","high","-i","{{prompt}}"]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := resolveArgs(t, reg, "agy", "", false); !slices.Equal(got, []string{"--effort", "high", "-i"}) {
			t.Fatalf("only {{prompt}} tokens may be dropped, got %#v", got)
		}
	})
	t.Run("unknown profile only drops prompt tokens", func(t *testing.T) {
		reg, err := ParseProfilesJSON([]byte(`{"default_agent":"meu-cli","profiles":[{"name":"meu-cli","command":"meu-cli","args":["--ask","{{prompt}}"]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := resolveArgs(t, reg, "meu-cli", "", false); !slices.Equal(got, []string{"--ask"}) {
			t.Fatalf("got %#v", got)
		}
	})
}

func TestLegacyResolveDoesNotRewriteAgentsJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agents.json")
	if err := os.WriteFile(path, []byte(legacyAgentsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := EnsureProfiles(path)
	if err != nil {
		t.Fatal(err)
	}
	resolveArgs(t, reg, "agy", "", false)
	resolveArgs(t, reg, "gemini", "", true)

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != legacyAgentsJSON {
		t.Fatalf("agents.json content changed:\n%s", after)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !st.ModTime().Equal(before.ModTime()) {
		t.Fatalf("agents.json ModTime changed: %v -> %v", before.ModTime(), st.ModTime())
	}
	if p, _ := reg.Get("agy"); p.EmptyPromptArgs != nil {
		t.Fatalf("loaded profile must stay untouched (inheritance only at Resolve), got %#v", p.EmptyPromptArgs)
	}
}
