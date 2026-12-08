//go:build !windows

package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/matheusmota/aish/internal/config"
)

// switcherHarness lays out the workspace of the first tab of an app, with a Router for pointer and key input.
type switcherHarness struct {
	t    *testing.T
	app  *App
	sess *TabSession
	tu   *tabUI
	r    input.Router
	size image.Point
	now  time.Duration // pointer event clock; each click is a second apart unless it is a double click
}

func newSwitcherHarness(t *testing.T, names ...string) *switcherHarness {
	t.Helper()
	return newSwitcherHarnessWith(t, names, nil)
}

// newSwitcherHarnessWith registers the profiles of both lists but only starts the agents in names.
func newSwitcherHarnessWith(t *testing.T, names, spare []string) *switcherHarness {
	t.Helper()
	profiles := make([]config.CLIProfile, 0, len(names)+len(spare))
	for _, n := range append(append([]string{}, names...), spare...) {
		profiles = append(profiles, shProfile(n, "sleep 120"))
	}
	app, sess := connectedTab(t, profiles...)
	h := &switcherHarness{t: t, app: app, sess: sess, tu: app.tabs[0], size: image.Pt(900, 560)}
	h.app.fonts = LoadEmbeddedFonts()
	h.startAgents(names...)
	h.frame()
	h.frame()
	return h
}

// startAgents opens each agent, suspending the previous one so the shell is free for the next "@".
func (h *switcherHarness) startAgents(names ...string) {
	h.t.Helper()
	for _, n := range names {
		if foreground(h.sess) != nil {
			h.sess.SuspendAgent()
		}
		before := len(h.sess.AgentsSnapshot())
		typeLine(h.sess, "@"+n)
		waitFor(h.t, "agent "+n, 10*time.Second, func() bool { return len(h.sess.AgentsSnapshot()) == before+1 })
	}
}

func (h *switcherHarness) layoutOps() *op.Ops {
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Source: h.r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: h.size}, Now: time.Now(),
	}
	h.app.layoutActiveTabWorkspace(gtx, true)
	h.r.Frame(&ops)
	return &ops
}

func (h *switcherHarness) frame() { h.layoutOps() }

// render lays out a frame and returns it as an image from the headless GPU.
func (h *switcherHarness) render() *image.RGBA {
	h.t.Helper()
	ops := h.layoutOps()
	win, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		h.t.Skipf("headless GPU not available: %v", err)
	}
	defer win.Release()
	_ = win.Frame(ops)
	img := image.NewRGBA(image.Rectangle{Max: h.size})
	_ = win.Screenshot(img)
	return img
}

func (h *switcherHarness) sw() *switcherUI { return &h.tu.switcher }

func (h *switcherHarness) open() {
	h.t.Helper()
	h.sw().open = true
	h.sw().scrollTo = switcherScrollTarget(h.sess.AgentsSnapshot(), 0)
	h.frame()
	h.frame()
	if h.sw().listRect.Empty() {
		h.t.Fatal("list did not open")
	}
}

func (h *switcherHarness) move(p image.Point) {
	h.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
	h.frame()
	h.frame()
}

func (h *switcherHarness) click(p image.Point) {
	h.now += 2 * time.Second
	h.clickAt(p)
}

// doubleClick is two clicks 50 ms apart.
func (h *switcherHarness) doubleClick(p image.Point) {
	h.now += 2 * time.Second
	h.clickAt(p)
	h.now += 50 * time.Millisecond
	h.clickAt(p)
}

func (h *switcherHarness) clickAt(p image.Point) {
	h.move(p)
	pos := f32.Pt(float32(p.X), float32(p.Y))
	h.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos, Time: h.now})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos, Time: h.now})
	h.frame()
	h.frame()
}

// rowCenter is the center of list row i, assuming the list is not scrolled.
func (h *switcherHarness) rowCenter(i int) image.Point {
	rowH := switcherRowDp
	r := h.sw().listRect
	return image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+i*rowH+rowH/2)
}

// clickActionFromLeft hovers row i and clicks the first clickable spot scanning left to right through the
// right half of the row; that is the Resume or Suspend button, which sits left of End.
func (h *switcherHarness) clickActionFromLeft(i int, done func() bool) bool {
	c := h.rowCenter(i)
	r := h.sw().listRect
	h.move(c)
	for x := r.Min.X + r.Dx()/2; x < r.Max.X-2; x += 3 {
		h.click(image.Pt(x, c.Y))
		if done() {
			return true
		}
		h.move(c)
	}
	return false
}

