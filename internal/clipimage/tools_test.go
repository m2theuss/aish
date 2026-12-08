//go:build linux

package clipimage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTool installs a script named name in a private PATH. FAKE_TYPES lists the clipboard types and FAKE_FILE is
// printed for any image request.
func fakeTool(t *testing.T, dir, name, types, file string, failList bool) {
	t.Helper()
	script := "#!/bin/sh\n"
	if name == "wl-paste" {
		script += "case \"$1\" in --list-types) "
	} else {
		script += "case \"$*\" in *TARGETS*) "
	}
	if failList {
		script += "echo 'Nothing is copied' >&2; exit 1 ;;\n"
	} else {
		script += "printf '%s' '" + types + "'; exit 0 ;;\n"
	}
	script += "*) cat '" + file + "' ;; esac\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func withPath(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir+":/usr/bin:/bin")
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLinuxReaderReadsPNGWithXclipOnX11(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	file := writeFile(t, dir, "shot.png", tinyPNG)
	fakeTool(t, dir, "xclip", "TARGETS\nimage/png\n", file, false)
	withPath(t, dir)
	img, err := toolReader{}.Image(context.Background())
	if err != nil || img.Format != PNG || string(img.Data) != string(tinyPNG) {
		t.Fatalf("got %+v, %v", img, err)
	}
}

func TestLinuxReaderReadsJPEGWithWlPasteOnWayland(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	file := writeFile(t, dir, "shot.jpg", tinyJPEG)
	fakeTool(t, dir, "wl-paste", "image/jpeg\n", file, false)
	withPath(t, dir)
	img, err := toolReader{}.Image(context.Background())
	if err != nil || img.Format != JPEG {
		t.Fatalf("got %+v, %v", img, err)
	}
}

func TestLinuxReaderPrefersPNGOverJPEG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	file := writeFile(t, dir, "shot.png", tinyPNG)
	fakeTool(t, dir, "wl-paste", "image/jpeg\nimage/png\n", file, false)
	withPath(t, dir)
	if img, err := (toolReader{}).Image(context.Background()); err != nil || img.Format != PNG {
		t.Fatalf("got %+v, %v", img, err)
	}
}

func TestLinuxReaderFallsBackToTheOtherToolWhenTheSessionToolIsMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "wayland-0") // would prefer wl-paste, which is not installed
	file := writeFile(t, dir, "shot.png", tinyPNG)
	fakeTool(t, dir, "xclip", "image/png\n", file, false)
	withPath(t, dir)
	if img, err := (toolReader{}).Image(context.Background()); err != nil || img.Format != PNG {
		t.Fatalf("got %+v, %v", img, err)
	}
}

func TestLinuxReaderReportsMissingTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := (toolReader{}).Image(context.Background()); !errors.Is(err, ErrNoTool) {
		t.Fatalf("got %v", err)
	}
}

func TestLinuxReaderTextWinsOverImage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "")
	file := writeFile(t, dir, "shot.png", tinyPNG)
	fakeTool(t, dir, "xclip", "TARGETS\nUTF8_STRING\nimage/png\n", file, false)
	withPath(t, dir)
	if _, err := (toolReader{}).Image(context.Background()); !errors.Is(err, ErrHasText) {
		t.Fatalf("text and image together: %v", err)
	}
}

func TestLinuxReaderNoImageCases(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "")
	file := writeFile(t, dir, "x", []byte("x"))
	// only text on the clipboard
	fakeTool(t, dir, "xclip", "TARGETS\nUTF8_STRING\n", file, false)
	withPath(t, dir)
	if _, err := (toolReader{}).Image(context.Background()); !errors.Is(err, ErrNoImage) {
		t.Fatalf("text only: %v", err)
	}
	// empty clipboard: the listing fails
	fakeTool(t, dir, "xclip", "", file, true)
	if _, err := (toolReader{}).Image(context.Background()); !errors.Is(err, ErrNoImage) {
		t.Fatalf("empty clipboard: %v", err)
	}
}

func TestLinuxReaderRefusesOtherImageFormats(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "")
	file := writeFile(t, dir, "x.gif", []byte("GIF89a"))
	fakeTool(t, dir, "xclip", "image/gif\nimage/webp\n", file, false)
	withPath(t, dir)
	if _, err := (toolReader{}).Image(context.Background()); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("gif only: %v", err)
	}
	// declared PNG whose bytes are something else is refused too
	fakeTool(t, dir, "xclip", "image/png\n", file, false)
	if _, err := (toolReader{}).Image(context.Background()); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("lying type: %v", err)
	}
}

func TestLinuxReaderReportsTheRealSizeOfAnOversizedImage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "")
	big := append(append([]byte{}, pngSig...), make([]byte, 7<<20)...)
	file := writeFile(t, dir, "big.png", big)
	fakeTool(t, dir, "xclip", "image/png\n", file, false)
	withPath(t, dir)
	var tl *TooLargeError
	_, err := toolReader{}.Image(context.Background())
	if !errors.As(err, &tl) || tl.Size != int64(len(big)) || tl.Limit != MaxBytes {
		t.Fatalf("got %v", err)
	}
}

func TestToolOrderFollowsTheSession(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if o := toolOrder(); o[0].name != "xclip" {
		t.Fatalf("x11 first tool %s", o[0].name)
	}
	t.Setenv("XDG_SESSION_TYPE", "Wayland")
	if o := toolOrder(); o[0].name != "wl-paste" {
		t.Fatalf("wayland first tool %s", o[0].name)
	}
	if !strings.Contains("wl-paste xclip", toolOrder()[1].name) {
		t.Fatal("both tools are tried")
	}
}
