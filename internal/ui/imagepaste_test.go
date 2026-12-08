//go:build !windows

package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/matheusmota/aish/internal/clipimage"
	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/terminal"
)

var (
	testPNG  = append([]byte("\x89PNG\r\n\x1a\n"), []byte("fake-png-body")...)
	testJPEG = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte("fake-jpeg-body")...)
)

type noImageReader struct{}

func (noImageReader) Image(context.Context) (clipimage.Image, error) {
	return clipimage.Image{}, clipimage.ErrNoImage
}

type fakeImageReader struct {
	img   clipimage.Image
	err   error
	calls atomic.Int32
}

func (f *fakeImageReader) Image(context.Context) (clipimage.Image, error) {
	f.calls.Add(1)
	return f.img, f.err
}

// imageAgentTab opens an agent that puts raw input into a file, with the given image paste mode.
func imageAgentTab(t *testing.T, mode config.ImagePasteMode) (*TabSession, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "in.bin")
	p := shProfile("imgcap", "stty raw -echo; cat > "+out+"; sleep 30")
	p.ImagePaste = mode
	_, sess := connectedTab(t, p)
	typeLine(sess, "@imgcap")
	waitFor(t, "agent running", 8*time.Second, func() bool { return foreground(sess) != nil })
	time.Sleep(300 * time.Millisecond) // let stty switch the pty to raw mode
	return sess, out
}

func imageFiles(sess *TabSession) []string {
	m, _ := filepath.Glob(filepath.Join(sess.Workspace.Dir(), config.ImagesDirName, "*"))
	return m
}

func waitNotice(t *testing.T, sess *TabSession, want ...string) string {
	t.Helper()
	var got string
	waitFor(t, "notice", 3*time.Second, func() bool {
		got = sess.Notice()
		for _, w := range want {
			if !strings.Contains(got, w) {
				return false
			}
		}
		return got != ""
	})
	return got
}

func TestPastedPNGBecomesAFileAndItsPathReachesTheAgent(t *testing.T) {
	sess, out := imageAgentTab(t, config.ImagePastePath)
	sess.SetImageReader(&fakeImageReader{img: clipimage.Image{Data: testPNG, Format: clipimage.PNG}})
	sess.BeginImagePaste()

	waitFor(t, "image file", 5*time.Second, func() bool { return len(imageFiles(sess)) == 1 })
	file := imageFiles(sess)[0]
	if filepath.Ext(file) != ".png" || !strings.HasPrefix(file, sess.Workspace.Dir()) {
		t.Fatalf("file must be a .png inside the workspace: %s", file)
	}
	if b, _ := os.ReadFile(file); string(b) != string(testPNG) {
		t.Fatal("the file must hold the pasted bytes")
	}
	waitFor(t, "path in the agent input", 5*time.Second, func() bool {
		b, _ := os.ReadFile(out)
		return string(b) == file
	})
	if sess.Notice() != "" {
		t.Fatalf("a successful paste shows no notice, got %q", sess.Notice())
	}
}

func TestPastedJPEGKeepsItsExtensionAndTwoPastesMakeTwoFiles(t *testing.T) {
	sess, out := imageAgentTab(t, config.ImagePastePath)
	sess.SetImageReader(&fakeImageReader{img: clipimage.Image{Data: testJPEG, Format: clipimage.JPEG}})
	sess.BeginImagePaste()
	waitFor(t, "first file", 5*time.Second, func() bool { return len(imageFiles(sess)) == 1 })
	sess.BeginImagePaste()
	waitFor(t, "second file", 5*time.Second, func() bool { return len(imageFiles(sess)) == 2 })
	files := imageFiles(sess)
	for _, f := range files {
		if filepath.Ext(f) != ".jpg" {
			t.Errorf("want .jpg, got %s", f)
		}
	}
	if files[0] == files[1] {
		t.Fatal("distinct files expected")
	}
	waitFor(t, "both paths in the input", 5*time.Second, func() bool {
		b, _ := os.ReadFile(out)
		return strings.Contains(string(b), files[0]) && strings.Contains(string(b), files[1])
	})
}