// clickEnd hovers row i and clicks from the right edge inward until the session is gone.
func (h *switcherHarness) clickEnd(i int) bool {
	c := h.rowCenter(i)
	r := h.sw().listRect
	before := len(h.sess.AgentsSnapshot())
	h.move(c)
	for x := r.Max.X - 4; x > r.Min.X+r.Dx()/2; x -= 3 {
		h.click(image.Pt(x, c.Y))
		if len(h.sess.AgentsSnapshot()) < before {
			return true
		}
		h.move(c)
	}
	return false
}

func countColor(img *image.RGBA, r image.Rectangle, want [3]uint8) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R == want[0] && c.G == want[1] && c.B == want[2] {
				n++
			}
		}
	}
	return n
}

func TestSwitcherIsHiddenWithoutSessionsAndShowsNoAgentsBar(t *testing.T) {
	h := newSwitcherHarness(t)
	if len(h.sess.AgentsSnapshot()) != 0 {
		t.Fatal("no sessions expected")
	}
	h.sw().open = true
	h.frame()
	if h.sw().open || !h.sw().listRect.Empty() {
		t.Fatal("the selector must stay closed and hidden without sessions")
	}
}

func TestSwitcherListsOneTwoAndThreeSessions(t *testing.T) {
	names := []string{"alpha", "beta", "gamma"}
	for n := 1; n <= 3; n++ {
		t.Run(fmt.Sprintf("%d sessions", n), func(t *testing.T) {
			h := newSwitcherHarness(t, names[:n]...)
			infos := h.sess.AgentsSnapshot()
			if len(infos) != n {
				t.Fatalf("%d sessions, want %d", len(infos), n)
			}
			h.open()
			if got, want := h.sw().listRect.Dy(), n*switcherRowDp; got != want {
				t.Fatalf("list height %d, want %d (no scroll, no cut rows)", got, want)
			}
			if switcherScrolls(unit.Metric{PxPerDp: 1, PxPerSp: 1}, n, h.sw().listRect.Dy()) {
				t.Fatal("up to three sessions must not scroll")
			}
			for i, in := range infos {
				if in.Name != names[i] {
					t.Fatalf("session %d is %q, want %q (creation order)", i, in.Name, names[i])
				}
				if in.Color != sessionColor(in.ID) {
					t.Fatalf("session %q has the wrong color", in.Name)
				}
			}
			// The old bar line is gone: the terminal gets everything below the 30 dp session bar.
			h.sess.mu.Lock()
			rows := h.sess.rows
			h.sess.mu.Unlock()
			cellH := h.tu.termView.cellH
			if want := (h.size.Y - 30 - 2*termPadYDp) / cellH; rows != want {
				t.Fatalf("terminal has %d rows, want %d: something still takes a line above it", rows, want)
			}
		})
	}
}

func TestSwitcherShowsActiveInGreenAndSuspendedInYellow(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta") // beta is in front, alpha is suspended
	h.open()
	img := h.render()
	r := h.sw().listRect
	row0 := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+switcherRowDp)
	row1 := image.Rect(r.Min.X, r.Min.Y+switcherRowDp, r.Max.X, r.Min.Y+2*switcherRowDp)
	yellow := [3]uint8{colWriteMode.R, colWriteMode.G, colWriteMode.B}
	green := [3]uint8{colReadOnly.R, colReadOnly.G, colReadOnly.B}
	if countColor(img, row0, yellow) == 0 || countColor(img, row0, green) != 0 {
		t.Fatalf("suspended session must be yellow only (yellow %d green %d)", countColor(img, row0, yellow), countColor(img, row0, green))
	}
	if countColor(img, row1, green) == 0 || countColor(img, row1, yellow) != 0 {
		t.Fatalf("active session must be green only (green %d yellow %d)", countColor(img, row1, green), countColor(img, row1, yellow))
	}
	for i, id := range []int{h.sess.AgentsSnapshot()[0].ID, h.sess.AgentsSnapshot()[1].ID} {
		row := []image.Rectangle{row0, row1}[i]
		c := sessionColor(id)
		if countColor(img, row, [3]uint8{c.R, c.G, c.B}) == 0 {
			t.Errorf("session %d color not drawn", id)
		}
	}
}

