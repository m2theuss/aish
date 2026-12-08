package sandbox

import (
	"path/filepath"
	"strings"
)

// WinJobLimitKillOnJobClose and related constants mirror Win32 JOBOBJECT_* flags
// so pure policy builders can be unit-tested on every OS without importing x/sys/windows.
const (
	WinJobLimitActiveProcess  uint32 = 0x00000008
	WinJobLimitKillOnJobClose uint32 = 0x00002000
	WinJobLimitDieOnUnhandled uint32 = 0x00000400

	WinJobUILimitDesktop          uint32 = 0x00000040
	WinJobUILimitDisplaySettings  uint32 = 0x00000010
	WinJobUILimitExitWindows      uint32 = 0x00000080
	WinJobUILimitGlobalAtoms      uint32 = 0x00000020
	WinJobUILimitSystemParameters uint32 = 0x00000008
)

// WindowsPolicy describes the pure, OS-agnostic isolation parameters calculated for Windows.
type WindowsPolicy struct {
	JobLimitFlags      uint32
	ActiveProcessLimit uint32
	UIRestrictions     uint32
	UseLowIntegrity    bool
	DeniedPaths        []string
	LowWritableDirs    []string
}

// buildWindowsPolicy computes the Windows Job Object limits, denied sensitive directories,
// and Low Integrity writable directories purely from spec.
func buildWindowsPolicy(spec Spec) WindowsPolicy {
	lvl := spec.Level.Effective()
	if lvl == LevelOff {
		return WindowsPolicy{}
	}

	activeLimit := uint32(64)
	uiLimits := WinJobUILimitDesktop |
		WinJobUILimitDisplaySettings |
		WinJobUILimitExitWindows |
		WinJobUILimitGlobalAtoms |
		WinJobUILimitSystemParameters

	if lvl == LevelStandard {
		activeLimit = 128
	}

	var denied []string
	seenDenied := make(map[string]struct{})
	addDenied := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if _, dup := seenDenied[key]; dup {
			return
		}
		seenDenied[key] = struct{}{}
		denied = append(denied, clean)
	}
	if spec.Home != "" {
		addDenied(filepath.Join(spec.Home, ".ssh"))
	}
	if spec.ConfigDir != "" {
		addDenied(spec.ConfigDir)
	}
	for _, h := range spec.HiddenPaths {
		addDenied(h)
	}

	var writable []string
	seenWritable := make(map[string]struct{})
	addWritable := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if _, isDenied := seenDenied[key]; isDenied {
			return
		}
		if _, dup := seenWritable[key]; dup {
			return
		}
		seenWritable[key] = struct{}{}
		writable = append(writable, clean)
	}
	addWritable(spec.Dir)
	// Agent runtime state dirs (~/.claude, ~/.gemini, ...) must be writable at every level,
	// otherwise the agent cannot create its own jobs/transcripts (EPERM).
	for _, d := range PresetWritableDirs(spec.ProfileName, spec.Home) {
		addWritable(d)
	}
	for _, d := range spec.WritableDirs {
		addWritable(d)
	}

	return WindowsPolicy{
		JobLimitFlags:      WinJobLimitKillOnJobClose | WinJobLimitActiveProcess | WinJobLimitDieOnUnhandled,
		ActiveProcessLimit: activeLimit,
		UIRestrictions:     uiLimits,
		UseLowIntegrity:    lvl == LevelStrict,
		DeniedPaths:        denied,
		LowWritableDirs:    writable,
	}
}
