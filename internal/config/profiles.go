package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const currentProfilesVersion = 1

// MCPTransport defines how a local AI CLI connects to aish's local MCP bridge.
type MCPTransport string

const (
	MCPTransportHTTP        MCPTransport = "http"
	MCPTransportStdioBridge MCPTransport = "stdio-bridge"
)

// MCPMode defines how a profile delivers aish's local MCP bridge to the local CLI.
type MCPMode string

const (
	MCPModeWorkspaceFile MCPMode = "workspace_file"
	MCPModeEnvVars       MCPMode = "env_vars"
	MCPModeExternalJSON  MCPMode = "external_json"
)

// MCPConfigFormat defines workspace MCP configuration file generation for a CLI profile.
type MCPConfigFormat string

const (
	MCPConfigFormatNone            MCPConfigFormat = "none"
	MCPConfigFormatMCPServersHTTP  MCPConfigFormat = "mcp-servers-http"
	MCPConfigFormatGeminiHTTP      MCPConfigFormat = "gemini-http-url"
	MCPConfigFormatMCPServersStdio MCPConfigFormat = "mcp-servers-stdio"
	MCPConfigFormatAgyGlobal       MCPConfigFormat = "agy-mcp-config"
)

var (
	ErrProfileNotFound            = errors.New("cli profile not found")
	ErrInvalidProfile             = errors.New("invalid cli profile")
	ErrInvalidPlaceholder         = errors.New("invalid template placeholder")
	ErrCannotDeleteDefaultProfile = errors.New("cannot delete active default cli profile")
)

// ImagePasteMode is how a pasted clipboard image reaches an agent.
type ImagePasteMode string

const (
	// ImagePasteNone: the agent is not known to accept an image path, so pasting an image only shows a notice.
	ImagePasteNone ImagePasteMode = "none"
	// ImagePastePath: the image is saved as a file in the tab workspace and its path is pasted into the prompt.
	ImagePastePath ImagePasteMode = "path"
)

// EffectiveImagePaste returns the declared image paste mode, defaulting to ImagePastePath when omitted.
func (p CLIProfile) EffectiveImagePaste() ImagePasteMode {
	if p.ImagePaste != "" {
		return p.ImagePaste
	}
	return ImagePastePath
}

// SandboxLevel declares the OS process isolation level for a local CLI profile ("strict", "standard", or "off").
type SandboxLevel string

const (
	SandboxStrict   SandboxLevel = "strict"
	SandboxStandard SandboxLevel = "standard"
	SandboxOff      SandboxLevel = "off"
)

// EffectiveSandbox returns the declared sandbox level, defaulting to SandboxStrict when omitted.
func (p CLIProfile) EffectiveSandbox() SandboxLevel {
	s := SandboxLevel(strings.ToLower(strings.TrimSpace(string(p.Sandbox))))
	if s != "" {
		return s
	}
	return SandboxStrict
}

// EffectiveSandbox returns the declared fallback sandbox level, defaulting to SandboxStrict when omitted.
func (f FallbackConfig) EffectiveSandbox() SandboxLevel {
	s := SandboxLevel(strings.ToLower(strings.TrimSpace(string(f.Sandbox))))
	if s != "" {
		return s
	}
	return SandboxStrict
}

func strSlicePtr(s ...string) *[]string {
	cp := make([]string, len(s))
	copy(cp, s)
	return &cp
}

var profileNameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

var validPlaceholders = map[string]struct{}{
	"prompt":      {},
	"mcp_url":     {},
	"mcp_token":   {},
	"mcp_config":  {},
	"workspace":   {},
	"aish_bin":    {},
	"server_name": {},
	"server_host": {},
	"server_port": {},
	"server_user": {},
	"remote_cwd":  {},
	"mode":        {},
}

// CLIProfile declaratively configures how aish spawns and bridges a local AI CLI agent.
type CLIProfile struct {
	Name                    string            `json:"name"`
	Description             string            `json:"description,omitempty"`
	Command                 string            `json:"command"`
	Transport               MCPTransport      `json:"transport,omitempty"`
	MCPMode                 MCPMode           `json:"mcp_mode,omitempty"`
	ConfigFormat            MCPConfigFormat   `json:"config_format,omitempty"`
	ConfigPath              string            `json:"config_path,omitempty"`
	ExternalMCPPath         string            `json:"external_mcp_path,omitempty"`
	ExternalMCPKey          string            `json:"external_mcp_key,omitempty"`
	Args                    []string          `json:"args,omitempty"`
	ContinueArgs            []string          `json:"continue_args,omitempty"`
	EmptyPromptArgs         *[]string         `json:"empty_prompt_args,omitempty"`
	ContinueEmptyPromptArgs *[]string         `json:"continue_empty_prompt_args,omitempty"`
	Env                     map[string]string `json:"env,omitempty"`
	// ImagePaste says whether the agent accepts an image pasted as a file path in its prompt ("path" or "none").
	ImagePaste ImagePasteMode `json:"image_paste,omitempty"`
	// Sandbox configures local OS process isolation ("strict", "standard", or "off"; defaults to "strict").
	Sandbox SandboxLevel `json:"sandbox,omitempty"`
	// WritableDirs lists extra directories the agent may write to inside the sandbox, in addition to its
	// workspace. Relative paths are resolved from the home directory (for example ".config/myagent").
	// Missing directories are created before the agent starts.
	// Omitted (nil) means the built-in default for this profile name, if any; an explicit list, even empty, wins.
	WritableDirs *[]string `json:"writable_dirs,omitempty"`
}

