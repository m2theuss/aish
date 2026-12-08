//go:build linux

package sandbox

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

func buildOSPlan(spec Spec) (Plan, error) {
	bwrapPath, err := exec.LookPath("bwrap")
	if err != nil {
		return Plan{
			Command: spec.Command,
			Args:    append([]string(nil), spec.Args...),
			Env:     append([]string(nil), spec.Env...),
			Warnings: []string{
				"sandbox degraded: bubblewrap (bwrap) not found on PATH; running agent without filesystem isolation",
			},
		}, nil
	}

	if reason := probeBwrapUserns(bwrapPath); reason != "" {
		return Plan{
			Command: spec.Command,
			Args:    append([]string(nil), spec.Args...),
			Env:     append([]string(nil), spec.Env...),
			Warnings: []string{
				"sandbox degraded: bubblewrap unavailable (" + reason + "); running agent without filesystem isolation",
			},
		}, nil
	}

	exists := func(p string) bool {
		fi, statErr := os.Stat(p)
		if statErr != nil {
			return false
		}
		// tmpfs mounts require a directory; regular files (like ~/.claude.json) can still be --bind mounted.
		_ = fi
		return true
	}

	// Ensure tmpfs is only requested on directories so bwrap never fails on a regular file.
	args := bwrapArgsWithStat(spec, os.Stat)
	_ = exists

	return Plan{
		Command: bwrapPath,
		Args:    args,
		Env:     append([]string(nil), spec.Env...),
	}, nil
}

func bwrapArgsWithStat(spec Spec, statFn func(string) (os.FileInfo, error)) []string {
	// Wrap bwrapArgs by distinguishing existing paths and ensuring hidden paths covered by --tmpfs are directories.
	var filteredHidden []string
	for _, h := range defaultHiddenPaths(spec) {
		if fi, err := statFn(h); err == nil && fi.IsDir() {
			filteredHidden = append(filteredHidden, h)
		}
	}
	specCopy := spec
	specCopy.HiddenPaths = filteredHidden
	return bwrapArgs(specCopy, func(p string) bool {
		fi, err := statFn(p)
		if err != nil {
			return false
		}
		// Hidden paths must be directories for --tmpfs; writable binds work for both files and dirs.
		for _, h := range defaultHiddenPaths(spec) {
			if p == h {
				return fi.IsDir()
			}
		}
		return true
	})
}

func probeBwrapUserns(bwrapPath string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	// Probe minimal ro-bind + userns functionality.
	trueBin, err := exec.LookPath("true")
	if err != nil {
		trueBin = "/bin/true"
	}
	cmd := exec.CommandContext(ctx, bwrapPath, "--ro-bind", "/", "/", "--", trueBin)
	out, runErr := cmd.CombinedOutput()
	if runErr == nil {
		return ""
	}
	msg := strings.TrimSpace(string(out))
	if msg == "" {
		msg = runErr.Error()
	}
	if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
		msg = strings.TrimSpace(msg[:idx])
	}
	return msg
}
