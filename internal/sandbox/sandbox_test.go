package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseLevelAndEffectiveDefaultsToStrict(t *testing.T) {
	if got := Level("").Effective(); got != LevelStrict {
		t.Fatalf("empty Level.Effective() = %q, want %q", got, LevelStrict)
	}
	for raw, want := range map[string]Level{
		"":           LevelStrict,
		"  ":         LevelStrict,
		"strict":     LevelStrict,
		"STRICT":     LevelStrict,
		"standard":   LevelStandard,
		" Standard ": LevelStandard,
		"off":        LevelOff,
		"OFF":        LevelOff,
	} {
		got, err := ParseLevel(raw)
		if err != nil || got != want {
			t.Fatalf("ParseLevel(%q) = (%q, %v), want (%q, nil)", raw, got, err, want)
		}
	}
	if _, err := ParseLevel("paranoid"); !errors.Is(err, ErrInvalidLevel) {
		t.Fatalf("ParseLevel(paranoid) err = %v, want ErrInvalidLevel", err)
	}
}

func TestBuildOffReturnsPassthroughWithWarning(t *testing.T) {
	plan, err := Build(Spec{
		Level:   LevelOff,
		Command: "/usr/bin/claude",
		Args:    []string{"-i", "hello"},
		Dir:     "/tmp/ws",
		Env:     []string{"AISH_MCP_URL=http://127.0.0.1:9999/mcp"},
	})
	if err != nil {
		t.Fatalf("Build(off) error: %v", err)
	}
	if plan.Command != "/usr/bin/claude" || !slices.Equal(plan.Args, []string{"-i", "hello"}) {
		t.Fatalf("unexpected off plan command/args: %q %v", plan.Command, plan.Args)
	}
	if len(plan.Warnings) == 0 || !strings.Contains(strings.ToLower(plan.Warnings[0]), "off") {
		t.Fatalf("expected sandbox off warning, got %v", plan.Warnings)
	}
}

