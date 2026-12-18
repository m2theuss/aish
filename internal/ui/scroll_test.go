//go:build !windows

package ui

import (
	"fmt"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/matheusmota/aish/internal/terminal"
)

// inputHarness drives a TerminalView through the real Gio input router, like the window does.
type inputHarness struct {
	t    *testing.T
	r    input.Router
	tv   *TerminalView
	tab  *TabSession
	fnt  Fonts
	size image.Point
	now  time.Time // clock handed to the layout; tests advance it instead of sleeping
}

func newInputHarness(t *testing.T, tab *TabSession, w, h int) *inputHarness {
	return &inputHarness{t: t, tv: &TerminalView{}, tab: tab, fnt: LoadEmbeddedFonts(), size: image.Pt(w, h), now: time.Now()}
}

func (h *inputHarness) frame() {
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Source:      h.r.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: h.size},
		Now:         h.now,
	}
	h.tv.Layout(gtx, h.fnt, h.tab, true)
	h.r.Frame(&ops)
}

// advance moves the clock forward and draws one frame.
func (h *inputHarness) advance(d time.Duration) {
	h.now = h.now.Add(d)
	h.frame()
}

// hold keeps the clock running in 50 ms frames, like a window that redraws while the pointer is held.
func (h *inputHarness) hold(total time.Duration) {
	for el := time.Duration(0); el < total; el += autoScrollInterval {
		h.advance(autoScrollInterval)
	}
}

func (h *inputHarness) pointerAt(kind pointer.Kind, x, y int) {
	h.r.Queue(pointer.Event{
		Kind:     kind,
		Source:   pointer.Mouse,
		Buttons:  pointer.ButtonPrimary,
		Position: f32.Pt(float32(x), float32(y)),
	})
	h.frame()
}

func (h *inputHarness) press(x, y int)  { h.pointerAt(pointer.Press, x, y) }
func (h *inputHarness) dragTo(x, y int) { h.pointerAt(pointer.Move, x, y) } // a Move with the button down becomes a Drag
func (h *inputHarness) release()        { h.pointerAt(pointer.Release, 0, 0) }

// rowY is a pixel inside text row r (valid once a frame has measured the cells).
func (h *inputHarness) rowY(r int) int { return termPadYDp + r*h.tv.cellH + h.tv.cellH/2 }

// copySelection presses Ctrl+Shift+C and returns what reached the clipboard.
func (h *inputHarness) copySelection() string {
	h.r.Queue(key.Event{Name: "C", Modifiers: key.ModCtrl | key.ModShift, State: key.Press})
	h.frame()
	_, c, _ := h.r.WriteClipboard()
	return string(c)
}

func rowText(s terminal.ScreenSnapshot, r int) string {
	var sb strings.Builder
	for _, c := range s.Lines[r] {
		sb.WriteString(c.Content)
	}
	return strings.TrimRight(sb.String(), " ")
}

func lineNumber(t *testing.T, s string) int {
	t.Helper()
	var n int
	if _, err := fmt.Sscanf(s, "line %d", &n); err != nil {
		t.Fatalf("not a numbered line: %q", s)
	}
	return n
}

func (h *inputHarness) wheel(dy float32, mods key.Modifiers) {
	h.r.Queue(pointer.Event{
		Kind:      pointer.Scroll,
		Source:    pointer.Mouse,
		Position:  f32.Pt(float32(h.size.X)/2, float32(h.size.Y)/2),
		Scroll:    f32.Pt(0, dy),
		Modifiers: mods,
	})
	h.frame()
}

func fillLines(e interface{ Write([]byte) (int, error) }, n int) {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "line %d\r\n", i)
	}
	_, _ = e.Write([]byte(b.String()))
}

func TestMouseWheelScrollsShellScrollback(t *testing.T) {
	_, sess := connectedTab(t)
	fillLines(sess.Engine, 400)
	h := newInputHarness(t, sess, 800, 500)
	h.frame()
	h.frame()
	if sess.Engine.ScrollOffset() != 0 {
		t.Fatalf("starts at the bottom, offset %d", sess.Engine.ScrollOffset())
	}
	h.wheel(-10, 0) // wheel up: negative Y in Gio
	if got := sess.Engine.ScrollOffset(); got <= 0 {
		t.Fatalf("wheel up must scroll into the history, offset %d", got)
	}
}

