package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Level controls the OS process isolation applied when spawning a local AI CLI.
type Level string

const (
	LevelStrict   Level = "strict"
	LevelStandard Level = "standard"
	LevelOff      Level = "off"
)

// ErrInvalidLevel is returned when a sandbox level string is not strict, standard, or off.
var ErrInvalidLevel = errors.New("sandbox: invalid level")

// Effective resolves empty levels to LevelStrict.
func (l Level) Effective() Level {
	if strings.TrimSpace(string(l)) == "" {
		return LevelStrict
	}
	return Level(strings.ToLower(strings.TrimSpace(string(l))))
}

// ParseLevel validates and normalizes raw into a Level (empty defaults to LevelStrict).
func ParseLevel(raw string) (Level, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	switch Level(trimmed) {
	case "":
		return LevelStrict, nil
	case LevelStrict, LevelStandard, LevelOff:
		return Level(trimmed), nil
	default:
		return "", fmt.Errorf("%w %q (must be %q, %q, or %q)", ErrInvalidLevel, raw, LevelStrict, LevelStandard, LevelOff)
	}
}

// Spec describes the target agent command, workspace, and isolation parameters.
type Spec struct {
	Level        Level
	ProfileName  string
	Command      string
	Args         []string
	Dir          string
	Env          []string
	WritableDirs []string
	HiddenPaths  []string
	Home         string
	ConfigDir    string
}

// Plan holds the transformed command/arguments, warnings to surface in the tab,
// optional OS process attributes (for example a Windows restricted token),
// an optional PostStart PID hook, and an optional Close callback to release OS handles.
type Plan struct {
	Command     string
	Args        []string
	Env         []string
	Warnings    []string
	SysProcAttr *syscall.SysProcAttr
	PostStart   func(pid int)
	Close       func() error
}

// Build constructs the OS-specific execution Plan for spec.
func Build(spec Spec) (Plan, error) {
	lvl, err := ParseLevel(string(spec.Level))
	if err != nil {
		return Plan{}, err
	}
	if strings.TrimSpace(spec.Command) == "" {
		return Plan{}, errors.New("sandbox: command cannot be empty")
	}
	spec.Level = lvl
	if strings.TrimSpace(spec.Home) == "" {
		if h, herr := os.UserHomeDir(); herr == nil {
			spec.Home = h
		}
	}
	if strings.TrimSpace(spec.ConfigDir) == "" && spec.Home != "" {
		if cfgBase, cerr := os.UserConfigDir(); cerr == nil {
			spec.ConfigDir = filepath.Join(cfgBase, "aish")
		} else {
			spec.ConfigDir = filepath.Join(spec.Home, ".config", "aish")
		}
	}
	if lvl == LevelOff {
		return Plan{
			Command:  spec.Command,
			Args:     append([]string(nil), spec.Args...),
			Env:      append([]string(nil), spec.Env...),
			Warnings: []string{"sandbox off: local agent runs without OS process isolation"},
		}, nil
	}
	var warnings []string
	spec.WritableDirs, warnings = prepareWritableDirs(spec.Home, spec.WritableDirs)
	plan, err := buildOSPlan(spec)
	plan.Warnings = append(warnings, plan.Warnings...)
	return plan, err
}

// prepareWritableDirs resolves the profile's writable directories: "~/" and relative paths are
// taken from home, absolute paths are kept. Each directory is created if missing, so the sandbox
// can bind it; a directory that cannot be created is reported as a warning and left out.
func prepareWritableDirs(home string, dirs []string) ([]string, []string) {
	var out, warnings []string
	for _, d := range dirs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if d == "~" || strings.HasPrefix(d, "~/") {
			if home == "" {
				warnings = append(warnings, "writable dir "+d+" skipped: home directory unknown")
				continue
			}
			d = filepath.Join(home, d[1:])
		} else if !filepath.IsAbs(d) {
			if home == "" {
				warnings = append(warnings, "writable dir "+d+" skipped: home directory unknown")
				continue
			}
			d = filepath.Join(home, d)
		}
		d = filepath.Clean(d)
		if err := os.MkdirAll(d, 0o700); err != nil {
			warnings = append(warnings, "writable dir "+d+" skipped: "+err.Error())
			continue
		}
		out = append(out, d)
	}
	return out, warnings
}

func defaultHiddenPaths(spec Spec) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if _, ok := seen[clean]; ok {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	if spec.Home != "" {
		add(filepath.Join(spec.Home, ".ssh"))
		add(filepath.Join(spec.Home, ".config", "aish"))
	}
	if spec.ConfigDir != "" {
		add(spec.ConfigDir)
	}
	for _, p := range spec.HiddenPaths {
		add(p)
	}
	return out
}