func TestAgentWithoutImageSupportOnlyWarns(t *testing.T) {
	sess, out := imageAgentTab(t, config.ImagePasteNone)
	fg := foreground(sess)
	before := strings.Join(fg.Engine.RecentLines(30), "\n")
	sess.SetImageReader(&fakeImageReader{img: clipimage.Image{Data: testPNG, Format: clipimage.PNG}})
	sess.BeginImagePaste()

	got := waitNotice(t, sess, fg.DisplayName)
	if !strings.Contains(got, "does not accept pasted images") {
		t.Fatalf("notice: %q", got)
	}
	time.Sleep(300 * time.Millisecond)
	if len(imageFiles(sess)) != 0 {
		t.Fatal("no file may be created for an agent that ignores paths")
	}
	if b, _ := os.ReadFile(out); len(b) != 0 {
		t.Fatalf("the agent must receive nothing, got %q", b)
	}
	if after := strings.Join(fg.Engine.RecentLines(30), "\n"); after != before {
		t.Fatal("the notice must not write on the agent screen")
	}
}

func TestOversizedImageNamesBothSizes(t *testing.T) {
	sess, out := imageAgentTab(t, config.ImagePastePath)
	sess.SetImageReader(&fakeImageReader{err: &clipimage.TooLargeError{Size: 7 << 20, Limit: clipimage.MaxBytes}})
	sess.BeginImagePaste()
	waitNotice(t, sess, "7 MiB", "5 MiB")
	time.Sleep(200 * time.Millisecond)
	if len(imageFiles(sess)) != 0 {
		t.Fatal("no file for an oversized image")
	}
	if b, _ := os.ReadFile(out); len(b) != 0 {
		t.Fatalf("the agent must receive nothing, got %q", b)
	}
}

func TestUnsupportedFormatWarnsAndPastesNothing(t *testing.T) {
	sess, out := imageAgentTab(t, config.ImagePastePath)
	sess.SetImageReader(&fakeImageReader{err: clipimage.ErrUnsupportedFormat})
	sess.BeginImagePaste()
	waitNotice(t, sess, "PNG", "JPEG")
	if len(imageFiles(sess)) != 0 {
		t.Fatal("no file for an unsupported format")
	}
	if b, _ := os.ReadFile(out); len(b) != 0 {
		t.Fatalf("the agent must receive nothing, got %q", b)
	}
}

func TestNoClipboardToolWarnsOnlyWhenNoTextArrived(t *testing.T) {
	sess, _ := imageAgentTab(t, config.ImagePastePath)
	sess.SetImageReader(&fakeImageReader{err: clipimage.ErrNoTool})
	sess.BeginImagePaste()
	waitNotice(t, sess, "xclip", "wl clipboard")

	// the same situation with a text clipboard: the text arrives, so no notice
	sess.mu.Lock()
	sess.notice = ""
	sess.mu.Unlock()
	sess.BeginImagePaste()
	sess.noteTextPaste()
	time.Sleep(noToolGraceDelay + 300*time.Millisecond)
	if sess.Notice() != "" {
		t.Fatalf("text paste must not trigger the tool warning, got %q", sess.Notice())
	}
}

func TestTextWinsAndEmptyClipboardStaySilent(t *testing.T) {
	sess, out := imageAgentTab(t, config.ImagePastePath)
	for _, err := range []error{clipimage.ErrHasText, clipimage.ErrNoImage} {
		sess.SetImageReader(&fakeImageReader{err: err})
		sess.BeginImagePaste()
	}
	time.Sleep(300 * time.Millisecond)
	if sess.Notice() != "" || len(imageFiles(sess)) != 0 {
		t.Fatal("text or empty clipboard must neither warn nor create files")
	}
	if b, _ := os.ReadFile(out); len(b) != 0 {
		t.Fatalf("the agent must receive nothing, got %q", b)
	}
}

