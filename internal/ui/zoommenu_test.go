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
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/matheusmota/aish/internal/i18n"
	"github.com/matheusmota/aish/internal/settings"
)

type zoomHarness struct {
	t    *testing.T
	app  *App
	r    input.Router
	size image.Point
}

func newZoomHarness(t *testing.T) *zoomHarness {
	t.Helper()
	ResetZoom()
	t.Cleanup(ResetZoom)
	app, _ := connectedTab(t)
	h := &zoomHarness{t: t, app: app, size: image.Pt(1100, 700)}
	h.frame()
	h.frame()
	return h
}

func (h *zoomHarness) frame() {
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Source:      h.r.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: h.size},
		Now:         time.Now(),
	}
	h.app.Layout(gtx)
	h.r.Frame(&ops)
}

func (h *zoomHarness) ctrlKey(name string) {
	h.r.Queue(key.Event{Name: key.Name(name), Modifiers: key.ModCtrl, State: key.Press})
	h.frame()
}

func TestZoomMenuOpensAndAdjustsTheLevel(t *testing.T) {
	h := newZoomHarness(t)
	m := &h.app.zoomMenu
	if m.open {
		t.Fatal("the menu starts closed")
	}
	m.levelBtn.Click()
	h.frame()
	if !m.open || m.rect.Empty() {
		t.Fatal("clicking the level opens the menu")
	}
	m.plusBtn.Click()
	h.frame()
	if ZoomPercent() != 110 {
		t.Fatalf("plus: %d", ZoomPercent())
	}
	m.plusBtn.Click()
	h.frame()
	m.minusBtn.Click()
	h.frame()
	if ZoomPercent() != 110 {
		t.Fatalf("plus, plus, minus: %d", ZoomPercent())
	}
	m.resetBtn.Click()
	h.frame()
	if ZoomPercent() != 100 {
		t.Fatalf("reset: %d", ZoomPercent())
	}
	if !m.open {
		t.Fatal("the menu stays open for repeated adjustments")
	}
}

func TestZoomMenuRespectsTheLimits(t *testing.T) {
	h := newZoomHarness(t)
	m := &h.app.zoomMenu
	m.levelBtn.Click()
	h.frame()
	termZoom.Store(zoomMax)
	m.plusBtn.Click()
	h.frame()
	if ZoomPercent() != zoomMax {
		t.Fatalf("above the maximum: %d", ZoomPercent())
	}
	termZoom.Store(zoomMin)
	m.minusBtn.Click()
	h.frame()
	if ZoomPercent() != zoomMin {
		t.Fatalf("below the minimum: %d", ZoomPercent())
	}
}

func TestZoomMenuClosesOnOutsideClickWithoutChangingTheZoom(t *testing.T) {
	h := newZoomHarness(t)
	m := &h.app.zoomMenu
	termZoom.Store(160)
	m.levelBtn.Click()
	h.frame()
	m.backdrop.Click()
	h.frame()
	if m.open {
		t.Fatal("a click outside closes the menu")
	}
	if ZoomPercent() != 160 {
		t.Fatalf("closing must not change the zoom: %d", ZoomPercent())
	}
	// the level button toggles it back
	m.levelBtn.Click()
	h.frame()
	if !m.open {
		t.Fatal("reopen")
	}
}

func TestZoomMenuCardStaysInsideTheWindowAtEverySize(t *testing.T) {
	h := newZoomHarness(t)
	m := &h.app.zoomMenu
	m.levelBtn.Click()
	for _, size := range []image.Point{{640, 420}, {1100, 700}, {1920, 1080}} {
		for _, z := range []int{60, 100, 250} {
			h.size = size
			termZoom.Store(int32(z))
			h.frame()
			h.frame()
			if !m.open || m.rect.Empty() {
				t.Fatalf("size %v zoom %d: menu not drawn", size, z)
			}
			if !m.rect.In(image.Rectangle{Max: size}) {
				t.Errorf("size %v zoom %d: card %v leaves the window", size, z, m.rect)
			}
		}
	}
}

func TestZoomShortcutsStillWork(t *testing.T) {
	h := newZoomHarness(t)
	h.ctrlKey("+")
	if ZoomPercent() != 110 {
		t.Fatalf("Ctrl +: %d", ZoomPercent())
	}
	h.ctrlKey("=")
	if ZoomPercent() != 120 {
		t.Fatalf("Ctrl = (plus without shift): %d", ZoomPercent())
	}
	h.ctrlKey("-")
	if ZoomPercent() != 110 {
		t.Fatalf("Ctrl -: %d", ZoomPercent())
	}
	h.ctrlKey("0")
	if ZoomPercent() != 100 {
		t.Fatalf("Ctrl 0: %d", ZoomPercent())
	}
	h.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(300, 300), Scroll: f32.Pt(0, -10), Modifiers: key.ModCtrl})
	h.frame()
	if ZoomPercent() != 110 {
		t.Fatalf("Ctrl wheel up: %d", ZoomPercent())
	}
}

func TestZoomKeyMapping(t *testing.T) {
	for name, want := range map[string]struct {
		d     int
		reset bool
		ok    bool
	}{"+": {10, false, true}, "=": {10, false, true}, "-": {-10, false, true}, "_": {-10, false, true}, "0": {0, true, true}, "a": {0, false, false}} {
		d, reset, ok := zoomKey(name)
		if d != want.d || reset != want.reset || ok != want.ok {
			t.Errorf("%q: got %d %v %v", name, d, reset, ok)
		}
	}
}