func TestMouseWheelScrollsThroughFullAppLayout(t *testing.T) {
	app, sess := connectedTab(t)
	fillLines(sess.Engine, 400)
	var r input.Router
	size := image.Pt(1040, 680)
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: size}, Now: time.Now()}
		app.Layout(gtx)
		r.Frame(&ops)
	}
	frame()
	frame()
	for _, dy := range []float32{-10, -120, -3} {
		sess.Engine.ScrollToBottom()
		r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(700, 300), Scroll: f32.Pt(0, dy)})
		frame()
		if got := sess.Engine.ScrollOffset(); got <= 0 {
			t.Fatalf("wheel dy=%v over the terminal did not scroll the history (offset %d)", dy, got)
		}
	}
}

func TestMouseWheelScrollsAgentScrollback(t *testing.T) {
	app, sess := connectedTab(t, shProfile("printer", "i=0; while [ $i -lt 300 ]; do echo agent line $i; i=$((i+1)); done; sleep 60"))
	typeLine(sess, "@printer")
	waitFor(t, "agent output", 8*time.Second, func() bool {
		fg := foreground(sess)
		return fg != nil && fg.Engine.ScrollbackLen() > 100
	})
	var r input.Router
	size := image.Pt(1040, 680)
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: size}, Now: time.Now()}
		app.Layout(gtx)
		r.Frame(&ops)
	}
	frame()
	frame()
	r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(700, 300), Scroll: f32.Pt(0, -10)})
	frame()
	if got := foreground(sess).Engine.ScrollOffset(); got <= 0 {
		t.Fatalf("wheel did not scroll the agent history (offset %d)", got)
	}
}

func TestWheelLinesIsProportionalAndBounded(t *testing.T) {
	cases := []struct {
		dy   float32
		want int
	}{{0, 0}, {-10, 1}, {10, -1}, {-1, 1}, {1, -1}, {-20, 2}, {-120, 12}, {-500, 30}, {500, -30}}
	for _, c := range cases {
		if got := wheelLines(c.dy); got != c.want {
			t.Errorf("wheelLines(%v) = %d, want %d", c.dy, got, c.want)
		}
	}
}

func TestWheelStepSetsTheLinesPerEventInTheShell(t *testing.T) {
	t.Cleanup(ResetWheelStep)
	_, sess := connectedTab(t)
	fillLines(sess.Engine, 400)
	h := newInputHarness(t, sess, 800, 500)
	h.frame()
	h.frame()
	SetWheelStep(5)
	for i := 0; i < 3; i++ {
		h.wheel(-10, 0)
	}
	if got := sess.Engine.ScrollOffset(); got != 15 {
		t.Fatalf("3 events at 5 lines: offset %d, want 15", got)
	}
	h.wheel(120, 0) // a big delta is still one event
	if got := sess.Engine.ScrollOffset(); got != 10 {
		t.Fatalf("one event down: offset %d, want 10", got)
	}
}

func TestWheelStepAppliesToAgentNormalScreenNotToTheShell(t *testing.T) {
	t.Cleanup(ResetWheelStep)
	sess, h := agentWheelHarness(t, fmt.Sprintf(printLoop, 300)+"; sleep 60")
	eng := foreground(sess).Engine
	waitFor(t, "agent history", 8*time.Second, func() bool { return eng.ScrollbackLen() > 100 })
	SetWheelStep(4)
	h.wheel(-10, 0)
	if got := eng.ScrollOffset(); got != 4 {
		t.Fatalf("agent history offset %d, want 4", got)
	}
	if got := sess.Engine.ScrollOffset(); got != 0 {
		t.Fatalf("shell history must stay put, offset %d", got)
	}
}

func TestCtrlWheelZoomsWithoutMovingHistory(t *testing.T) {
	defer ResetZoom()
	ResetZoom()
	_, sess := connectedTab(t)
	fillLines(sess.Engine, 400)
	h := newInputHarness(t, sess, 800, 500)
	h.frame()
	h.frame()
	h.wheel(-10, key.ModCtrl)
	if sess.Engine.ScrollOffset() != 0 {
		t.Fatalf("Ctrl+wheel must not scroll the history, offset %d", sess.Engine.ScrollOffset())
	}
	if ZoomPercent() <= zoomDefault {
		t.Fatalf("Ctrl+wheel up must zoom in, zoom %d", ZoomPercent())
	}
}