// FallbackConfig declaratively configures how unlisted PATH binaries are invoked via `@<binary>`.
type FallbackConfig struct {
	Transport       MCPTransport      `json:"transport,omitempty"`
	MCPMode         MCPMode           `json:"mcp_mode,omitempty"`
	ConfigFormat    MCPConfigFormat   `json:"config_format,omitempty"`
	ConfigPath      string            `json:"config_path,omitempty"`
	ExternalMCPPath string            `json:"external_mcp_path,omitempty"`
	ExternalMCPKey  string            `json:"external_mcp_key,omitempty"`
	Args            []string          `json:"args,omitempty"`
	ContinueArgs    []string          `json:"continue_args,omitempty"`
	EmptyPromptArgs *[]string         `json:"empty_prompt_args,omitempty"`
	Env             map[string]string `json:"env,omitempty"`
	ImagePaste      ImagePasteMode    `json:"image_paste,omitempty"`
	Sandbox         SandboxLevel      `json:"sandbox,omitempty"`
}

// DefaultFallbackConfig returns the default universal fallback template for unlisted PATH binaries.
func DefaultFallbackConfig() FallbackConfig {
	return FallbackConfig{
		Transport:       MCPTransportHTTP,
		MCPMode:         MCPModeWorkspaceFile,
		ConfigFormat:    MCPConfigFormatMCPServersHTTP,
		ConfigPath:      "mcp.json",
		Args:            []string{"{{prompt}}"},
		EmptyPromptArgs: strSlicePtr(),
		ImagePaste:      ImagePastePath,
		Env: map[string]string{
			"AISH_REMOTE_HOST": "{{server_host}}",
			"AISH_REMOTE_USER": "{{server_user}}",
			"AISH_REMOTE_PWD":  "{{remote_cwd}}",
			"AISH_MODE":        "{{mode}}",
		},
	}
}

// ProfileRegistry holds all configured AI CLI profiles, optional extra search paths, fallback template,
// and the default agent selection.
type ProfileRegistry struct {
	Version      int             `json:"version"`
	DefaultAgent string          `json:"default_agent"`
	ExtraPaths   []string        `json:"extra_paths,omitempty"`
	Fallback     *FallbackConfig `json:"fallback,omitempty"`
	Profiles     []CLIProfile    `json:"profiles"`
}

// InvocationParams supplies runtime session values for template expansion when launching a CLI.
type InvocationParams struct {
	Prompt         string
	MCPURL         string
	MCPToken       string
	MCPConfigPath  string
	WorkspaceDir   string
	AishBinary     string
	ServerName     string
	ServerHost     string
	ServerPort     int
	ServerUser     string
	RemoteCWD      string
	ReadOnly       bool
	IsContinuation bool
}

// ResolvedInvocation contains the final command, expanded arguments, environment variables, and optional cleanup.
type ResolvedInvocation struct {
	ProfileName    string
	Command        string
	Args           []string
	Env            []string
	WorkspaceDir   string
	Transport      MCPTransport
	ConfigFormat   MCPConfigFormat
	ConfigPath     string
	Sandbox        SandboxLevel
	WritableDirs   []string
	IsContinuation bool
	Cleanup        func()
}

