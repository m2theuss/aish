//go:build !linux && !windows

package sandbox

import "runtime"

func buildOSPlan(spec Spec) (Plan, error) {
	return Plan{
		Command: spec.Command,
		Args:    append([]string(nil), spec.Args...),
		Env:     append([]string(nil), spec.Env...),
		Warnings: []string{
			"sandbox unavailable on " + runtime.GOOS + ": running agent without OS isolation",
		},
	}, nil
}