func TestTypingAfterScrollingReturnsToEndKeepingHistory(t *testing.T) {
	_, sess := connectedTab(t)
	fillLines(sess.Engine, 400)
	n := sess.Engine.ScrollbackLen()
	h := newInputHarness(t, sess, 800, 500)
	h.frame()
	h.frame()
	h.wheel(-30, 0)
	if sess.Engine.ScrollOffset() == 0 {
		t.Fatal("expected to be scrolled up")
	}
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: 'x'})
	if sess.Engine.ScrollOffset() != 0 {
		t.Fatalf("typing must return to the end, offset %d", sess.Engine.ScrollOffset())
	}
	if sess.Engine.ScrollbackLen() < n {
		t.Fatalf("history shrank: %d -> %d", n, sess.Engine.ScrollbackLen())
	}
	sess.Engine.ScrollLines(20)
	if sess.Engine.ScrollOffset() != 20 {
		t.Fatalf("history must stay reachable, offset %d", sess.Engine.ScrollOffset())
	}
}

// agentWheelHarness runs an app with an agent started by script and a window over it.
func agentWheelHarness(t *testing.T, script string) (*TabSession, *inputHarness) {
	t.Helper()
	_, sess := connectedTab(t, shProfile("wagent", script))
	typeLine(sess, "@wagent")
	waitFor(t, "agent running", 8*time.Second, func() bool { return foreground(sess) != nil })
	h := newInputHarness(t, sess, 800, 500)
	h.frame()
	h.frame()
	return sess, h
}

const printLoop = `i=0; while [ $i -lt %d ]; do echo agent line $i; i=$((i+1)); done`

func TestAgentWheelScrollsHistoryWhenOutputExceedsTheLimit(t *testing.T) {
	sess, h := agentWheelHarness(t, fmt.Sprintf(printLoop, 3000)+"; sleep 60")
	waitFor(t, "history full", 15*time.Second, func() bool { return foreground(sess).Engine.ScrollbackLen() >= 2000 })
	eng := foreground(sess).Engine
	if eng.ScrollbackLen() != 2000 {
		t.Fatalf("agent history must be capped at 2000 lines, got %d", eng.ScrollbackLen())
	}
	h.wheel(-10, 0)
	if eng.ScrollOffset() <= 0 {
		t.Fatalf("wheel did not scroll the agent history, offset %d", eng.ScrollOffset())
	}
	for i := 0; i < 400; i++ { // keep rolling to the oldest kept line
		h.wheel(-120, 0)
	}
	if eng.ScrollOffset() != eng.ScrollbackLen() {
		t.Fatalf("must reach the oldest kept line: offset %d of %d", eng.ScrollOffset(), eng.ScrollbackLen())
	}
}

func TestAgentReadingPositionHoldsWhileOutputKeepsComing(t *testing.T) {
	// 2500 lines (history already full), then 500 more lines after a pause.
	sess, h := agentWheelHarness(t, fmt.Sprintf(printLoop, 2500)+"; sleep 2; "+fmt.Sprintf(`i=0; while [ $i -lt 500 ]; do echo late line $i; i=$((i+1)); done`)+"; sleep 60")
	eng := foreground(sess).Engine
	waitFor(t, "history full", 15*time.Second, func() bool { return eng.ScrollbackLen() >= 2000 })
	time.Sleep(300 * time.Millisecond)
	h.wheel(-120, 0)
	h.wheel(-120, 0)
	before := eng.Snapshot()
	topBefore := snapshotTop(before)
	waitFor(t, "late output", 15*time.Second, func() bool { return strings.Contains(strings.Join(eng.RecentLines(5), "\n"), "late line 499") })
	if after := snapshotTop(eng.Snapshot()); after != topBefore {
		t.Fatalf("text being read moved while output kept coming: %q -> %q", topBefore, after)
	}
}

func snapshotTop(s terminal.ScreenSnapshot) string {
	for _, row := range s.Lines {
		var sb strings.Builder
		for _, c := range row {
			sb.WriteString(c.Content)
		}
		if t := strings.TrimSpace(sb.String()); t != "" {
			return t
		}
	}
	return ""
}