// DefaultProfileRegistry returns out-of-the-box editable presets for agy, claude, gemini, codex, and opencode.
func DefaultProfileRegistry() *ProfileRegistry {
	fb := DefaultFallbackConfig()
	return &ProfileRegistry{
		Version:      currentProfilesVersion,
		DefaultAgent: "claude",
		Fallback:     &fb,
		Profiles: []CLIProfile{
			{
				Name:            "agy",
				Description:     "Antigravity CLI (agy)",
				Command:         "agy",
				Transport:       MCPTransportHTTP,
				MCPMode:         MCPModeExternalJSON,
				ConfigFormat:    MCPConfigFormatAgyGlobal,
				ExternalMCPPath: "~/.gemini/config/mcp_config.json",
				ExternalMCPKey:  "aish_session",
				WritableDirs:    &[]string{".gemini", ".config/antigravity"},
				Args:            []string{"-i", "{{prompt}}"},
				ContinueArgs:    []string{"-c", "-i", "{{prompt}}"},
				EmptyPromptArgs: strSlicePtr(),
				ImagePaste:      ImagePastePath,
				Env: map[string]string{
					"AISH_REMOTE_HOST": "{{server_host}}",
					"AISH_REMOTE_USER": "{{server_user}}",
					"AISH_REMOTE_PWD":  "{{remote_cwd}}",
					"AISH_MODE":        "{{mode}}",
				},
			},
			{
				Name:         "claude",
				Description:  "Anthropic Claude Code CLI",
				Command:      "claude",
				Transport:    MCPTransportHTTP,
				MCPMode:      MCPModeWorkspaceFile,
				ConfigFormat: MCPConfigFormatMCPServersHTTP,
				ConfigPath:   "mcp.json",
				Args: []string{
					"--mcp-config", "{{mcp_config}}",
					"--strict-mcp-config",
					"--disallowedTools", "Bash,Edit,Write,NotebookEdit",
					"{{prompt}}",
				},
				ContinueArgs: []string{
					"-c",
					"--mcp-config", "{{mcp_config}}",
					"--strict-mcp-config",
					"--disallowedTools", "Bash,Edit,Write,NotebookEdit",
					"{{prompt}}",
				},
				EmptyPromptArgs: strSlicePtr(
					"--mcp-config", "{{mcp_config}}",
					"--strict-mcp-config",
					"--disallowedTools", "Bash,Edit,Write,NotebookEdit",
				),
				ImagePaste: ImagePastePath,
				Env: map[string]string{
					"AISH_REMOTE_HOST": "{{server_host}}",
					"AISH_REMOTE_USER": "{{server_user}}",
					"AISH_MODE":        "{{mode}}",
				},
			},
			{
				Name:            "gemini",
				Description:     "Google Gemini CLI",
				Command:         "gemini",
				Transport:       MCPTransportHTTP,
				MCPMode:         MCPModeWorkspaceFile,
				ConfigFormat:    MCPConfigFormatGeminiHTTP,
				ConfigPath:      filepath.ToSlash(filepath.Join(".gemini", "settings.json")),
				Args:            []string{"--skip-trust", "-i", "{{prompt}}"},
				ContinueArgs:    []string{"-r", "latest", "--skip-trust", "-i", "{{prompt}}"},
				EmptyPromptArgs: strSlicePtr("--skip-trust"),
				ImagePaste:      ImagePastePath,
				Env: map[string]string{
					"AISH_REMOTE_HOST": "{{server_host}}",
					"AISH_REMOTE_USER": "{{server_user}}",
					"AISH_MODE":        "{{mode}}",
				},
			},
			{
				Name:            "codex",
				Description:     "OpenAI Codex CLI",
				Command:         "codex",
				Transport:       MCPTransportStdioBridge,
				MCPMode:         MCPModeWorkspaceFile,
				ConfigFormat:    MCPConfigFormatMCPServersStdio,
				ConfigPath:      "mcp.json",
				Args:            []string{"{{prompt}}"},
				ContinueArgs:    []string{"resume", "--last", "{{prompt}}"},
				EmptyPromptArgs: strSlicePtr(),
				ImagePaste:      ImagePasteNone,
				Env: map[string]string{
					"CODEX_MCP_CONFIG": "{{mcp_config}}",
					"AISH_REMOTE_HOST": "{{server_host}}",
					"AISH_REMOTE_USER": "{{server_user}}",
					"AISH_MODE":        "{{mode}}",
				},
			},
			{
				Name:            "opencode",
				Description:     "OpenCode CLI",
				Command:         "opencode",
				Transport:       MCPTransportHTTP,
				MCPMode:         MCPModeWorkspaceFile,
				ConfigFormat:    MCPConfigFormatMCPServersHTTP,
				ConfigPath:      "opencode.json",
				Args:            []string{"--prompt", "{{prompt}}"},
				ContinueArgs:    []string{"--continue", "--prompt", "{{prompt}}"},
				EmptyPromptArgs: strSlicePtr(),
				ImagePaste:      ImagePasteNone,
				Env: map[string]string{
					"OPENCODE_MCP_CONFIG": "{{mcp_config}}",
					"AISH_REMOTE_HOST":    "{{server_host}}",
					"AISH_REMOTE_USER":    "{{server_user}}",
					"AISH_MODE":           "{{mode}}",
				},
			},
		},
	}
}