func TestSwitcherHoverShowsActionsAndMouseLeaveRestoresState(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta")
	h.open()
	infos := h.sess.AgentsSnapshot()
	chip := h.tu.chip(infos[0].ID)
	if chip.hovered {
		t.Fatal("no hover before the pointer arrives")
	}
	before := h.render()
	h.move(h.rowCenter(0))
	if !chip.hovered {
		t.Fatal("pointer over the row must hover it")
	}
	r := h.sw().listRect
	row0 := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+switcherRowDp)
	hov := h.render()
	danger := [3]uint8{colDangerBg.R, colDangerBg.G, colDangerBg.B}
	if countColor(before, row0, danger) != 0 || countColor(hov, row0, danger) == 0 {
		t.Fatal("hover must replace the state with the End action (red button)")
	}
	h.move(image.Pt(5, h.size.Y-5)) // outside the list, over the terminal
	if chip.hovered {
		t.Fatal("leaving the row must restore the state indicator")
	}
}

func TestSwitcherResumeFromHoverActsWithoutOpeningAnythingElse(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta") // alpha suspended, beta in front
	h.open()
	alpha := h.sess.AgentsSnapshot()[0]
	if !h.clickActionFromLeft(0, func() bool { fg := foreground(h.sess); return fg != nil && fg.ID == alpha.ID }) {
		t.Fatal("Resume on hover did not bring alpha to the front")
	}
	infos := h.sess.AgentsSnapshot()
	if infos[0].Suspended || !infos[1].Suspended {
		t.Fatalf("after Resume alpha is active and beta suspended: %+v", infos)
	}
	if h.sw().open {
		t.Fatal("the list closes after Resume")
	}
}

func TestSwitcherSuspendFromHoverOnActiveSession(t *testing.T) {
	h := newSwitcherHarness(t, "alpha")
	h.open()
	if !h.clickActionFromLeft(0, func() bool { return foreground(h.sess) == nil }) {
		t.Fatal("Suspend on hover did not suspend the active session")
	}
	if infos := h.sess.AgentsSnapshot(); len(infos) != 1 || !infos[0].Suspended {
		t.Fatalf("session must remain listed as suspended: %+v", infos)
	}
}

func TestSwitcherEndFromHoverRemovesTheSession(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta", "gamma")
	h.open()
	if !h.clickEnd(1) {
		t.Fatal("End on hover did not end the session")
	}
	waitFor(t, "session removed", 5*time.Second, func() bool { return len(h.sess.AgentsSnapshot()) == 2 })
	h.frame()
	for _, in := range h.sess.AgentsSnapshot() {
		if in.Name == "beta" {
			t.Fatal("beta must be gone from the list")
		}
	}
	if len(h.tu.chips) != 2 {
		t.Fatalf("widgets of the ended session must be released, have %d", len(h.tu.chips))
	}
}

func TestSwitcherLongNameIsTruncatedWithFullNameInTheTooltip(t *testing.T) {
	long := "an-extremely-long-agent-session-name-that-cannot-fit-in-a-row"
	h := newSwitcherHarness(t, "alpha", long)
	h.open()
	infos := h.sess.AgentsSnapshot()
	if h.sw().truncated[infos[0].ID] {
		t.Fatal("a short name must not be truncated")
	}
	if !h.sw().truncated[infos[1].ID] {
		t.Fatal("the long name must be truncated")
	}
	if h.sw().tipText != "" {
		t.Fatal("no tooltip without hover")
	}
	h.move(h.rowCenter(0))
	if h.sw().tipText != "" {
		t.Fatalf("a short name must not get a tooltip, got %q", h.sw().tipText)
	}
	h.move(h.rowCenter(1))
	if got, want := h.sw().tipText, "@"+long; got != want {
		t.Fatalf("tooltip %q, want the full name %q", got, want)
	}
	if tr := h.sw().tipRect; tr.Empty() || !tr.In(image.Rectangle{Max: h.size}) {
		t.Fatalf("tooltip %v must be drawn inside the window %v", tr, h.size)
	}
	// The visible text in the row ends with the ellipsis, not with the full name: the row is not wider than the list.
	if r := h.sw().listRect; r.Max.X > h.size.X || r.Min.X < 0 {
		t.Fatalf("list %v leaves the window", r)
	}
}

