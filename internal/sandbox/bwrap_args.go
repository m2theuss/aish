package sandbox

import (
	"path/filepath"
	"strings"
)

// PresetWritableDirs returns the minimum agent-specific state directories under home
// that well-known CLI presets need to write (session tokens, conversation state, or caches).
func PresetWritableDirs(profileName, home string) []string {
	home = strings.TrimSpace(home)
	if home == "" {
		return nil
	}
	join := func(parts ...string) string {
		all := append([]string{home}, parts...)
		return filepath.Join(all...)
	}
	switch strings.ToLower(strings.TrimSpace(profileName)) {
	case "claude":
		return []string{
			join(".claude"),
			join(".claude.json"),
		}
	case "gemini":
		return []string{
			join(".gemini"),
		}
	case "agy":
		return []string{
			join(".gemini"),
			join(".config", "antigravity"),
		}
	case "codex":
		return []string{
			join(".codex"),
		}
	case "opencode":
		return []string{
			join(".config", "opencode"),
			join(".local", "share", "opencode"),
			join(".cache", "opencode"),
		}
	default:
		return nil
	}
}

// bwrapArgs builds the bubblewrap argument vector purely (without touching os.Stat or exec)
// using pathExists to test whether optional bind/tmpfs targets exist on disk.
//
// Both strict and standard mount / read-only, /tmp as tmpfs, bind the tab workspace RW,
// bind existing WritableDirs RW (for example preset state dirs), and cover existing
// sensitive paths (~/.ssh, ~/.config/aish, ConfigDir) with an empty tmpfs last so they
// can never be exposed by a parent writable bind.
//
// strict additionally unshares PID and IPC namespaces (--unshare-pid --unshare-ipc);
// standard omits those namespace unshares while keeping network and read-only home access.
func bwrapArgs(spec Spec, pathExists func(string) bool) []string {
	if pathExists == nil {
		pathExists = func(string) bool { return false }
	}
	toLinux := filepath.ToSlash

	args := []string{
		"--ro-bind", "/", "/",
		"--dev", "/dev",
		"--proc", "/proc",
		"--tmpfs", "/tmp",
	}

	bound := map[string]struct{}{
		"/":    {},
		"/dev": {},
		"/proc": {},
		"/tmp": {},
	}
	addBind := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := toLinux(filepath.Clean(p))
		if _, dup := bound[clean]; dup {
			return
		}
		if !pathExists(p) {
			return
		}
		bound[clean] = struct{}{}
		args = append(args, "--bind", clean, clean)
	}

	if ws := strings.TrimSpace(spec.Dir); ws != "" {
		cleanWS := toLinux(filepath.Clean(ws))
		bound[cleanWS] = struct{}{}
		args = append(args, "--bind", cleanWS, cleanWS)
	}

	if spec.Level.Effective() == LevelStandard {
		for _, d := range PresetWritableDirs(spec.ProfileName, spec.Home) {
			addBind(d)
		}
	}
	for _, d := range spec.WritableDirs {
		addBind(d)
	}

	// Sensitive paths are masked AFTER writable binds so e.g. ~/.config/aish stays hidden.
	hidden := defaultHiddenPaths(spec)
	masked := make(map[string]struct{}, len(hidden))
	for _, h := range hidden {
		cleanH := toLinux(filepath.Clean(h))
		if _, dup := masked[cleanH]; dup {
			continue
		}
		if !pathExists(h) {
			continue
		}
		masked[cleanH] = struct{}{}
		args = append(args, "--tmpfs", cleanH)
	}

	args = append(args, "--die-with-parent")
	if spec.Level.Effective() == LevelStrict {
		args = append(args, "--unshare-pid", "--unshare-ipc")
	}
	if ws := strings.TrimSpace(spec.Dir); ws != "" {
		args = append(args, "--chdir", toLinux(filepath.Clean(ws)))
	}

	args = append(args, "--", spec.Command)
	args = append(args, spec.Args...)
	return args
}