func TestBwrapArgsStrictVsStandardMissingPathsAndDoubleDashOrder(t *testing.T) {
	home := "/home/ops"
	ws := "/tmp/aish-tab-1"
	sshDir := filepath.Join(home, ".ssh")
	aishCfg := filepath.Join(home, ".config", "aish")
	claudeDir := filepath.Join(home, ".claude")

	existing := map[string]bool{
		filepath.ToSlash(filepath.Clean(sshDir)):    true,
		filepath.ToSlash(filepath.Clean(claudeDir)): true,
		// aishCfg intentionally absent: bwrapArgs must NOT emit --tmpfs for missing paths
	}
	existsFn := func(p string) bool {
		return existing[filepath.ToSlash(filepath.Clean(p))]
	}

	strictArgs := bwrapArgs(Spec{
		Level:       LevelStrict,
		ProfileName: "claude",
		Command:     "/usr/local/bin/claude",
		Args:        []string{"--mcp-config", "mcp.json", "check logs"},
		Dir:         ws,
		Home:        home,
		ConfigDir:   aishCfg,
	}, existsFn)

	assertPair := func(args []string, flag, val string) {
		t.Helper()
		for i := 0; i+1 < len(args); i++ {
			if args[i] == flag && args[i+1] == val {
				return
			}
		}
		t.Fatalf("expected %s %s in args: %v", flag, val, args)
	}
	assertTriple := func(args []string, flag, a, b string) {
		t.Helper()
		for i := 0; i+2 < len(args); i++ {
			if args[i] == flag && args[i+1] == a && args[i+2] == b {
				return
			}
		}
		t.Fatalf("expected %s %s %s in args: %v", flag, a, b, args)
	}

	assertTriple(strictArgs, "--ro-bind", "/", "/")
	assertPair(strictArgs, "--tmpfs", "/tmp")
	assertTriple(strictArgs, "--bind", "/tmp/aish-tab-1", "/tmp/aish-tab-1")
	assertPair(strictArgs, "--tmpfs", "/home/ops/.ssh")
	assertPair(strictArgs, "--chdir", "/tmp/aish-tab-1")

	if !slices.Contains(strictArgs, "--die-with-parent") {
		t.Fatalf("strict missing --die-with-parent: %v", strictArgs)
	}
	if !slices.Contains(strictArgs, "--unshare-pid") || !slices.Contains(strictArgs, "--unshare-ipc") {
		t.Fatalf("strict must unshare pid and ipc: %v", strictArgs)
	}
	// Missing ~/.config/aish must NOT appear as --tmpfs target.
	for i := 0; i+1 < len(strictArgs); i++ {
		if strictArgs[i] == "--tmpfs" && strings.Contains(strictArgs[i+1], "aish") {
			t.Fatalf("missing path must not receive --tmpfs: %v", strictArgs)
		}
		if strictArgs[i] == "--bind" && strings.Contains(strictArgs[i+1], ".claude") {
			t.Fatalf("strict mode must restrict writes to workspace and /tmp only, found bind: %v", strictArgs)
		}
	}

	// Verify `--` strictly precedes target command and all target args.
	sepIdx := slices.Index(strictArgs, "--")
	if sepIdx < 0 {
		t.Fatalf("missing -- separator in bwrapArgs: %v", strictArgs)
	}
	wantTail := []string{"/usr/local/bin/claude", "--mcp-config", "mcp.json", "check logs"}
	if !slices.Equal(strictArgs[sepIdx+1:], wantTail) {
		t.Fatalf("tail after -- = %v, want %v", strictArgs[sepIdx+1:], wantTail)
	}

	// Standard level: omits --unshare-pid/--unshare-ipc, mounts existing preset state dir (~/.claude),
	// and keeps existing sensitive paths (~/.ssh and ~/.config/aish when present) hidden AFTER binds.
	existing[filepath.ToSlash(filepath.Clean(aishCfg))] = true
	stdArgs := bwrapArgs(Spec{
		Level:       LevelStandard,
		ProfileName: "claude",
		Command:     "/usr/local/bin/claude",
		Args:        []string{"hi"},
		Dir:         ws,
		Home:        home,
		ConfigDir:   aishCfg,
	}, existsFn)

	if slices.Contains(stdArgs, "--unshare-pid") || slices.Contains(stdArgs, "--unshare-ipc") {
		t.Fatalf("standard mode must omit --unshare-pid/--unshare-ipc: %v", stdArgs)
	}
	assertTriple(stdArgs, "--bind", "/home/ops/.claude", "/home/ops/.claude")
	assertPair(stdArgs, "--tmpfs", "/home/ops/.ssh")
	assertPair(stdArgs, "--tmpfs", "/home/ops/.config/aish")
}

func TestPresetWritableDirsCoversAllBuiltInPresets(t *testing.T) {
	for _, preset := range []string{"claude", "gemini", "codex", "opencode", "agy"} {
		dirs := PresetWritableDirs(preset, "/home/ops")
		if len(dirs) == 0 {
			t.Fatalf("expected non-empty PresetWritableDirs for preset %q", preset)
		}
	}
	agyDirs := PresetWritableDirs("agy", "/home/ops")
	wantAgy := []string{filepath.Join("/home/ops", ".gemini"), filepath.Join("/home/ops", ".config", "antigravity")}
	if !slices.Equal(agyDirs, wantAgy) {
		t.Fatalf("agy preset dirs = %v, want %v", agyDirs, wantAgy)
	}
	if dirs := PresetWritableDirs("unknown-custom", "/home/ops"); len(dirs) != 0 {
		t.Fatalf("expected nil PresetWritableDirs for unknown preset, got %v", dirs)
	}
}