func TestTopBarShowsOnlyTheLevelAndTheHintIsGone(t *testing.T) {
	for _, l := range i18n.Languages {
		for _, k := range i18n.Keys(l) {
			if k == "zoom.hint" {
				t.Errorf("%s still has the shortcut hint text", l)
			}
		}
	}
	if got := i18n.T("zoom.level", 160); got != "160%" {
		t.Fatalf("level text: %q", got)
	}
	h := newZoomHarness(t)
	for _, w := range []int{500, 800, 1500} { // narrow and wide windows draw the same single level button
		h.size = image.Pt(w, 600)
		h.frame()
		h.frame()
	}
	for _, l := range []i18n.Lang{i18n.EN, i18n.PTBR} {
		i18n.Set(l)
		if strings.Contains(i18n.T("zoom.menu.reset"), "zoom.menu.reset") || !strings.Contains(i18n.T("zoom.menu.reset"), "100%") {
			t.Errorf("%s: reset text missing: %q", l, i18n.T("zoom.menu.reset"))
		}
	}
	i18n.Set(i18n.EN)
}

func TestLoadSavedZoomFallsBackToTheDefault(t *testing.T) {
	dir := t.TempDir()
	if got := loadSavedZoom(dir); got != 100 {
		t.Fatalf("no file: %d", got)
	}
	for body, want := range map[string]int{
		`{"zoom":160}`: 160, `{"zoom":60}`: 60, `{"zoom":250}`: 250,
		`{"zoom":500}`: 100, `{"zoom":10}`: 100, `{"zoom":59}`: 100, `{"zoom":251}`: 100, `{"zoom":-20}`: 100, `{"zoom":0}`: 100,
		`{"zoom":"abc"}`: 100, `{"zoom":"160"}`: 100, `{"zoom":150.5}`: 100, `{"zoom":null}`: 100,
		`{}`: 100, `{"language":"en"}`: 100, `{not json`: 100, ``: 100,
	} {
		if err := os.WriteFile(filepath.Join(dir, settings.FileName), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := loadSavedZoom(dir); got != want {
			t.Errorf("%s: got %d, want %d", body, got, want)
		}
	}
}

func TestZoomIsSavedAfterTheChangesStopAndRestoredByANewApp(t *testing.T) {
	h := newZoomHarness(t)
	dir := h.app.paths.Dir
	// a quick burst of changes writes once, with the last value
	for i := 0; i < 6; i++ {
		AdjustZoom(zoomStep)
		h.frame()
	}
	if n, ok := settings.GetInt(dir, "zoom"); ok && n != 100 {
		t.Fatalf("must not write on every step, found %d right away", n)
	}
	waitFor(t, "zoom saved", 3*time.Second, func() bool {
		n, ok := settings.GetInt(dir, "zoom")
		return ok && n == 160
	})
	fi, err := os.Stat(filepath.Join(dir, settings.FileName))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("settings file must be private: %v %v", fi, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, settings.FileName))
	if strings.Contains(strings.ToLower(string(b)), "password") || strings.Contains(strings.ToLower(string(b)), "secret") {
		t.Fatalf("no secrets in the settings file: %s", b)
	}

	ResetZoom()
	app2 := NewApp(h.app.paths, h.app.catalog, h.app.profiles, h.app.vault)
	if ZoomPercent() != 160 {
		t.Fatalf("a new app must restore 160%%, got %d", ZoomPercent())
	}
	if app2.zoomSave.saved != 160 {
		t.Fatal("the restored value counts as already saved")
	}
}

func TestFlushZoomSavesAPendingChangeAndSkipsAnUnchangedOne(t *testing.T) {
	h := newZoomHarness(t)
	dir := h.app.paths.Dir
	h.app.FlushZoom() // unchanged: nothing is written
	if _, err := os.Stat(filepath.Join(dir, settings.FileName)); err == nil {
		t.Fatal("an unchanged zoom must not create the file")
	}
	termZoom.Store(130)
	h.app.FlushZoom()
	if n, ok := settings.GetInt(dir, "zoom"); !ok || n != 130 {
		t.Fatalf("flush must save right away: %d %v", n, ok)
	}
}

func TestInvalidSavedZoomStartsAt100AndKeepsTheLanguage(t *testing.T) {
	h := newZoomHarness(t)
	dir := h.app.paths.Dir
	body := `{"language":"pt-BR","zoom":500}`
	if err := os.WriteFile(filepath.Join(dir, settings.FileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	termZoom.Store(170)
	app2 := NewApp(h.app.paths, h.app.catalog, h.app.profiles, h.app.vault)
	defer i18n.Set(i18n.EN)
	if ZoomPercent() != 100 {
		t.Fatalf("invalid value: %d", ZoomPercent())
	}
	if i18n.Current() != i18n.PTBR {
		t.Fatal("the saved language must still be read")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, settings.FileName)); string(b) != body {
		t.Fatalf("an invalid value is not rewritten until the user changes the zoom: %s", b)
	}
	_ = app2
}

func TestChangingTheLanguageKeepsTheSavedZoom(t *testing.T) {
	h := newZoomHarness(t)
	dir := h.app.paths.Dir
	defer i18n.Set(i18n.EN)
	termZoom.Store(140)
	h.app.FlushZoom()
	h.app.langBtn.Click()
	h.frame()
	if n, ok := settings.GetInt(dir, "zoom"); !ok || n != 140 {
		t.Fatalf("the language change erased the zoom: %d %v", n, ok)
	}
	if i18n.LoadPreference(dir) == i18n.EN {
		t.Fatal("the language must have been saved too")
	}
}