// Validate verifies structural and template validity for a single CLI profile.
func (p CLIProfile) Validate() error {
	if !profileNameRegex.MatchString(p.Name) {
		return fmt.Errorf("%w: invalid name %q (must match %s)", ErrInvalidProfile, p.Name, profileNameRegex.String())
	}
	if strings.TrimSpace(p.Command) == "" {
		return fmt.Errorf("%w: profile %q command cannot be empty", ErrInvalidProfile, p.Name)
	}
	switch p.ImagePaste {
	case "", ImagePasteNone, ImagePastePath:
	default:
		return fmt.Errorf("%w: profile %q image_paste %q must be %q or %q", ErrInvalidProfile, p.Name, p.ImagePaste, ImagePastePath, ImagePasteNone)
	}
	switch SandboxLevel(strings.ToLower(strings.TrimSpace(string(p.Sandbox)))) {
	case "", SandboxStrict, SandboxStandard, SandboxOff:
	default:
		return fmt.Errorf("%w: profile %q sandbox %q must be %q, %q, or %q", ErrInvalidProfile, p.Name, p.Sandbox, SandboxStrict, SandboxStandard, SandboxOff)
	}
	switch p.EffectiveTransport() {
	case MCPTransportHTTP, MCPTransportStdioBridge:
	default:
		return fmt.Errorf("%w: profile %q unsupported transport %q", ErrInvalidProfile, p.Name, p.Transport)
	}
	switch p.EffectiveMCPMode() {
	case MCPModeWorkspaceFile, MCPModeEnvVars, MCPModeExternalJSON:
	default:
		return fmt.Errorf("%w: profile %q unsupported mcp_mode %q", ErrInvalidProfile, p.Name, p.MCPMode)
	}
	switch p.effectiveConfigFormat() {
	case MCPConfigFormatNone, MCPConfigFormatMCPServersHTTP, MCPConfigFormatGeminiHTTP, MCPConfigFormatMCPServersStdio, MCPConfigFormatAgyGlobal:
	default:
		return fmt.Errorf("%w: profile %q unsupported config_format %q", ErrInvalidProfile, p.Name, p.ConfigFormat)
	}
	if p.ConfigPath != "" {
		cleaned := filepath.Clean(filepath.FromSlash(p.ConfigPath))
		if filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%w: profile %q config_path %q must stay relative inside workspace", ErrInvalidProfile, p.Name, p.ConfigPath)
		}
	}

	if err := validateTemplateString(p.Command); err != nil {
		return fmt.Errorf("profile %q command: %w", p.Name, err)
	}
	for i, arg := range p.Args {
		if err := validateTemplateString(arg); err != nil {
			return fmt.Errorf("profile %q args[%d]: %w", p.Name, i, err)
		}
	}
	for i, arg := range p.ContinueArgs {
		if err := validateTemplateString(arg); err != nil {
			return fmt.Errorf("profile %q continue_args[%d]: %w", p.Name, i, err)
		}
	}
	if p.EmptyPromptArgs != nil {
		for i, arg := range *p.EmptyPromptArgs {
			if err := validateTemplateString(arg); err != nil {
				return fmt.Errorf("profile %q empty_prompt_args[%d]: %w", p.Name, i, err)
			}
		}
	}
	if p.ContinueEmptyPromptArgs != nil {
		for i, arg := range *p.ContinueEmptyPromptArgs {
			if err := validateTemplateString(arg); err != nil {
				return fmt.Errorf("profile %q continue_empty_prompt_args[%d]: %w", p.Name, i, err)
			}
		}
	}
	for k, v := range p.Env {
		if strings.TrimSpace(k) == "" || strings.ContainsRune(k, '=') {
			return fmt.Errorf("%w: profile %q invalid env key %q", ErrInvalidProfile, p.Name, k)
		}
		if err := validateTemplateString(v); err != nil {
			return fmt.Errorf("profile %q env[%q]: %w", p.Name, k, err)
		}
	}
	return nil
}

// EffectiveTransport returns the profile's MCP transport, defaulting to HTTP when omitted.
func (p CLIProfile) EffectiveTransport() MCPTransport {
	if p.Transport == "" {
		return MCPTransportHTTP
	}
	return p.Transport
}

// EffectiveMCPMode resolves the declarative mcp_mode, inferring it from legacy config_format when omitted.
func (p CLIProfile) EffectiveMCPMode() MCPMode {
	if p.MCPMode != "" {
		return p.MCPMode
	}
	switch p.ConfigFormat {
	case MCPConfigFormatAgyGlobal:
		return MCPModeExternalJSON
	case MCPConfigFormatNone:
		return MCPModeEnvVars
	case "":
		if strings.TrimSpace(p.ExternalMCPPath) != "" {
			return MCPModeExternalJSON
		}
		if strings.TrimSpace(p.ConfigPath) != "" {
			return MCPModeWorkspaceFile
		}
		return MCPModeEnvVars
	default:
		return MCPModeWorkspaceFile
	}
}

func (p CLIProfile) effectiveConfigFormat() MCPConfigFormat {
	if p.ConfigFormat != "" {
		return p.ConfigFormat
	}
	switch p.EffectiveMCPMode() {
	case MCPModeWorkspaceFile:
		if p.EffectiveTransport() == MCPTransportStdioBridge {
			return MCPConfigFormatMCPServersStdio
		}
		return MCPConfigFormatMCPServersHTTP
	case MCPModeExternalJSON:
		return MCPConfigFormatAgyGlobal
	default:
		return MCPConfigFormatNone
	}
}

// EffectiveExternalMCPKey returns the mcpServers key used in external_json mode.
func (p CLIProfile) EffectiveExternalMCPKey() string {
	if k := strings.TrimSpace(p.ExternalMCPKey); k != "" {
		return k
	}
	return agySessionServerName
}