func TestAltScreenAgentGetsTheWheelAsMouseReports(t *testing.T) {
	out := t.TempDir() + "/in.bin"
	want := "\x1b[<64;"
	sess, h := agentWheelHarness(t, `printf '\033[?1049h\033[?1002h\033[?1006h'; stty raw -echo; dd bs=1 count=`+fmt.Sprint(len(want))+` of=`+out+` 2>/dev/null; sleep 30`)
	waitFor(t, "alt screen and mouse mode", 5*time.Second, func() bool {
		tr, sg := foreground(sess).Engine.MouseReporting()
		return foreground(sess).Engine.IsAltScreen() && tr && sg
	})
	time.Sleep(300 * time.Millisecond)
	h.wheel(-10, 0)
	if got := readCaptured(t, out, len(want)); got != want {
		t.Fatalf("agent received %q, want a wheel report %q", got, want)
	}
}

func TestAltScreenAgentWithoutMouseGetsArrowKeys(t *testing.T) {
	out := t.TempDir() + "/in.bin"
	want := "\x1b[A"
	sess, h := agentWheelHarness(t, `printf '\033[?1049h'; stty raw -echo; dd bs=1 count=`+fmt.Sprint(len(want))+` of=`+out+` 2>/dev/null; sleep 30`)
	waitFor(t, "alt screen", 5*time.Second, func() bool { return foreground(sess).Engine.IsAltScreen() })
	time.Sleep(300 * time.Millisecond)
	h.wheel(-10, 0)
	if got := readCaptured(t, out, len(want)); got != want {
		t.Fatalf("agent received %q, want %q", got, want)
	}
}

// onlyOneReport sends one wheel event with the step at 10 to an agent capturing input and checks that exactly
// len(want) bytes arrive: the captured file is allowed to hold twice that, so a second report would show.
func onlyOneReport(t *testing.T, script, want string, ready func(sess *TabSession) bool) {
	t.Helper()
	t.Cleanup(ResetWheelStep)
	out := t.TempDir() + "/in.bin"
	sess, h := agentWheelHarness(t, fmt.Sprintf(script, 2*len(want), out))
	waitFor(t, "alt screen", 5*time.Second, func() bool { return ready(sess) })
	time.Sleep(300 * time.Millisecond)
	SetWheelStep(10)
	h.wheel(-10, 0)
	if got := readCaptured(t, out, len(want)); got != want {
		t.Fatalf("agent received %q, want %q", got, want)
	}
	time.Sleep(400 * time.Millisecond)
	b, _ := os.ReadFile(out)
	if string(b) != want {
		t.Fatalf("agent received %q, want exactly one event %q", b, want)
	}
	if got := sess.Engine.ScrollOffset(); got != 0 {
		t.Fatalf("shell history moved: %d", got)
	}
}

func TestAltScreenAgentGetsOneMouseReportPerEventAtStepTen(t *testing.T) {
	onlyOneReport(t, `printf '\033[?1049h\033[?1002h\033[?1006h'; stty raw -echo; dd bs=1 count=%d of=%s 2>/dev/null; sleep 30`, "\x1b[<64;",
		func(sess *TabSession) bool {
			tr, sg := foreground(sess).Engine.MouseReporting()
			return foreground(sess).Engine.IsAltScreen() && tr && sg
		})
}

func TestAltScreenAgentGetsOneArrowPerEventAtStepTen(t *testing.T) {
	onlyOneReport(t, `printf '\033[?1049h'; stty raw -echo; dd bs=1 count=%d of=%s 2>/dev/null; sleep 30`, "\x1b[A",
		func(sess *TabSession) bool { return foreground(sess).Engine.IsAltScreen() })
}

func TestShellWheelBehaviorIsUnchangedByAgentSupport(t *testing.T) {
	_, sess := connectedTab(t)
	fillLines(sess.Engine, 400)
	sess.Engine.Write([]byte("\x1b[?1049h")) // even a full screen program in the shell: no history scroll, no forwarding
	h := newInputHarness(t, sess, 800, 500)
	h.frame()
	h.frame()
	h.wheel(-10, 0)
	if sess.Engine.ScrollOffset() != 0 {
		t.Fatalf("shell alternate screen must not scroll history, offset %d", sess.Engine.ScrollOffset())
	}
	sess.Engine.Write([]byte("\x1b[?1049l"))
	h.wheel(-10, 0)
	if got := sess.Engine.ScrollOffset(); got != 1 {
		t.Fatalf("shell wheel notch must be 1 line, got %d", got)
	}
}

