package ui

import (
	"testing"

	"gioui.org/unit"
)

func TestSessionColorIsStableDistinctAndAvoidsStateColors(t *testing.T) {
	seen := map[[4]uint8]bool{}
	for id := 0; id < len(sessionPalette); id++ {
		c := sessionColor(id)
		if c != sessionColor(id) {
			t.Fatalf("color of %d changed between calls", id)
		}
		if c == colReadOnly || c == colWriteMode {
			t.Fatalf("session %d uses a state color", id)
		}
		k := [4]uint8{c.R, c.G, c.B, c.A}
		if seen[k] {
			t.Fatalf("session %d repeats a color inside the palette", id)
		}
		seen[k] = true
	}
	if sessionColor(1) != sessionColor(1+len(sessionPalette)) {
		t.Fatal("palette must wrap around")
	}
	if c := sessionColor(-3); c == colReadOnly || c == colWriteMode {
		t.Fatal("negative ids must map inside the palette")
	}
}

func TestStateColorsGreenActiveYellowSuspended(t *testing.T) {
	if stateColor(false) != colReadOnly {
		t.Fatal("active must be green")
	}
	if stateColor(true) != colWriteMode {
		t.Fatal("suspended must be yellow")
	}
}

func TestSwitcherListHeightForOneTwoThreeAndManySessions(t *testing.T) {
	m := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	row := switcherRowDp
	for n, want := range map[int]int{0: 0, 1: row, 2: 2 * row, 3: 3 * row, 8: 8 * row, 9: 8 * row, 40: 8 * row} {
		if got := switcherListHeight(m, n, 2000); got != want {
			t.Errorf("%d sessions: height %d, want %d", n, got, want)
		}
	}
	if switcherScrolls(m, 3, switcherListHeight(m, 3, 2000)) {
		t.Error("three sessions must not scroll")
	}
	if !switcherScrolls(m, 9, switcherListHeight(m, 9, 2000)) {
		t.Error("nine sessions must scroll")
	}
}

func TestSwitcherListNeverShowsHalfARowAndFitsTheWindow(t *testing.T) {
	m := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	row := switcherRowDp
	h := switcherListHeight(m, 8, row*3+10)
	if h != 3*row {
		t.Fatalf("height %d, want %d (whole rows only)", h, 3*row)
	}
	if got := switcherListHeight(m, 5, row); got != row {
		t.Fatalf("one row of room gives %d", got)
	}
	for _, zoom := range []float32{1, 1.5, 2.5} {
		mz := unit.Metric{PxPerDp: zoom, PxPerSp: zoom}
		for _, avail := range []int{50, 300, 900} {
			if got := switcherListHeight(mz, 8, avail); got > avail {
				t.Errorf("zoom %v avail %d: height %d overflows", zoom, avail, got)
			}
		}
	}
}

func TestSwitcherListWidthFitsSmallWindows(t *testing.T) {
	m := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	if got := switcherListWidth(m, 1920); got != switcherWidthDp {
		t.Fatalf("wide window width %d", got)
	}
	if got := switcherListWidth(m, minWindowWDp); got != switcherWidthDp {
		t.Fatalf("minimum window width %d", got)
	}
	if got := switcherListWidth(m, 250); got < switcherMinDp {
		t.Fatalf("below the minimum: %d", got)
	}
}

func TestSwitcherScrollTargetShowsNewestThenForeground(t *testing.T) {
	infos := []AgentInfo{{ID: 1, Suspended: true}, {ID: 2, Foreground: true}, {ID: 3, Suspended: true}}
	if got := switcherScrollTarget(infos, 2); got != 2 {
		t.Fatalf("new session must be in view, target %d", got)
	}
	if got := switcherScrollTarget(infos, 3); got != 1 {
		t.Fatalf("without growth the foreground session, target %d", got)
	}
	if got := switcherScrollTarget(nil, 0); got != 0 {
		t.Fatalf("empty target %d", got)
	}
}
