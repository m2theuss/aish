//go:build !windows

package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/matheusmota/aish/internal/i18n"
	"github.com/matheusmota/aish/internal/settings"
)

func newWheelHarness(t *testing.T) *zoomHarness {
	t.Helper()
	ResetWheelStep()
	t.Cleanup(ResetWheelStep)
	return newZoomHarness(t)
}

func TestWheelLevelTextIsTheSameInBothLanguages(t *testing.T) {
	defer i18n.Set(i18n.EN)
	for _, l := range []i18n.Lang{i18n.EN, i18n.PTBR} {
		i18n.Set(l)
		if got := i18n.T("wheel.level", 3); got != "↕ 3" {
			t.Errorf("%s: %q", l, got)
		}
	}
}

func TestWheelMenuOpensAndAdjustsTheValue(t *testing.T) {
	h := newWheelHarness(t)
	m := &h.app.wheelMenu
	if m.open {
		t.Fatal("the popup starts closed")
	}
	m.levelBtn.Click()
	h.frame()
	if !m.open || m.rect.Empty() {
		t.Fatal("clicking the button opens the popup")
	}
	m.plusBtn.Click()
	h.frame()
	m.plusBtn.Click()
	h.frame()
	if WheelStep() != 3 || !m.open {
		t.Fatalf("plus twice: step %d, open %v", WheelStep(), m.open)
	}
	m.minusBtn.Click()
	h.frame()
	if WheelStep() != 2 {
		t.Fatalf("minus: %d", WheelStep())
	}
}

func TestWheelMenuRespectsTheLimits(t *testing.T) {
	h := newWheelHarness(t)
	m := &h.app.wheelMenu
	m.levelBtn.Click()
	h.frame()
	SetWheelStep(wheelStepMax)
	m.plusBtn.Click()
	h.frame()
	if WheelStep() != wheelStepMax {
		t.Fatalf("above the maximum: %d", WheelStep())
	}
	SetWheelStep(wheelStepMin)
	m.minusBtn.Click()
	h.frame()
	if WheelStep() != wheelStepMin {
		t.Fatalf("below the minimum: %d", WheelStep())
	}
}

func TestWheelMenuAndZoomMenuExcludeEachOther(t *testing.T) {
	h := newWheelHarness(t)
	z, w := &h.app.zoomMenu, &h.app.wheelMenu
	z.levelBtn.Click()
	h.frame()
	w.levelBtn.Click()
	h.frame()
	if z.open || !w.open {
		t.Fatalf("opening the wheel popup closes the zoom menu: zoom %v wheel %v", z.open, w.open)
	}
	z.levelBtn.Click()
	h.frame()
	if !z.open || w.open {
		t.Fatalf("opening the zoom menu closes the wheel popup: zoom %v wheel %v", z.open, w.open)
	}
}

func TestWheelMenuClosesOnOutsideClickKeepingTheValue(t *testing.T) {
	h := newWheelHarness(t)
	m := &h.app.wheelMenu
	SetWheelStep(6)
	m.levelBtn.Click()
	h.frame()
	m.backdrop.Click()
	h.frame()
	if m.open || WheelStep() != 6 {
		t.Fatalf("open %v step %d", m.open, WheelStep())
	}
}

func TestWheelMenuEscClosesAndKeepsTheKeyboardOnTheTerminal(t *testing.T) {
	h := newWheelHarness(t)
	m := &h.app.wheelMenu
	tv := &h.app.tabs[h.app.activeTab].termView
	SetWheelStep(4)
	h.frame()
	if !h.r.Source().Focused(&tv.focusTag) {
		t.Fatal("the terminal starts focused")
	}
	m.levelBtn.Click()
	h.frame()
	h.frame()
	if !m.open || !h.r.Source().Focused(&m.focusTag) || h.r.Source().Focused(&tv.focusTag) {
		t.Logf("open %v popup focused %v terminal focused %v", m.open, h.r.Source().Focused(&m.focusTag), h.r.Source().Focused(&tv.focusTag))
		t.Fatal("while open the popup holds the keyboard, so Esc cannot reach the terminal")
	}
	h.r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	h.frame()
	h.frame()
	h.frame()
	if m.open || WheelStep() != 4 {
		t.Fatalf("Esc closes without changing the value: open %v step %d", m.open, WheelStep())
	}
	if !h.r.Source().Focused(&tv.focusTag) {
		t.Fatal("the terminal gets the keyboard back")
	}
}

func TestWheelMenuCardStaysInsideTheWindowAtEverySize(t *testing.T) {
	h := newWheelHarness(t)
	m := &h.app.wheelMenu
	m.levelBtn.Click()
	for _, size := range []image.Point{{640, 420}, {1100, 700}, {1920, 1080}} {
		for _, z := range []int{60, 100, 250} {
			h.size = size
			termZoom.Store(int32(z))
			h.frame()
			h.frame()
			if !m.open || m.rect.Empty() {
				t.Fatalf("size %v zoom %d: popup not drawn", size, z)
			}
			if !m.rect.In(image.Rectangle{Max: size}) {
				t.Errorf("size %v zoom %d: card %v leaves the window", size, z, m.rect)
			}
		}
	}
}

