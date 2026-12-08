//go:build !windows

package ui

import (
	"errors"
	"image"
	"testing"

	"gioui.org/io/key"

	"github.com/matheusmota/aish/internal/i18n"
)

func TestUniqueAgentNameNumbersFromTheLowestFreeSuffix(t *testing.T) {
	cases := []struct {
		base string
		used []string
		want string
	}{
		{"agy", nil, "agy"},
		{"agy", []string{"agy"}, "agy 1"},
		{"agy", []string{"agy", "agy 1"}, "agy 2"},
		{"agy", []string{"agy", "agy 1", "agy 2"}, "agy 3"},
		{"agy", []string{"agy", "agy 2"}, "agy 1"}, // a freed number is reused
		{"agy", []string{"AGY"}, "agy 1"},          // ignoring case
		{"agy", []string{"claude"}, "agy"},
		{"agy", []string{"revisor", "agy 1"}, "agy"},
	}
	for _, c := range cases {
		if got := uniqueAgentName(c.base, c.used); got != c.want {
			t.Errorf("uniqueAgentName(%q, %v) = %q, want %q", c.base, c.used, got, c.want)
		}
	}
}

func TestSameAgentOpenedThreeTimesGetsNumberedDefaultNames(t *testing.T) {
	h := newSwitcherHarness(t, "agy", "agy", "agy")
	var got, profiles []string
	for _, in := range h.sess.AgentsSnapshot() {
		got = append(got, in.DisplayName)
		profiles = append(profiles, in.Name)
	}
	want := []string{"agy", "agy 1", "agy 2"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("default names %v, want %v", got, want)
		}
		if profiles[i] != "agy" {
			t.Fatalf("profile name must stay %q, got %v", "agy", profiles)
		}
	}
}

func TestEndedSessionNumberIsReusedByTheNextOne(t *testing.T) {
	h := newSwitcherHarness(t, "agy", "agy")
	h.sess.EndAgent(h.sess.AgentsSnapshot()[1].ID) // ends "agy 1"
	waitFor(t, "session ended", 5e9, func() bool { return len(h.sess.AgentsSnapshot()) == 1 })
	h.startAgents("agy")
	infos := h.sess.AgentsSnapshot()
	if len(infos) != 2 || infos[1].DisplayName != "agy 1" {
		t.Fatalf("new session must reuse agy 1, got %+v", infos)
	}
}

func TestDefaultNamesAreIndependentPerConnection(t *testing.T) {
	a := newSwitcherHarness(t, "agy")
	b := newSwitcherHarness(t, "agy")
	if a.sess.AgentsSnapshot()[0].DisplayName != "agy" || b.sess.AgentsSnapshot()[0].DisplayName != "agy" {
		t.Fatal("each connection starts its own numbering")
	}
}

func TestRenameAgentValidatesEmptyAndDuplicateNames(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta")
	infos := h.sess.AgentsSnapshot()
	alpha, beta := infos[0].ID, infos[1].ID

	if err := h.sess.RenameAgent(alpha, "   "); !errors.Is(err, ErrAgentNameEmpty) {
		t.Fatalf("empty name: %v", err)
	}
	if err := h.sess.RenameAgent(alpha, "beta"); !errors.Is(err, ErrAgentNameInUse) {
		t.Fatalf("duplicate name: %v", err)
	}
	if err := h.sess.RenameAgent(alpha, " BETA "); !errors.Is(err, ErrAgentNameInUse) {
		t.Fatalf("duplicate must ignore case and edge spaces: %v", err)
	}
	if got := h.sess.AgentsSnapshot()[0].DisplayName; got != "alpha" {
		t.Fatalf("a refused name must not change anything, got %q", got)
	}
	if err := h.sess.RenameAgent(alpha, "alpha"); err != nil {
		t.Fatalf("keeping its own name must be accepted: %v", err)
	}
	if err := h.sess.RenameAgent(alpha, "  revisor  "); err != nil {
		t.Fatal(err)
	}
	after := h.sess.AgentsSnapshot()
	if after[0].DisplayName != "revisor" || after[0].Name != "alpha" {
		t.Fatalf("renamed to the trimmed name with the profile intact: %+v", after[0])
	}
	if after[0].Suspended != infos[0].Suspended || after[1].ID != beta {
		t.Fatal("renaming must not touch state or the other sessions")
	}
	// The freed name can be used by the other session, and now "alpha" is free.
	if err := h.sess.RenameAgent(beta, "alpha"); err != nil {
		t.Fatalf("a freed name must be usable: %v", err)
	}
	if err := h.sess.RenameAgent(9999, "x"); err == nil {
		t.Fatal("unknown session must fail")
	}
}

