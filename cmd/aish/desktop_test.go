//go:build linux

package main

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matheusmota/aish/internal/ui"
)

func TestInstallDesktopWritesIconsDesktopFileAndRefreshesCaches(t *testing.T) {
	home := t.TempDir()
	exe := filepath.Join(home, "my apps", "aish")
	var ran []string
	run := func(name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		if name == "xdg-desktop-menu" {
			return errors.New("not installed")
		}
		return nil
	}
	files, notes, err := installDesktopTo(home, exe, ui.LogoPNG(), run)
	if err != nil {
		t.Fatal(err)
	}

	for _, size := range iconSizes {
		p := filepath.Join(home, ".local", "share", "icons", "hicolor", sizeDir(size), "apps", "aish.png")
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("missing icon %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil || img.Bounds().Dx() != size || img.Bounds().Dy() != size {
			t.Fatalf("icon %s: %v bounds %v", p, err, img.Bounds())
		}
	}
	if len(files) != len(iconSizes)+1 {
		t.Fatalf("files written: %d", len(files))
	}

	b, err := os.ReadFile(filepath.Join(home, ".local", "share", "applications", "aish.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	d := string(b)
	for _, want := range []string{"Icon=aish\n", `Exec="` + exe + `"` + "\n", "StartupWMClass=" + ui.AppID + "\n", "Type=Application\n"} {
		if !strings.Contains(d, want) {
			t.Errorf("desktop file missing %q:\n%s", want, d)
		}
	}
	if ui.AppID != "aish" {
		t.Fatal("window app id must match the icon name and StartupWMClass")
	}

	joined := strings.Join(ran, "\n")
	if !strings.Contains(joined, "gtk-update-icon-cache -f -t "+filepath.Join(home, ".local", "share", "icons", "hicolor")) ||
		!strings.Contains(joined, "update-desktop-database "+filepath.Join(home, ".local", "share", "applications")) {
		t.Errorf("caches not refreshed: %v", ran)
	}
	if len(notes) != 3 || !strings.Contains(notes[2], "skipped") {
		t.Errorf("a missing cache tool must be reported, not fatal: %v", notes)
	}
}

func sizeDir(n int) string {
	return strings.Join([]string{itoa(n), itoa(n)}, "x")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}
