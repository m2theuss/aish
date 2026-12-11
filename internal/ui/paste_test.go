//go:build !windows

package ui

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"

	"github.com/matheusmota/aish/internal/terminal"
)

// deliverClipboard answers a pending clipboard read with text, like the window system would.
func (h *inputHarness) deliverClipboard(text string) {
	h.r.Queue(transfer.DataEvent{
		Type: "application/text",
		Open: func() io.ReadCloser { return io.NopCloser(strings.NewReader(text)) },
	})
	h.frame()
}

func (h *inputHarness) focus() {
	h.tv.RequestFocus()
	h.frame()
	h.frame()
}

func (h *inputHarness) rightClick() {
	pos := f32.Pt(float32(h.size.X)/2, float32(h.size.Y)/2)
	h.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: pos})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	h.frame()
}

func TestCtrlShiftVAndRightClickRequestThePaste(t *testing.T) {
	_, sess := connectedTab(t)
	h := newInputHarness(t, sess, 800, 500)
	h.focus()

	h.r.Queue(key.Event{Name: "V", Modifiers: key.ModCtrl | key.ModShift, State: key.Press})
	h.frame()
	if !h.r.ClipboardRequested() {
		t.Fatal("Ctrl+Shift+V must request the clipboard")
	}
	h.deliverClipboard("x")
	if h.r.ClipboardRequested() {
		t.Fatal("the request should be answered")
	}

	h.rightClick()
	if !h.r.ClipboardRequested() {
		t.Fatal("a single right click without selection must request the clipboard")
	}
}

func TestRightClickWithSelectionCopiesInsteadOfPasting(t *testing.T) {
	_, sess := connectedTab(t)
	fillLines(sess.Engine, 60)
	h := newInputHarness(t, sess, 800, 500)
	h.focus()
	sess.Engine.StartSelection(0, 0)
	sess.Engine.UpdateSelection(10, 1)
	h.rightClick()
	if _, c, ok := h.r.WriteClipboard(); !ok || len(c) == 0 {
		t.Fatal("with a selection the right click must copy it")
	}
	if h.r.ClipboardRequested() {
		t.Fatal("with a selection the right click must not paste")
	}
}

// agentCapturing starts an agent that enables bracketed paste (or not) and writes N raw input bytes to a file.
func agentCapturing(t *testing.T, bracketed bool, n int) (*TabSession, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "in.bin")
	pre := ""
	if bracketed {
		pre = `printf '\033[?2004h'; `
	}
	script := pre + "stty raw -echo; dd bs=1 count=" + strconv.Itoa(n) + " of=" + out + " 2>/dev/null; sleep 30"
	_, sess := connectedTab(t, shProfile("cap", script))
	typeLine(sess, "@cap")
	waitFor(t, "agent running", 8*time.Second, func() bool { return foreground(sess) != nil })
	if bracketed {
		waitFor(t, "bracketed paste enabled", 5*time.Second, func() bool { return foreground(sess).Engine.BracketedPaste() })
	}
	time.Sleep(300 * time.Millisecond) // let stty switch the pty to raw mode
	return sess, out
}

func readCaptured(t *testing.T, path string, n int) string {
	t.Helper()
	var got string
	waitFor(t, "captured input", 8*time.Second, func() bool {
		b, err := os.ReadFile(path)
		got = string(b)
		return err == nil && len(b) >= n
	})
	return got
}

func TestMultilinePasteIntoAgentIsBracketed(t *testing.T) {
	text := "linha um\nlinha dois"
	want := "\x1b[200~" + text + "\x1b[201~"
	sess, out := agentCapturing(t, true, len(want))
	sess.HandleKey(terminalPaste(text))
	if got := readCaptured(t, out, len(want)); got != want {
		t.Fatalf("agent received %q, want %q", got, want)
	}
}

func TestPasteIntoAgentWithoutBracketedModeIsUnchanged(t *testing.T) {
	text := "abc"
	sess, out := agentCapturing(t, false, len(text))
	sess.HandleKey(terminalPaste(text))
	if got := readCaptured(t, out, len(text)); got != text {
		t.Fatalf("agent received %q, want %q", got, text)
	}
}

func terminalPaste(text string) terminal.KeyEvent {
	return terminal.KeyEvent{Kind: terminal.KeyPaste, Text: text}
}

func TestClipboardReachesAgentThroughTheWindowPath(t *testing.T) {
	text := "um\ndois"
	want := "\x1b[200~" + text + "\x1b[201~"
	sess, out := agentCapturing(t, true, len(want))
	h := newInputHarness(t, sess, 800, 500)
	h.focus()
	h.r.Queue(key.Event{Name: "V", Modifiers: key.ModCtrl | key.ModShift, State: key.Press})
	h.frame()
	if !h.r.ClipboardRequested() {
		t.Fatal("clipboard not requested")
	}
	h.deliverClipboard(text)
	if got := readCaptured(t, out, len(want)); got != want {
		t.Fatalf("agent received %q, want %q", got, want)
	}
}

func TestPasteInComposeBarStillGoesToTheComposition(t *testing.T) {
	_, sess := connectedTab(t)
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: '@'})
	if !sess.Router.ComposeState().Active {
		t.Fatal("compose must open")
	}
	sess.HandleKey(terminalPaste("claude oi"))
	if got := sess.Router.ComposeState().Text; got != "@claude oi" {
		t.Fatalf("compose text %q", got)
	}
}

func TestCtrlShiftAStillSendsCtrlAAndLeavesTheSelectionAlone(t *testing.T) {
	sess, out := agentCapturing(t, false, 1)
	eng := foreground(sess).Engine
	fillLines(eng, 60)
	eng.StartSelection(0, 2)
	eng.UpdateSelection(10, 3)
	before := eng.SelectedText()
	h := newInputHarness(t, sess, 800, 500)
	h.focus()
	h.r.Queue(key.Event{Name: "A", Modifiers: key.ModCtrl | key.ModShift, State: key.Press})
	h.frame()
	if got := readCaptured(t, out, 1); got != "\x01" {
		t.Fatalf("the program must receive 0x01, got %q", got)
	}
	if after := eng.SelectedText(); after != before {
		t.Fatalf("Ctrl+Shift+A must not create or change a selection: %q -> %q", before, after)
	}
}