func TestRenamedSessionKeepsItsProfileForTheAgentRun(t *testing.T) {
	h := newSwitcherHarness(t, "alpha")
	id := h.sess.AgentsSnapshot()[0].ID
	if err := h.sess.RenameAgent(id, "revisor"); err != nil {
		t.Fatal(err)
	}
	if _, _, running, name, _, _ := h.sess.StatusSnapshot(); !running || name != "revisor" {
		t.Fatalf("the tab shows the display name: running=%v name=%q", running, name)
	}
	if fg := foreground(h.sess); fg == nil || fg.Name != "alpha" {
		t.Fatal("the profile name must not change")
	}
}

// --- double click and the rename field ---

func (h *switcherHarness) listNamePoint(i int) image.Point {
	r := h.sw().listRect
	return image.Pt(r.Min.X+60, r.Min.Y+i*switcherRowDp+switcherRowDp/2)
}

// typeText types s over the current selection of the rename field, as a keyboard or an input method does.
func (h *switcherHarness) typeText(s string) {
	start, end := h.tu.rename.ed.Selection()
	if start > end {
		start, end = end, start
	}
	h.r.Queue(key.EditEvent{Range: key.Range{Start: start, End: end}, Text: s})
	h.frame()
	h.frame()
}

func (h *switcherHarness) press(name key.Name) {
	h.r.Queue(key.Event{Name: name, State: key.Press})
	h.frame()
	h.frame()
}

// openBarRename double clicks along the session bar from the left until the rename field opens in the bar.
func (h *switcherHarness) openBarRename() {
	h.t.Helper()
	for x := 6; x < h.size.X && !h.tu.rename.active; x += 6 {
		h.doubleClick(image.Pt(x, 15))
		if h.sw().open {
			h.t.Fatalf("the selector button was hit at x=%d before the name label", x)
		}
	}
	if !h.tu.rename.active || h.tu.rename.where != renameInBar {
		h.t.Fatal("double click on the name in the session bar must open the rename field there")
	}
	h.frame()
}

func TestSingleClickOnTheNameDoesNotRename(t *testing.T) {
	h := newSwitcherHarness(t, "alpha")
	h.open()
	h.click(h.listNamePoint(0))
	if h.tu.rename.active {
		t.Fatal("a single click must not open the field")
	}
}

func TestDoubleClickOnTheListNameOpensTheFieldAndEnterRenames(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta") // alpha is suspended
	h.open()
	before := h.sess.AgentsSnapshot()
	h.doubleClick(h.listNamePoint(0))
	r := &h.tu.rename
	if !r.editing(before[0].ID, renameInList) {
		t.Fatalf("double click must open the field for the clicked session: %+v", r)
	}
	h.frame()
	if got := r.ed.Text(); got != "alpha" {
		t.Fatalf("the field starts with the current name, got %q", got)
	}
	if sel := r.ed.SelectedText(); sel != "alpha" {
		t.Fatalf("the current name starts selected, got %q", sel)
	}
	h.typeText("revisor")
	h.press(key.NameReturn)
	if r.active {
		t.Fatalf("Enter must confirm and close the field (error %q)", r.err)
	}
	after := h.sess.AgentsSnapshot()
	if after[0].DisplayName != "revisor" || after[0].Name != "alpha" {
		t.Fatalf("renamed session: %+v", after[0])
	}
	if after[0].Suspended != before[0].Suspended || after[1].DisplayName != "beta" || len(after) != 2 {
		t.Fatalf("state and the other sessions must be untouched: %+v", after)
	}
	if !h.sw().open {
		t.Fatal("the list stays open after renaming")
	}
}

func TestEscapeCancelsTheRenameWithoutClosingTheSession(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta")
	h.open()
	before := h.sess.AgentsSnapshot()
	h.doubleClick(h.listNamePoint(1))
	h.frame()
	h.typeText("something else")
	h.press(key.NameEscape)
	if h.tu.rename.active {
		t.Fatal("Esc must close the field")
	}
	after := h.sess.AgentsSnapshot()
	if len(after) != 2 || after[1].DisplayName != "beta" || after[1].Suspended != before[1].Suspended {
		t.Fatalf("Esc must not rename, close or suspend anything: %+v", after)
	}
	if fg := foreground(h.sess); fg == nil || fg.ID != after[1].ID {
		t.Fatal("the session in front must stay in front")
	}
}

