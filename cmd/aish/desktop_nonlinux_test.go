//go:build !linux

package main

import (
	"strings"
	"testing"
)

func TestInstallDesktopRejectsNonLinux(t *testing.T) {
	err := installDesktop()
	if err == nil || !strings.Contains(err.Error(), "only available on Linux") {
		t.Fatalf("expected Linux-only error, got %v", err)
	}
}