// EffectiveConfigPath returns the workspace-relative MCP config path for the profile.
func (p CLIProfile) EffectiveConfigPath() string {
	if strings.TrimSpace(p.ConfigPath) != "" {
		return filepath.FromSlash(strings.TrimSpace(p.ConfigPath))
	}
	switch p.effectiveConfigFormat() {
	case MCPConfigFormatGeminiHTTP:
		return filepath.Join(".gemini", "settings.json")
	case MCPConfigFormatMCPServersHTTP, MCPConfigFormatMCPServersStdio:
		return "mcp.json"
	default:
		return ""
	}
}

// RenderMCPConfigJSON produces the workspace MCP configuration JSON when ConfigFormat requires one.
func (p CLIProfile) RenderMCPConfigJSON(params InvocationParams) ([]byte, error) {
	switch p.effectiveConfigFormat() {
	case MCPConfigFormatNone, MCPConfigFormatAgyGlobal:
		return nil, nil
	case MCPConfigFormatMCPServersHTTP:
		if strings.TrimSpace(params.MCPURL) == "" || strings.TrimSpace(params.MCPToken) == "" {
			return nil, fmt.Errorf("%w: mcp_url and mcp_token are required for http mcp config", ErrInvalidProfile)
		}
		doc := map[string]any{
			"mcpServers": map[string]any{
				"aish": map[string]any{
					"type": "http",
					"url":  params.MCPURL,
					"headers": map[string]string{
						"Authorization": "Bearer " + params.MCPToken,
					},
				},
			},
		}
		return json.MarshalIndent(doc, "", "  ")
	case MCPConfigFormatGeminiHTTP:
		if strings.TrimSpace(params.MCPURL) == "" || strings.TrimSpace(params.MCPToken) == "" {
			return nil, fmt.Errorf("%w: mcp_url and mcp_token are required for gemini httpUrl mcp config", ErrInvalidProfile)
		}
		doc := map[string]any{
			"mcpServers": map[string]any{
				"aish": map[string]any{
					"httpUrl": params.MCPURL,
					"headers": map[string]string{
						"Authorization": "Bearer " + params.MCPToken,
					},
				},
			},
		}
		return json.MarshalIndent(doc, "", "  ")
	case MCPConfigFormatMCPServersStdio:
		if strings.TrimSpace(params.AishBinary) == "" || strings.TrimSpace(params.MCPURL) == "" || strings.TrimSpace(params.MCPToken) == "" {
			return nil, fmt.Errorf("%w: aish_bin, mcp_url, and mcp_token are required for stdio mcp config", ErrInvalidProfile)
		}
		doc := map[string]any{
			"mcpServers": map[string]any{
				"aish": map[string]any{
					"command": params.AishBinary,
					"args":    []string{"--mcp-bridge", params.MCPURL},
					"env": map[string]string{
						"AISH_MCP_TOKEN": params.MCPToken,
					},
				},
			},
		}
		return json.MarshalIndent(doc, "", "  ")
	default:
		return nil, fmt.Errorf("%w: unsupported config_format %q", ErrInvalidProfile, p.ConfigFormat)
	}
}

// Validate ensures the registry contains valid unique profiles and a valid DefaultAgent.
func (r *ProfileRegistry) Validate() error {
	if r == nil {
		return fmt.Errorf("%w: nil registry", ErrInvalidProfile)
	}
	if len(r.Profiles) == 0 {
		return fmt.Errorf("%w: registry must contain at least one profile", ErrInvalidProfile)
	}
	seen := make(map[string]struct{}, len(r.Profiles))
	hasDefault := false
	for _, p := range r.Profiles {
		if err := p.Validate(); err != nil {
			return err
		}
		if _, dup := seen[p.Name]; dup {
			return fmt.Errorf("%w: duplicate profile %q", ErrInvalidProfile, p.Name)
		}
		seen[p.Name] = struct{}{}
		if p.Name == r.DefaultAgent {
			hasDefault = true
		}
	}
	if strings.TrimSpace(r.DefaultAgent) == "" || !hasDefault {
		return fmt.Errorf("%w: default_agent %q does not match any registered profile", ErrInvalidProfile, r.DefaultAgent)
	}
	if r.Fallback != nil {
		if err := r.fallbackToProfile("fallback").Validate(); err != nil {
			return err
		}
	}
	return nil
}

// EffectiveFallback returns the configured fallback template, or DefaultFallbackConfig when omitted.
func (r *ProfileRegistry) EffectiveFallback() FallbackConfig {
	def := DefaultFallbackConfig()
	if r == nil || r.Fallback == nil {
		return def
	}
	fb := *r.Fallback
	if fb.Transport == "" {
		fb.Transport = def.Transport
	}
	if fb.MCPMode == "" {
		fb.MCPMode = def.MCPMode
	}
	if fb.ConfigFormat == "" && fb.MCPMode == MCPModeWorkspaceFile {
		fb.ConfigFormat = def.ConfigFormat
	}
	if fb.ConfigPath == "" && fb.MCPMode == MCPModeWorkspaceFile {
		fb.ConfigPath = def.ConfigPath
	}
	if fb.Args == nil {
		fb.Args = append([]string(nil), def.Args...)
	}
	if fb.EmptyPromptArgs == nil {
		fb.EmptyPromptArgs = strSlicePtr()
	}
	if fb.ImagePaste == "" {
		fb.ImagePaste = def.ImagePaste
	}
	if fb.Env == nil {
		fb.Env = make(map[string]string, len(def.Env))
		for k, v := range def.Env {
			fb.Env[k] = v
		}
	}
	return fb
}