func TestImagePasteWithoutAgentWarnsAndLeavesTheShellAlone(t *testing.T) {
	_, sess := connectedTab(t)
	sess.SetImageReader(&fakeImageReader{img: clipimage.Image{Data: testPNG, Format: clipimage.PNG}})
	before := shellText(sess)
	sess.BeginImagePaste()
	got := waitNotice(t, sess)
	if !strings.Contains(got, "agent sessions") {
		t.Fatalf("notice: %q", got)
	}
	time.Sleep(200 * time.Millisecond)
	if len(imageFiles(sess)) != 0 {
		t.Fatal("no file without an agent")
	}
	if shellText(sess) != before {
		t.Fatal("the shell must receive nothing")
	}
}

func TestImagePasteIsSkippedWhileComposingAnAtLine(t *testing.T) {
	_, sess := connectedTab(t)
	fake := &fakeImageReader{img: clipimage.Image{Data: testPNG, Format: clipimage.PNG}}
	sess.SetImageReader(fake)
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: '@'})
	if !sess.Router.ComposeState().Active {
		t.Fatal("compose bar expected")
	}
	sess.BeginImagePaste()
	time.Sleep(200 * time.Millisecond)
	if fake.calls.Load() != 0 || sess.Notice() != "" {
		t.Fatal("the compose bar keeps plain text paste only")
	}
}

func TestNoticeExpires(t *testing.T) {
	_, sess := connectedTab(t)
	sess.setNotice("hello")
	if sess.Notice() != "hello" {
		t.Fatal("notice expected")
	}
	sess.mu.Lock()
	sess.noticeUntil = time.Now().Add(-time.Second)
	sess.mu.Unlock()
	if sess.Notice() != "" {
		t.Fatal("notice must expire by itself")
	}
}

func TestCtrlShiftVAndCtrlVLookForAnImageAndTheNoticeIsDrawn(t *testing.T) {
	sess, out := imageAgentTab(t, config.ImagePastePath)
	fake := &fakeImageReader{img: clipimage.Image{Data: testPNG, Format: clipimage.PNG}}
	sess.SetImageReader(fake)
	h := newInputHarness(t, sess, 800, 500)
	h.focus()
	h.r.Queue(key.Event{Name: "V", Modifiers: key.ModCtrl | key.ModShift, State: key.Press})
	h.frame()
	waitFor(t, "image pasted by the shortcut", 5*time.Second, func() bool { return len(imageFiles(sess)) == 1 })
	waitFor(t, "path delivered", 5*time.Second, func() bool {
		b, _ := os.ReadFile(out)
		return string(b) == imageFiles(sess)[0]
	})
	if !h.r.ClipboardRequested() {
		t.Fatal("the text paste request must still be made, text wins when present")
	}
	sess.setNotice("Image paste works in agent sessions")
	h.frame() // draws the notice over the terminal without panicking
}

func TestQuotePastedPath(t *testing.T) {
	if got := quotePastedPath(`/tmp/a/b.png`); got != `/tmp/a/b.png` {
		t.Fatalf("plain path unchanged, got %s", got)
	}
	if got := quotePastedPath(`C:\Users\My User\AppData\x.png`); got != `"C:\Users\My User\AppData\x.png"` {
		t.Fatalf("path with spaces must be quoted, got %s", got)
	}
}

func TestFormatMiB(t *testing.T) {
	for in, want := range map[int64]string{7 << 20: "7 MiB", 5 << 20: "5 MiB", 5<<20 + 512<<10: "5.5 MiB"} {
		if got := formatMiB(in); got != want {
			t.Errorf("%d: %s, want %s", in, got, want)
		}
	}
}

func TestClosingTheTabRemovesPastedImages(t *testing.T) {
	app, sess := connectedTab(t)
	sess.SetImageReader(noImageReader{})
	p1, err := sess.Workspace.SaveImage(testPNG, "png")
	if err != nil {
		t.Fatal(err)
	}
	dir := sess.Workspace.Dir()
	app.CloseAllTabs()
	for _, p := range []string{p1, filepath.Join(dir, config.ImagesDirName), dir} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s must be removed with the tab (%v)", p, err)
		}
	}
}
