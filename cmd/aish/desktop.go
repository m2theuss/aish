package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/image/draw"

	"github.com/matheusmota/aish/internal/ui"
)

// iconSizes are the standard hicolor theme sizes installed for the launcher icon.
var iconSizes = []int{16, 22, 24, 32, 48, 64, 96, 128, 256, 512}

// commandRunner runs an external command; tests replace it.
type commandRunner func(name string, args ...string) error

func execRunner(name string, args ...string) error {
	path, err := exec.LookPath(name)
	if err != nil {
		return err
	}
	return exec.Command(path, args...).Run()
}

// desktopEntry returns the .desktop file content. Icon names the hicolor icon (without extension), Exec is
// the absolute binary path and StartupWMClass equals the window application id.
func desktopEntry(exe string) string {
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`).Replace(exe) + `"`
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=aish\n" +
		"Comment=SSH client with inline CLI agents\n" +
		"Exec=" + quoted + "\n" +
		"TryExec=" + exe + "\n" +
		"Icon=" + ui.AppID + "\n" +
		"Terminal=false\n" +
		"StartupWMClass=" + ui.AppID + "\n" +
		"Categories=Network;System;TerminalEmulator;\n"
}

// installDesktopTo writes the hicolor icons and the launcher under home and refreshes the caches.
// It returns the files written and the cache commands that ran (or why they were skipped).
func installDesktopTo(home, exe string, logoPNG []byte, run commandRunner) (files []string, notes []string, err error) {
	src, err := png.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		return nil, nil, fmt.Errorf("decode logo: %w", err)
	}
	share := filepath.Join(home, ".local", "share")
	for _, size := range iconSizes {
		dst := image.NewNRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			return files, notes, err
		}
		dir := filepath.Join(share, "icons", "hicolor", fmt.Sprintf("%dx%d", size, size), "apps")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return files, notes, err
		}
		path := filepath.Join(dir, ui.AppID+".png")
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			return files, notes, err
		}
		files = append(files, path)
	}

	appsDir := filepath.Join(share, "applications")
	if err := os.MkdirAll(appsDir, 0o755); err != nil {
		return files, notes, err
	}
	desktop := filepath.Join(appsDir, ui.AppID+".desktop")
	if err := os.WriteFile(desktop, []byte(desktopEntry(exe)), 0o644); err != nil {
		return files, notes, err
	}
	files = append(files, desktop)

	iconRoot := filepath.Join(share, "icons", "hicolor")
	for _, c := range [][]string{
		{"gtk-update-icon-cache", "-f", "-t", iconRoot},
		{"update-desktop-database", appsDir},
		{"xdg-desktop-menu", "forceupdate"},
	} {
		if err := run(c[0], c[1:]...); err != nil {
			notes = append(notes, fmt.Sprintf("%s skipped: %v", c[0], err))
		} else {
			notes = append(notes, c[0]+" ok")
		}
	}
	return files, notes, nil
}

// installDesktop registers the Linux launcher and icons for the current user so the logo appears in
// launchers and task switchers.
func installDesktop() error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("--install-desktop is only available on Linux")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	files, notes, err := installDesktopTo(home, exe, ui.LogoPNG(), execRunner)
	if err != nil {
		return err
	}
	for _, f := range files {
		fmt.Println("installed", f)
	}
	for _, n := range notes {
		fmt.Println(n)
	}
	fmt.Println("If the icon does not update, log out and back in, or restart the shell.")
	return nil
}

// ensureDesktopTo installs or refreshes the user-local desktop launcher and icons only when missing
// or pointing at a different executable path, making startup portable launches idempotent.
func ensureDesktopTo(home, exe string, logoPNG []byte, run commandRunner) (bool, error) {
	if home == "" || exe == "" {
		return false, nil
	}
	share := filepath.Join(home, ".local", "share")
	desktopPath := filepath.Join(share, "applications", ui.AppID+".desktop")
	expectedDesktop := desktopEntry(exe)

	if cur, err := os.ReadFile(desktopPath); err == nil && string(cur) == expectedDesktop {
		allIconsPresent := true
		for _, sz := range []int{16, 256} {
			p := filepath.Join(share, "icons", "hicolor", fmt.Sprintf("%dx%d", sz, sz), "apps", ui.AppID+".png")
			if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
				allIconsPresent = false
				break
			}
		}
		if allIconsPresent {
			return false, nil
		}
	}

	if _, _, err := installDesktopTo(home, exe, logoPNG, run); err != nil {
		return false, err
	}
	return true, nil
}

// ensureDesktopInstalled registers the portable Linux launcher quietly if missing or stale.
func ensureDesktopInstalled() {
	if runtime.GOOS != "linux" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	_, _ = ensureDesktopTo(home, exe, ui.LogoPNG(), execRunner)
}