func (r *ProfileRegistry) fallbackToProfile(binName string) CLIProfile {
	fb := r.EffectiveFallback()
	return CLIProfile{
		Name:            binName,
		Description:     "Universal PATH CLI fallback",
		Command:         binName,
		Transport:       fb.Transport,
		MCPMode:         fb.MCPMode,
		ConfigFormat:    fb.ConfigFormat,
		ConfigPath:      fb.ConfigPath,
		ExternalMCPPath: fb.ExternalMCPPath,
		ExternalMCPKey:  fb.ExternalMCPKey,
		Args:            append([]string(nil), fb.Args...),
		ContinueArgs:    append([]string(nil), fb.ContinueArgs...),
		EmptyPromptArgs: cloneStrSlicePtr(fb.EmptyPromptArgs),
		Env:             cloneStringMap(fb.Env),
		ImagePaste:      fb.ImagePaste,
		Sandbox:         fb.Sandbox,
	}
}

// Get looks up a profile by name, falling back to DefaultAgent when name is empty.
func (r *ProfileRegistry) Get(name string) (CLIProfile, bool) {
	if r == nil {
		return CLIProfile{}, false
	}
	target := strings.ToLower(strings.TrimSpace(name))
	if target == "" {
		target = r.DefaultAgent
	}
	for _, p := range r.Profiles {
		if p.Name == target {
			return cloneProfile(p), true
		}
	}
	return CLIProfile{}, false
}

// Upsert inserts a new profile or replaces an existing profile with the same Name.
func (r *ProfileRegistry) Upsert(profile CLIProfile) error {
	profile.Name = strings.ToLower(strings.TrimSpace(profile.Name))
	if err := profile.Validate(); err != nil {
		return err
	}
	for i := range r.Profiles {
		if r.Profiles[i].Name == profile.Name {
			r.Profiles[i] = cloneProfile(profile)
			return nil
		}
	}
	r.Profiles = append(r.Profiles, cloneProfile(profile))
	if r.DefaultAgent == "" {
		r.DefaultAgent = profile.Name
	}
	return nil
}