// dragHarness gives a shell with 400 lines of history and a measured window.
func dragHarness(t *testing.T) (*terminal.Engine, *inputHarness) {
	t.Helper()
	_, sess := connectedTab(t)
	fillLines(sess.Engine, 400)
	h := newInputHarness(t, sess, 800, 500)
	h.frame()
	h.frame()
	return sess.Engine, h
}

func TestDragAboveTheAreaScrollsAndCopiesBeyondTheScreen(t *testing.T) {
	eng, h := dragHarness(t)
	pressRow := 20
	anchorLine := rowText(eng.Snapshot(), pressRow)
	firstBefore := lineNumber(t, rowText(eng.Snapshot(), 0))
	h.press(300, h.rowY(pressRow))
	h.dragTo(1, -30)
	h.hold(time.Second)
	if eng.ScrollOffset() < 10 {
		t.Fatalf("holding the pointer above must scroll the history, offset %d", eng.ScrollOffset())
	}
	got := h.copySelection()
	lines := strings.Split(got, "\n")
	if first := lineNumber(t, lines[0]); first >= firstBefore {
		t.Fatalf("copy must start before the lines that were visible (first visible was %d), starts at %q", firstBefore, lines[0])
	}
	if last := lines[len(lines)-1]; last == "" || !strings.HasPrefix(anchorLine, last) {
		t.Fatalf("copy must end at the line where the drag started (%q), ends at %q", anchorLine, last)
	}
}

func TestDragWithStillPointerKeepsRequestingFramesAndStopsOnRelease(t *testing.T) {
	eng, h := dragHarness(t)
	h.press(300, h.rowY(20))
	h.dragTo(300, -30)
	if at, ok := h.r.WakeupTime(); !ok || at.Before(h.now) {
		t.Fatalf("a held pointer outside must schedule the next frame, got %v %v", at, ok)
	}
	h.advance(autoScrollInterval)
	if _, ok := h.r.WakeupTime(); !ok {
		t.Fatal("the next frame must schedule another one while the pointer stays out")
	}
	h.release()
	h.r.WakeupTime() // drop what the last drag frame scheduled
	off := eng.ScrollOffset()
	h.hold(time.Second)
	if eng.ScrollOffset() != off {
		t.Fatalf("scrolling must stop on release: %d -> %d", off, eng.ScrollOffset())
	}
	if _, ok := h.r.WakeupTime(); ok {
		t.Fatal("no frame may be scheduled after the release")
	}
	if h.copySelection() == "" {
		t.Fatal("the selection must survive the release")
	}
}

func TestDragBackInsideStopsTheAutoscroll(t *testing.T) {
	eng, h := dragHarness(t)
	h.press(300, h.rowY(20))
	h.dragTo(300, -30)
	h.hold(500 * time.Millisecond)
	h.dragTo(300, h.rowY(10))
	h.r.WakeupTime() // drop what the last frame outside scheduled
	off := eng.ScrollOffset()
	if off == 0 {
		t.Fatal("expected to have scrolled before coming back")
	}
	h.hold(time.Second)
	if eng.ScrollOffset() != off {
		t.Fatalf("pointer back inside must stop the scrolling: %d -> %d", off, eng.ScrollOffset())
	}
	if _, ok := h.r.WakeupTime(); ok {
		t.Fatal("no frame may be scheduled while the pointer is inside")
	}
}

func TestDragStopsAtTheOldestLineAndSelectsIt(t *testing.T) {
	eng, h := dragHarness(t)
	h.press(300, h.rowY(20))
	h.dragTo(1, -400) // far above: the fastest speed
	h.hold(8 * time.Second)
	if eng.ScrollOffset() != eng.ScrollbackLen() {
		t.Fatalf("must stop on the oldest line: offset %d of %d", eng.ScrollOffset(), eng.ScrollbackLen())
	}
	top := rowText(eng.Snapshot(), 0)
	if got := h.copySelection(); !strings.HasPrefix(got, top) {
		t.Fatalf("selection must include the oldest line %q, got %q...", top, got[:min(len(got), 40)])
	}
}