func TestRenameRefusesEmptyAndDuplicateNamesAndKeepsTheFieldOpen(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta")
	h.open()
	h.doubleClick(h.listNamePoint(0))
	h.frame()
	r := &h.tu.rename

	h.typeText("")
	r.ed.SetText("   ")
	h.press(key.NameReturn)
	if !r.active || r.err != i18n.T("agent.rename.empty") {
		t.Fatalf("empty name: active=%v err=%q", r.active, r.err)
	}
	h.frame()
	if r.errRect.Empty() {
		t.Fatal("the message must be drawn")
	}

	r.ed.SetText("BETA")
	h.press(key.NameReturn)
	if !r.active || r.err != i18n.T("agent.rename.inuse") {
		t.Fatalf("duplicate name: active=%v err=%q", r.active, r.err)
	}
	if got := h.sess.AgentsSnapshot()[0].DisplayName; got != "alpha" {
		t.Fatalf("a refused name must not apply, got %q", got)
	}

	h.typeText("x") // typing clears the message
	if r.err != "" {
		t.Fatalf("typing must clear the error, got %q", r.err)
	}
	r.ed.SetText("revisor")
	h.press(key.NameReturn)
	if r.active || h.sess.AgentsSnapshot()[0].DisplayName != "revisor" {
		t.Fatalf("a valid name after an error must be accepted (active=%v err=%q)", r.active, r.err)
	}
}

func TestClickOutsideCancelsTheListRename(t *testing.T) {
	h := newSwitcherHarness(t, "alpha")
	h.open()
	h.doubleClick(h.listNamePoint(0))
	h.frame()
	if !h.tu.rename.active {
		t.Fatal("field must be open")
	}
	h.click(image.Pt(10, h.size.Y-10)) // over the terminal: closes the list and the field
	if h.tu.rename.active {
		t.Fatal("a click outside must cancel the rename")
	}
	if got := h.sess.AgentsSnapshot()[0].DisplayName; got != "alpha" {
		t.Fatalf("a cancelled rename must not apply, got %q", got)
	}
}

func TestDoubleClickOnTheSessionBarNameRenamesTheForegroundSession(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta") // beta in front
	h.openBarRename()
	r := &h.tu.rename
	if h.sw().open {
		t.Fatal("renaming in the bar does not open the list")
	}
	front := h.sess.AgentsSnapshot()[1]
	if r.id != front.ID {
		t.Fatal("the bar renames the session in front")
	}
	h.typeText("planner")
	h.press(key.NameReturn)
	if r.active {
		t.Fatalf("Enter must confirm in the bar too (err %q)", r.err)
	}
	if got := h.sess.AgentsSnapshot()[1].DisplayName; got != "planner" {
		t.Fatalf("renamed in the bar: %q", got)
	}
	if _, _, _, title, _, _ := h.sess.StatusSnapshot(); title != "planner" {
		t.Fatalf("the tab title uses the new name, got %q", title)
	}
	// The new name is drawn in the bar again.
	h.frame()
	h.openBarRename()
	if got := r.ed.Text(); got != "planner" {
		t.Fatalf("the field starts with the new name, got %q", got)
	}
}

func TestSessionBarRenameEscapeAndClickOutsideCancel(t *testing.T) {
	h := newSwitcherHarness(t, "alpha")
	h.openBarRename()
	h.typeText("zzz")
	h.press(key.NameEscape)
	if h.tu.rename.active || h.sess.AgentsSnapshot()[0].DisplayName != "alpha" || foreground(h.sess) == nil {
		t.Fatal("Esc cancels the bar rename and keeps the session in front")
	}
	h.openBarRename()
	h.click(image.Pt(10, h.size.Y-10))
	if h.tu.rename.active {
		t.Fatal("a click outside must cancel the bar rename")
	}
	if foreground(h.sess) == nil || h.sess.AgentsSnapshot()[0].DisplayName != "alpha" {
		t.Fatal("cancelling must not touch the session")
	}
}

func TestRenameInTheBarIsRefusedForADuplicateOfAnotherConnectionSession(t *testing.T) {
	h := newSwitcherHarness(t, "alpha", "beta")
	h.openBarRename() // beta
	h.typeText("alpha")
	h.press(key.NameReturn)
	if !h.tu.rename.active || h.tu.rename.err != i18n.T("agent.rename.inuse") {
		t.Fatalf("duplicate in the bar: active=%v err=%q", h.tu.rename.active, h.tu.rename.err)
	}
}
