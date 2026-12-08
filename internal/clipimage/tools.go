package clipimage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
)

// toolReader reads the clipboard through wl-paste (Wayland) or xclip (X11). It is plain code with no build tag so
// that it can be tested everywhere; Default only uses it on Linux.
type toolReader struct{}

type clipTool struct {
	name  string
	types func() []string            // arguments that list the clipboard types
	get   func(mime string) []string // arguments that print one type
	parse func(out []byte) []string  // type names from the listing output
}

var (
	wlPaste = clipTool{
		name:  "wl-paste",
		types: func() []string { return []string{"--list-types"} },
		get:   func(m string) []string { return []string{"--no-newline", "--type", m} },
		parse: splitLines,
	}
	xclip = clipTool{
		name:  "xclip",
		types: func() []string { return []string{"-selection", "clipboard", "-t", "TARGETS", "-o"} },
		get:   func(m string) []string { return []string{"-selection", "clipboard", "-t", m, "-o"} },
		parse: splitLines,
	}
)

func splitLines(out []byte) []string {
	var res []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			res = append(res, l)
		}
	}
	return res
}

// toolOrder puts the tool of the running session first: Wayland sessions try wl-paste, the others xclip.
func toolOrder() []clipTool {
	if os.Getenv("WAYLAND_DISPLAY") != "" || strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") {
		return []clipTool{wlPaste, xclip}
	}
	return []clipTool{xclip, wlPaste}
}

var textTypes = map[string]bool{"text/plain": true, "text/plain;charset=utf-8": true, "utf8_string": true, "string": true, "text": true}

func isText(t string) bool { return textTypes[strings.ToLower(t)] }

// pickImageType chooses what to read: PNG first, then JPEG; a clipboard with only other image types is unsupported.
func pickImageType(types []string) (mime string, anyImage bool) {
	var jpeg string
	for _, t := range types {
		lt := strings.ToLower(t)
		switch {
		case lt == "image/png":
			return t, true
		case lt == "image/jpeg" || lt == "image/jpg":
			jpeg = t
			anyImage = true
		case strings.HasPrefix(lt, "image/"):
			anyImage = true
		}
	}
	return jpeg, anyImage
}

// Image implements Reader.
func (toolReader) Image(ctx context.Context) (Image, error) {
	var lastErr error
	found := false
	for _, tool := range toolOrder() {
		path, err := exec.LookPath(tool.name)
		if err != nil {
			continue
		}
		found = true
		img, err := tool.read(ctx, path)
		if err == nil {
			return img, nil
		}
		if errors.Is(err, ErrHasText) || errors.Is(err, ErrUnsupportedFormat) || isTooLarge(err) || ctx.Err() != nil {
			return Image{}, err
		}
		lastErr = err
	}
	if !found {
		return Image{}, ErrNoTool
	}
	if lastErr == nil {
		lastErr = ErrNoImage
	}
	return Image{}, lastErr
}

func isTooLarge(err error) bool {
	var tl *TooLargeError
	return errors.As(err, &tl)
}

func (t clipTool) read(ctx context.Context, path string) (Image, error) {
	out, err := exec.CommandContext(ctx, path, t.types()...).Output()
	if err != nil {
		return Image{}, ErrNoImage // empty clipboard or no display: nothing to paste
	}
	types := t.parse(out)
	for _, ty := range types {
		if isText(ty) {
			if _, any := pickImageType(types); any {
				return Image{}, ErrHasText
			}
			return Image{}, ErrNoImage
		}
	}
	mime, anyImage := pickImageType(types)
	if !anyImage {
		return Image{}, ErrNoImage
	}
	if mime == "" {
		return Image{}, ErrUnsupportedFormat
	}
	cmd := exec.CommandContext(ctx, path, t.get(mime)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Image{}, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return Image{}, err
	}
	data, readErr := ReadLimited(stdout)
	if readErr != nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return Image{}, readErr
	}
	if waitErr != nil {
		return Image{}, ErrNoImage
	}
	return Validate(data)
}