// Delete removes a non-default profile by name.
func (r *ProfileRegistry) Delete(name string) error {
	target := strings.ToLower(strings.TrimSpace(name))
	if target == r.DefaultAgent {
		return fmt.Errorf("%w: %q", ErrCannotDeleteDefaultProfile, target)
	}
	for i, p := range r.Profiles {
		if p.Name == target {
			r.Profiles = append(r.Profiles[:i], r.Profiles[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("%w: %q", ErrProfileNotFound, target)
}

// GetOrFallback returns the configured profile for name (or DefaultAgent when empty),
// or synthesizes a universal fallback profile for any unlisted CLI binary on PATH.
func (r *ProfileRegistry) GetOrFallback(name string) (CLIProfile, error) {
	if p, ok := r.Get(name); ok {
		if p.ImagePaste == "" {
			p.ImagePaste = r.EffectiveFallback().ImagePaste
		}
		return p, nil
	}
	bin := strings.TrimSpace(name)
	if bin == "" {
		return CLIProfile{}, fmt.Errorf("%w: empty agent name and no default configured", ErrProfileNotFound)
	}
	return r.fallbackToProfile(bin), nil
}

// UniversalFallbackProfile builds an ad-hoc profile for any CLI binary not listed in agents.json.
func UniversalFallbackProfile(binName string) CLIProfile {
	return (*ProfileRegistry)(nil).fallbackToProfile(binName)
}

// Resolve selects the named (or default) CLI profile — falling back universally to any binary name —
// and expands all argument and environment placeholders.
func (r *ProfileRegistry) Resolve(agentName string, params InvocationParams) (ResolvedInvocation, error) {
	profile, err := r.GetOrFallback(agentName)
	if err != nil {
		return ResolvedInvocation{}, err
	}
	profile = withBuiltinEmptyPromptArgs(profile)

	if params.MCPConfigPath == "" && params.WorkspaceDir != "" {
		if rel := profile.EffectiveConfigPath(); rel != "" {
			params.MCPConfigPath = filepath.Join(params.WorkspaceDir, rel)
		}
	}

	values := placeholderMap(params)

	cmd, err := expandTemplateString(profile.Command, values)
	if err != nil {
		return ResolvedInvocation{}, err
	}

	rawArgs := profile.Args
	if params.IsContinuation && len(profile.ContinueArgs) > 0 {
		rawArgs = profile.ContinueArgs
	}

	if strings.TrimSpace(params.Prompt) == "" {
		if params.IsContinuation && profile.ContinueEmptyPromptArgs != nil {
			rawArgs = *profile.ContinueEmptyPromptArgs
		} else if profile.EmptyPromptArgs != nil {
			rawArgs = *profile.EmptyPromptArgs
		} else {
			rawArgs = dropEmptyPromptArgs(rawArgs)
		}
	}

	args := make([]string, len(rawArgs))
	for i, rawArg := range rawArgs {
		expanded, err := expandTemplateString(rawArg, values)
		if err != nil {
			return ResolvedInvocation{}, err
		}
		args[i] = expanded
	}

	modeVal := "read-write"
	if params.ReadOnly {
		modeVal = "read-only"
	}
	envMap := map[string]string{
		"AISH_MCP_URL":    params.MCPURL,
		"AISH_MCP_TOKEN":  params.MCPToken,
		"AISH_MODE":       modeVal,
		"AISH_REMOTE_PWD": params.RemoteCWD,
	}
	if params.MCPConfigPath != "" {
		envMap["AISH_MCP_CONFIG"] = params.MCPConfigPath
	}
	if params.WorkspaceDir != "" {
		envMap["AISH_WORKSPACE_DIR"] = params.WorkspaceDir
	}
	if params.RemoteCWD != "" {
		envMap["AISH_REMOTE_CWD"] = params.RemoteCWD
	}

	for k, rawVal := range profile.Env {
		expanded, err := expandTemplateString(rawVal, values)
		if err != nil {
			return ResolvedInvocation{}, err
		}
		envMap[k] = expanded
	}

	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	envList := make([]string, 0, len(keys))
	for _, k := range keys {
		envList = append(envList, k+"="+envMap[k])
	}

	return ResolvedInvocation{
		ProfileName:    profile.Name,
		Command:        cmd,
		Args:           args,
		Env:            envList,
		WorkspaceDir:   params.WorkspaceDir,
		Transport:      profile.Transport,
		ConfigFormat:   profile.effectiveConfigFormat(),
		ConfigPath:     params.MCPConfigPath,
		Sandbox:        profile.EffectiveSandbox(),
		WritableDirs:   resolvedWritableDirs(profile),
		IsContinuation: params.IsContinuation,
	}, nil
}

// resolvedWritableDirs returns the profile's writable_dirs. When the profile omits the field, a built-in
// profile with the same name uses its default list, so existing agents.json files keep working.
func resolvedWritableDirs(p CLIProfile) []string {
	if p.WritableDirs != nil {
		return append([]string(nil), (*p.WritableDirs)...)
	}
	for _, d := range DefaultProfileRegistry().Profiles {
		if d.Name == p.Name && d.WritableDirs != nil {
			return append([]string(nil), (*d.WritableDirs)...)
		}
	}
	return nil
}

// withBuiltinEmptyPromptArgs completes a legacy agents.json profile in memory. When the profile has the name of a
// built-in preset, declares neither empty_prompt_args nor continue_empty_prompt_args, and still uses the preset's
// args and continue_args, it inherits the preset's empty_prompt_args. Otherwise the profile is returned unchanged.
// Files written before empty_prompt_args existed would otherwise keep a dangling prompt flag (such as "-i") when
// an agent is launched without a prompt. The profile is never persisted with the inherited value.
func withBuiltinEmptyPromptArgs(p CLIProfile) CLIProfile {
	if p.EmptyPromptArgs != nil || p.ContinueEmptyPromptArgs != nil {
		return p
	}
	for _, d := range DefaultProfileRegistry().Profiles {
		if d.Name != p.Name {
			continue
		}
		if d.EmptyPromptArgs != nil && slices.Equal(p.Args, d.Args) && slices.Equal(p.ContinueArgs, d.ContinueArgs) {
			p.EmptyPromptArgs = cloneStrSlicePtr(d.EmptyPromptArgs)
		}
		break
	}
	return p
}

// ParseProfilesJSON decodes and validates a ProfileRegistry from JSON bytes.
func ParseProfilesJSON(data []byte) (*ProfileRegistry, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var reg ProfileRegistry
	if err := dec.Decode(&reg); err != nil {
		return nil, fmt.Errorf("%w: decode profiles json: %v", ErrInvalidProfile, err)
	}
	if reg.Version == 0 {
		reg.Version = currentProfilesVersion
	}
	for i := range reg.Profiles {
		reg.Profiles[i].Name = strings.ToLower(strings.TrimSpace(reg.Profiles[i].Name))
		if reg.Profiles[i].Sandbox != "" {
			reg.Profiles[i].Sandbox = SandboxLevel(strings.ToLower(strings.TrimSpace(string(reg.Profiles[i].Sandbox))))
		}
	}
	if reg.Fallback != nil && reg.Fallback.Sandbox != "" {
		reg.Fallback.Sandbox = SandboxLevel(strings.ToLower(strings.TrimSpace(string(reg.Fallback.Sandbox))))
	}
	reg.DefaultAgent = strings.ToLower(strings.TrimSpace(reg.DefaultAgent))
	if err := reg.Validate(); err != nil {
		return nil, err
	}
	return &reg, nil
}

// LoadProfiles reads profiles from path, returning DefaultProfileRegistry when the file does not exist yet.
func LoadProfiles(path string) (*ProfileRegistry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultProfileRegistry(), nil
		}
		return nil, fmt.Errorf("read profiles %q: %w", path, err)
	}
	return ParseProfilesJSON(data)
}

// EnsureProfiles loads profiles from path when present, or atomically writes DefaultProfileRegistry
// to path on first launch so users can freely inspect and edit agents.json.
func EnsureProfiles(path string) (*ProfileRegistry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			reg := DefaultProfileRegistry()
			if saveErr := SaveProfiles(path, reg); saveErr != nil {
				return reg, saveErr
			}
			return reg, nil
		}
		return nil, fmt.Errorf("read profiles %q: %w", path, err)
	}
	return ParseProfilesJSON(data)
}