func TestDragBelowWhileScrolledUpMovesTowardTheEnd(t *testing.T) {
	eng, h := dragHarness(t)
	eng.ScrollLines(100)
	h.press(300, h.rowY(5))
	h.dragTo(300, h.size.Y+100)
	h.hold(time.Second)
	if got := eng.ScrollOffset(); got >= 100 {
		t.Fatalf("dragging below must scroll toward the end, offset %d", got)
	}
	if h.copySelection() == "" {
		t.Fatal("the selection must extend to the visible last line")
	}
}

func TestAutoscrollSpeedIgnoresExtraFramesFromOutput(t *testing.T) {
	eng, h := dragHarness(t)
	run := func(withOutput bool) int {
		eng.ScrollToBottom()
		eng.ScrollLines(50) // already reading the history, so pushed lines move the offset from the first write
		h.press(300, h.rowY(20))
		h.dragTo(300, -30)
		start, sb := eng.ScrollOffset(), eng.ScrollbackLen()
		for i := 0; i < 20; i++ {
			if withOutput {
				fillLines(eng, 2)
				for j := 0; j < 4; j++ {
					h.advance(10 * time.Millisecond) // extra frames from the new output
				}
				h.advance(autoScrollInterval - 40*time.Millisecond)
			} else {
				h.advance(autoScrollInterval)
			}
		}
		h.release()
		// Lines pushed by the output move the offset by themselves (the reading position is anchored).
		return eng.ScrollOffset() - start - (eng.ScrollbackLen() - sb)
	}
	quiet := run(false)
	busy := run(true)
	if quiet < 10 {
		t.Fatalf("expected a clear scroll in one second, got %d", quiet)
	}
	if d := busy - quiet; d < -1 || d > 1 {
		t.Fatalf("output must not change the speed: %d lines/s quiet, %d busy", quiet, busy)
	}
}

func TestWheelDuringDragExtendsTheSelection(t *testing.T) {
	eng, h := dragHarness(t)
	h.press(h.size.X/2, h.size.Y/2)
	for i := 0; i < 3; i++ {
		h.wheel(-10, 0)
	}
	if eng.ScrollOffset() != 3 {
		t.Fatalf("three notches must scroll three lines, offset %d", eng.ScrollOffset())
	}
	if got := h.copySelection(); strings.Count(got, "\n") != 3 {
		t.Fatalf("selection must include the three lines that entered, got %q", got)
	}
}

func TestDragOnTheAlternateScreenDoesNotScroll(t *testing.T) {
	_, sess := connectedTab(t)
	fillLines(sess.Engine, 400)
	_, _ = sess.Engine.Write([]byte("\x1b[?1049h"))
	h := newInputHarness(t, sess, 800, 500)
	h.frame()
	h.frame()
	h.r.WakeupTime()
	h.press(300, h.rowY(5))
	h.dragTo(300, -30)
	h.hold(time.Second)
	if sess.Engine.ScrollOffset() != 0 {
		t.Fatalf("alternate screen must not scroll the history, offset %d", sess.Engine.ScrollOffset())
	}
	if _, ok := h.r.WakeupTime(); ok {
		t.Fatal("no frames may be scheduled on the alternate screen")
	}
	if !sess.Engine.HasSelection() {
		t.Fatal("the selection must exist")
	}
	if n := strings.Count(sess.Engine.SelectedText(), "\n"); n != 5 {
		t.Fatalf("selection must stop at the first visible line (rows 0 to 5), got %d line breaks", n)
	}
}

func TestDragScrollsTheAgentHistoryNotTheShell(t *testing.T) {
	sess, h := agentWheelHarness(t, fmt.Sprintf(printLoop, 400)+"; sleep 60")
	eng := foreground(sess).Engine
	waitFor(t, "agent history", 10*time.Second, func() bool { return eng.ScrollbackLen() > 300 })
	time.Sleep(300 * time.Millisecond)
	shell := sess.Engine.ScrollOffset()
	h.press(300, h.rowY(20))
	h.dragTo(300, -30)
	h.hold(time.Second)
	if eng.ScrollOffset() < 10 {
		t.Fatalf("the agent history must scroll, offset %d", eng.ScrollOffset())
	}
	if sess.Engine.ScrollOffset() != shell {
		t.Fatalf("the shell history must stay where it was: %d -> %d", shell, sess.Engine.ScrollOffset())
	}
}