func TestWindowsPolicyBuilderStrictAndStandard(t *testing.T) {
	home := filepath.Join("C:", "Users", "ops")
	cfgDir := filepath.Join(home, "AppData", "Roaming", "aish")
	ws := filepath.Join("C:", "Temp", "aish-tab-99")

	strictPol := buildWindowsPolicy(Spec{
		Level:       LevelStrict,
		ProfileName: "claude",
		Command:     "claude.exe",
		Dir:         ws,
		Home:        home,
		ConfigDir:   cfgDir,
	})
	if strictPol.JobLimitFlags&WinJobLimitKillOnJobClose == 0 || strictPol.JobLimitFlags&WinJobLimitActiveProcess == 0 {
		t.Fatalf("strict WindowsPolicy missing required job flags: %#x", strictPol.JobLimitFlags)
	}
	if strictPol.ActiveProcessLimit == 0 {
		t.Fatalf("strict WindowsPolicy ActiveProcessLimit must be > 0")
	}
	if !strictPol.UseLowIntegrity {
		t.Fatalf("strict WindowsPolicy must enable UseLowIntegrity")
	}
	wantSSH := filepath.Clean(filepath.Join(home, ".ssh"))
	wantCfg := filepath.Clean(cfgDir)
	if !slices.Contains(strictPol.DeniedPaths, wantSSH) || !slices.Contains(strictPol.DeniedPaths, wantCfg) {
		t.Fatalf("strict DeniedPaths = %v, want %q and %q", strictPol.DeniedPaths, wantSSH, wantCfg)
	}
	wantStrict := append([]string{filepath.Clean(ws)}, PresetWritableDirs("claude", home)...)
	if !slices.Equal(strictPol.LowWritableDirs, wantStrict) {
		t.Fatalf("strict LowWritableDirs = %v, want workspace + agent runtime dirs %v", strictPol.LowWritableDirs, wantStrict)
	}
	for _, d := range strictPol.LowWritableDirs {
		if d == wantSSH {
			t.Fatalf("~/.ssh must never be writable: %v", strictPol.LowWritableDirs)
		}
	}

	stdPol := buildWindowsPolicy(Spec{
		Level:       LevelStandard,
		ProfileName: "claude",
		Command:     "claude.exe",
		Dir:         ws,
		Home:        home,
		ConfigDir:   cfgDir,
	})
	if stdPol.UseLowIntegrity {
		t.Fatalf("standard WindowsPolicy should not force UseLowIntegrity when full home state access is needed")
	}
	if stdPol.ActiveProcessLimit <= strictPol.ActiveProcessLimit {
		t.Fatalf("expected standard ActiveProcessLimit (%d) > strict (%d)", stdPol.ActiveProcessLimit, strictPol.ActiveProcessLimit)
	}
}

func TestPrepareWritableDirsResolvesAndCreatesDeclaredDirs(t *testing.T) {
	home := t.TempDir()
	abs := filepath.Join(t.TempDir(), "abs-state")
	dirs, warnings := prepareWritableDirs(home, []string{" .config/myagent ", "~/.local/state/x", abs, ""})
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	want := []string{
		filepath.Join(home, ".config", "myagent"),
		filepath.Join(home, ".local", "state", "x"),
		filepath.Clean(abs),
	}
	if !slices.Equal(dirs, want) {
		t.Fatalf("prepareWritableDirs = %v, want %v", dirs, want)
	}
	for _, d := range want {
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			t.Fatalf("expected directory %s to be created: %v", d, err)
		}
	}
	args := bwrapArgs(Spec{Dir: filepath.Join(home, "ws"), Home: home, WritableDirs: dirs}, func(string) bool { return true })
	for _, d := range want[:2] {
		ld := filepath.ToSlash(d) // bwrapArgs emits Linux-style paths
		if i := slices.Index(args, ld); i < 1 || args[i-1] != "--bind" {
			t.Fatalf("expected --bind %s in args: %v", ld, args)
		}
	}
}

func TestPrepareWritableDirsWithoutHomeSkipsRelativePaths(t *testing.T) {
	dirs, warnings := prepareWritableDirs("", []string{".config/myagent"})
	if len(dirs) != 0 || len(warnings) != 1 {
		t.Fatalf("dirs=%v warnings=%v, want none and one warning", dirs, warnings)
	}
}