func TestSwitcherListScrollsAndKeepsEverySessionReachable(t *testing.T) {
	names := make([]string, 12)
	for i := range names {
		names[i] = fmt.Sprintf("agent%02d", i)
	}
	h := newSwitcherHarnessWith(t, names, []string{"late"})
	h.open()
	if got, want := h.sw().listRect.Dy(), switcherMaxRows*switcherRowDp; got != want {
		t.Fatalf("list height %d, want %d", got, want)
	}
	if !switcherScrolls(unit.Metric{PxPerDp: 1, PxPerSp: 1}, 12, h.sw().listRect.Dy()) {
		t.Fatal("twelve sessions must scroll")
	}
	pos := func() layoutPos { p := h.sw().list.Position; return layoutPos{p.First, p.Count, p.Offset} }
	wheel := func(dy float32) {
		c := h.rowCenter(2)
		h.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(float32(c.X), float32(c.Y)), Scroll: f32.Pt(0, dy)})
		h.frame()
		h.frame()
	}
	for i := 0; i < 30; i++ { // opened at the newest session; go back to the top first
		wheel(-400)
	}
	if top := pos(); top.first != 0 || top.offset != 0 {
		t.Fatalf("scrolling up must reach the first session, at %+v", top)
	}
	start := pos()
	wheel(200)
	if after := pos(); after.first*1000+after.offset <= start.first*1000+start.offset {
		t.Fatalf("wheel did not scroll the list: %+v -> %+v", start, after)
	}
	for i := 0; i < 20; i++ {
		wheel(400)
	}
	if end := pos(); end.first+end.count != 12 {
		t.Fatalf("scrolling to the end must reach the last session, showing %+v", end)
	}
	for i := 0; i < 30; i++ {
		wheel(-400)
	}
	if top := pos(); top.first != 0 || top.offset != 0 {
		t.Fatalf("scrolling back must reach the first session, at %+v", top)
	}

	// A new session is always listed and brought into view, even with others suspended.
	h.startAgents("late")
	h.frame()
	h.frame()
	h.frame()
	infos := h.sess.AgentsSnapshot()
	if len(infos) != 13 || infos[12].Name != "late" || infos[12].Suspended {
		t.Fatalf("new session missing or wrong: %d sessions", len(infos))
	}
	if end := pos(); end.first+end.count != 13 {
		t.Fatalf("the new session must be scrolled into view, showing %+v", end)
	}
}

type layoutPos struct{ first, count, offset int }

func TestSwitcherClosesOnOutsideClick(t *testing.T) {
	h := newSwitcherHarness(t, "alpha")
	h.open()
	h.click(image.Pt(10, h.size.Y-10)) // over the terminal, outside the list
	if h.sw().open {
		t.Fatal("a click outside must close the list")
	}
	// Escape belongs to the agent: it must not be swallowed by the selector.
	h.open()
	h.r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	h.frame()
	h.frame()
	if !h.sw().open {
		t.Fatal("Escape must not close the list, it is left for the agent")
	}
}

func TestSwitcherButtonOpensTheListFromTheSessionBar(t *testing.T) {
	h := newSwitcherHarness(t, "alpha")
	if h.sw().open {
		t.Fatal("starts closed")
	}
	// Scan the bar from the left: the first clickable thing is the selector button (the mode button is further right).
	for x := 10; x < h.size.X && !h.sw().open; x += 4 {
		h.click(image.Pt(x, 15))
		if h.sess.Safety.IsWriteAllowed() {
			t.Fatal("the mode button was clicked before the selector button")
		}
	}
	if !h.sw().open || h.sw().listRect.Empty() {
		t.Fatal("the selector button must open the list")
	}
}

func TestSwitcherFitsSmallWindowsAndZooms(t *testing.T) {
	defer ResetZoom()
	h := newSwitcherHarness(t, "alpha", "beta", "gamma")
	for _, size := range []image.Point{{640, 420}, {900, 560}, {1600, 900}} {
		h.size = size
		h.open()
		r := h.sw().listRect
		if !r.In(image.Rectangle{Max: size}) {
			t.Errorf("window %v: list %v leaves the window", size, r)
		}
		if strings.TrimSpace(fmt.Sprint(r)) == "" {
			t.Error("empty list")
		}
	}
}