// SaveProfiles validates and atomically persists reg as formatted JSON at path.
func SaveProfiles(path string, reg *ProfileRegistry) error {
	if reg == nil {
		return fmt.Errorf("%w: nil registry", ErrInvalidProfile)
	}
	if reg.Version == 0 {
		reg.Version = currentProfilesVersion
	}
	if err := reg.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal profiles: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data, 0o600)
}

func placeholderMap(params InvocationParams) map[string]string {
	mode := "read-write"
	if params.ReadOnly {
		mode = "read-only"
	}
	port := ""
	if params.ServerPort > 0 {
		port = strconv.Itoa(params.ServerPort)
	}
	return map[string]string{
		"prompt":      params.Prompt,
		"mcp_url":     params.MCPURL,
		"mcp_token":   params.MCPToken,
		"mcp_config":  params.MCPConfigPath,
		"workspace":   params.WorkspaceDir,
		"aish_bin":    params.AishBinary,
		"server_name": params.ServerName,
		"server_host": params.ServerHost,
		"server_port": port,
		"server_user": params.ServerUser,
		"remote_cwd":  params.RemoteCWD,
		"mode":        mode,
	}
}

func validateTemplateString(tmpl string) error {
	_, err := expandTemplateString(tmpl, nil)
	return err
}

func expandTemplateString(tmpl string, values map[string]string) (string, error) {
	var out strings.Builder
	out.Grow(len(tmpl))

	rem := tmpl
	for {
		openIdx := strings.Index(rem, "{{")
		if openIdx < 0 {
			if strings.Contains(rem, "}}") {
				return "", fmt.Errorf("%w: unmatched closing braces in %q", ErrInvalidPlaceholder, tmpl)
			}
			out.WriteString(rem)
			return out.String(), nil
		}
		if pre := rem[:openIdx]; strings.Contains(pre, "}}") {
			return "", fmt.Errorf("%w: unmatched closing braces in %q", ErrInvalidPlaceholder, tmpl)
		} else {
			out.WriteString(pre)
		}

		afterOpen := rem[openIdx+2:]
		closeIdx := strings.Index(afterOpen, "}}")
		if closeIdx < 0 {
			return "", fmt.Errorf("%w: unclosed placeholder in %q", ErrInvalidPlaceholder, tmpl)
		}
		key := strings.TrimSpace(afterOpen[:closeIdx])
		if _, ok := validPlaceholders[key]; !ok {
			return "", fmt.Errorf("%w: unknown placeholder {{%s}}", ErrInvalidPlaceholder, key)
		}
		if values != nil {
			out.WriteString(values[key])
		}
		rem = afterOpen[closeIdx+2:]
	}
}

func cloneStrSlicePtr(src *[]string) *[]string {
	if src == nil {
		return nil
	}
	cp := append([]string(nil), (*src)...)
	return &cp
}

func cloneStringMap(src map[string]string) map[string]string {
	if src == nil {
		return nil
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func cloneProfile(p CLIProfile) CLIProfile {
	out := p
	if p.Args != nil {
		out.Args = append([]string(nil), p.Args...)
	}
	if p.ContinueArgs != nil {
		out.ContinueArgs = append([]string(nil), p.ContinueArgs...)
	}
	out.EmptyPromptArgs = cloneStrSlicePtr(p.EmptyPromptArgs)
	out.ContinueEmptyPromptArgs = cloneStrSlicePtr(p.ContinueEmptyPromptArgs)
	out.Env = cloneStringMap(p.Env)
	return out
}

// dropEmptyPromptArgs omits any argument containing {{prompt}} when a profile does not declare empty_prompt_args.
func dropEmptyPromptArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if strings.Contains(a, "{{prompt}}") {
			continue
		}
		out = append(out, a)
	}
	return out
}

// Names returns the configured agent names in declaration order.
func (r *ProfileRegistry) Names() []string {
	if r == nil {
		return nil
	}
	out := make([]string, 0, len(r.Profiles))
	for _, p := range r.Profiles {
		out = append(out, p.Name)
	}
	return out
}
