package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/matheusmota/aish/internal/clipimage"
	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/i18n"
	"github.com/matheusmota/aish/internal/terminal"
)

const (
	noticeDuration   = 5 * time.Second
	noToolGraceDelay = 400 * time.Millisecond
)

// SetImageReader replaces the clipboard image reader (tests inject a fake one).
func (s *TabSession) SetImageReader(r clipimage.Reader) {
	s.mu.Lock()
	s.imageReader = r
	s.mu.Unlock()
}

// noteTextPaste records that the window system delivered clipboard text for the last paste request.
func (s *TabSession) noteTextPaste() {
	s.mu.Lock()
	s.lastTextPaste = time.Now()
	s.mu.Unlock()
}

// BeginImagePaste looks for an image on the clipboard without blocking the caller. It runs next to the normal text
// paste request: text on the clipboard always wins (the reader reports it), and an image only clipboard produces no
// text event, so the two never both paste. The agent in the foreground decides what happens to an image.
func (s *TabSession) BeginImagePaste() {
	s.mu.Lock()
	reader := s.imageReader
	s.mu.Unlock()
	if reader == nil || s.Router.ComposeState().Active {
		return
	}
	started := time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(s.tabCtx, clipimage.Timeout)
		defer cancel()
		img, err := reader.Image(ctx)
		s.finishImagePaste(img, err, started)
	}()
}

func (s *TabSession) finishImagePaste(img clipimage.Image, err error, started time.Time) {
	var tooLarge *clipimage.TooLargeError
	switch {
	case err == nil:
		s.deliverImage(img)
	case errors.As(err, &tooLarge):
		s.setNotice(i18n.T("agent.imagepaste.toolarge", formatMiB(tooLarge.Size), formatMiB(tooLarge.Limit)))
	case errors.Is(err, clipimage.ErrUnsupportedFormat):
		s.setNotice(i18n.T("agent.imagepaste.format"))
	case errors.Is(err, clipimage.ErrNoTool):
		// The clipboard may just hold text, which Gio reads itself. Warn only if no text showed up.
		time.AfterFunc(noToolGraceDelay, func() {
			s.mu.Lock()
			gotText := s.lastTextPaste.After(started)
			s.mu.Unlock()
			if !gotText {
				s.setNotice(i18n.T("agent.imagepaste.notool"))
			}
		})
	}
	// ErrNoImage, ErrHasText and read failures: nothing to do, the text path handles the paste.
}

// deliverImage saves the image in the tab workspace and pastes its path, when the foreground agent takes paths.
func (s *TabSession) deliverImage(img clipimage.Image) {
	s.mu.Lock()
	fg := s.fg
	name := ""
	mode := config.ImagePasteNone
	if fg != nil {
		name = fg.DisplayName
		if s.deps.Profiles != nil {
			if p, err := s.deps.Profiles.GetOrFallback(fg.Name); err == nil {
				mode = p.EffectiveImagePaste()
			}
		} else {
			mode = config.UniversalFallbackProfile(fg.Name).EffectiveImagePaste()
		}
	}
	s.mu.Unlock()

	if fg == nil {
		s.setNotice(i18n.T("agent.imagepaste.noagent"))
		return
	}
	if mode != config.ImagePastePath {
		s.setNotice(i18n.T("agent.imagepaste.unsupported", name))
		return
	}
	path, err := s.Workspace.SaveImage(img.Data, img.Format.Ext())
	if err != nil {
		s.setNotice(i18n.T("agent.imagepaste.savefail", err))
		return
	}
	s.HandleKey(terminal.KeyEvent{Kind: terminal.KeyPaste, Text: quotePastedPath(path)})
}

// quotePastedPath wraps a path that has spaces in double quotes, as agent prompts expect.
func quotePastedPath(p string) string {
	if strings.ContainsAny(p, " \t") {
		return `"` + p + `"`
	}
	return p
}

func formatMiB(n int64) string {
	whole := n >> 20
	frac := (n & (1<<20 - 1)) * 10 >> 20
	if frac == 0 {
		return fmt.Sprintf("%d MiB", whole)
	}
	return fmt.Sprintf("%d.%d MiB", whole, frac)
}

// setNotice shows a transient notice over the terminal. It never touches the agent screen or its input.
func (s *TabSession) setNotice(text string) {
	s.mu.Lock()
	s.notice = text
	s.noticeUntil = time.Now().Add(noticeDuration)
	s.mu.Unlock()
	s.invalidate()
	time.AfterFunc(noticeDuration+50*time.Millisecond, s.invalidate)
}

// Notice returns the active notice, or "" once it expired.
func (s *TabSession) Notice() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.notice == "" || time.Now().After(s.noticeUntil) {
		return ""
	}
	return s.notice
}

// drawNotice paints the transient notice in the bottom right corner of the terminal.
func (tv *TerminalView) drawNotice(gtx layout.Context, fonts Fonts, text string, size image.Point, bottomInset int) {
	if text == "" {
		return
	}
	margin := gtx.Dp(unit.Dp(12))
	maxW := size.X - 2*margin
	if maxW < gtx.Dp(unit.Dp(120)) {
		return
	}
	if limit := gtx.Dp(unit.Dp(460)); maxW > limit {
		maxW = limit
	}
	macro := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(maxW, size.Y)}
	dims := layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(inner,
		func(gtx layout.Context) layout.Dimensions {
			return drawLabel(gtx, fonts, fonts.UI, unit.Sp(12), colTextPrimary, text, 3)
		})
	call := macro.Stop()
	origin := image.Pt(size.X-margin-dims.Size.X, size.Y-bottomInset-margin-dims.Size.Y)
	rect := image.Rectangle{Min: origin, Max: origin.Add(dims.Size)}
	fillRect(gtx.Ops, rect, colBgCompose)
	fillRect(gtx.Ops, image.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+3, rect.Max.Y), colAtGreen)
	off := op.Offset(origin).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
}