func TestTopBarRightControlsDoNotOverlapAtTheMinimumWidth(t *testing.T) {
	h := newWheelHarness(t)
	SetWheelStep(10)
	for _, z := range []int{100, 250} {
		termZoom.Store(int32(z))
		h.size = image.Pt(640, 420)
		h.frame()
		h.frame()
		// The controls are laid out left to right in a Flex, which never overlaps children: what can go wrong is the
		// row not fitting. Measure it at the real zoom and compare with the window.
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Source:      h.r.Source(),
			Metric:      zoomMetric(unit.Metric{PxPerDp: 1, PxPerSp: 1}),
			Constraints: layout.Constraints{Max: image.Pt(1<<20, 400)},
			Now:         time.Now(),
		}
		if got := h.app.layoutBarRight(gtx).Size.X; got > h.size.X {
			t.Errorf("zoom %d: right controls need %d px in a %d px window", z, got, h.size.X)
		}
	}
}

func TestLoadSavedWheelStepFallsBackToTheDefault(t *testing.T) {
	dir := t.TempDir()
	if got := loadSavedWheelStep(dir); got != 1 {
		t.Fatalf("no file: %d", got)
	}
	for body, want := range map[string]int{
		`{"wheelLines":7}`: 7, `{"wheelLines":1}`: 1, `{"wheelLines":10}`: 10,
		`{"wheelLines":0}`: 1, `{"wheelLines":11}`: 1, `{"wheelLines":-3}`: 1, `{"wheelLines":2.5}`: 1,
		`{"wheelLines":"abc"}`: 1, `{"wheelLines":"7"}`: 1, `{"wheelLines":null}`: 1,
		`{}`: 1, `{"zoom":150}`: 1, `{not json`: 1, ``: 1,
	} {
		if err := os.WriteFile(filepath.Join(dir, settings.FileName), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := loadSavedWheelStep(dir); got != want {
			t.Errorf("%s: got %d, want %d", body, got, want)
		}
	}
}

func TestWheelStepIsSavedKeepingTheOtherPreferencesAndRestoredByANewApp(t *testing.T) {
	h := newWheelHarness(t)
	dir := h.app.paths.Dir
	defer i18n.Set(i18n.EN)
	termZoom.Store(140)
	h.app.FlushZoom()
	h.app.langBtn.Click()
	h.frame()
	h.app.FlushWheelStep() // unchanged: nothing is written
	if _, ok := settings.GetInt(dir, "wheelLines"); ok {
		t.Fatal("an unchanged value must not be written")
	}
	for i := 0; i < 6; i++ { // a quick burst writes once, after it stops
		SetWheelStep(WheelStep() + 1)
		h.frame()
	}
	waitFor(t, "wheel step saved", 3*time.Second, func() bool {
		n, ok := settings.GetInt(dir, "wheelLines")
		return ok && n == 7
	})
	if n, ok := settings.GetInt(dir, "zoom"); !ok || n != 140 {
		t.Fatalf("zoom must stay in the file: %d %v", n, ok)
	}
	if i18n.LoadPreference(dir) == i18n.EN {
		t.Fatal("the language must stay in the file")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, settings.FileName)); strings.Contains(strings.ToLower(string(b)), "password") {
		t.Fatalf("no secrets in the settings file: %s", b)
	}
	ResetWheelStep()
	app2 := NewApp(h.app.paths, h.app.catalog, h.app.profiles, h.app.vault)
	if WheelStep() != 7 || app2.wheelSave.saved != 7 {
		t.Fatalf("a new app restores 7 and counts it as saved: %d %d", WheelStep(), app2.wheelSave.saved)
	}
}

func TestFlushWheelStepSavesAPendingChange(t *testing.T) {
	h := newWheelHarness(t)
	SetWheelStep(5)
	h.app.FlushWheelStep()
	if n, ok := settings.GetInt(h.app.paths.Dir, "wheelLines"); !ok || n != 5 {
		t.Fatalf("flush must save right away: %d %v", n, ok)
	}
}

func (h *zoomHarness) realClick(x, y int) {
	p := f32.Pt(float32(x), float32(y))
	h.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Position: p, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
	h.frame()
	h.frame()
}

func TestWheelMenuClosesOnRealClickOutside(t *testing.T) {
	h := newWheelHarness(t)
	m := &h.app.wheelMenu
	m.levelBtn.Click()
	h.frame()
	h.frame()
	if !m.open {
		t.Fatal("not open")
	}
	h.realClick(300, 300)
	if m.open {
		t.Fatal("a real click outside the card must close the popup")
	}
}

func TestWheelMenuClosesOnRealClickOnTheButtonAndShowsItsExplanation(t *testing.T) {
	h := newWheelHarness(t)
	m := &h.app.wheelMenu
	m.levelBtn.Click()
	h.frame()
	h.frame()
	// the button sits in the top bar, under the backdrop: clicking it again closes the popup
	h.realClick(h.size.X-110, 18)
	if m.open {
		t.Fatal("a real click on the top bar must close the popup")
	}
	defer i18n.Set(i18n.EN)
	for l, want := range map[i18n.Lang]string{i18n.EN: "Lines per scroll", i18n.PTBR: "Linhas por rolagem"} {
		i18n.Set(l)
		if got := i18n.T("wheel.menu.title"); got != want {
			t.Errorf("%s: %q", l, got)
		}
	}
}
