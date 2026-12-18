package ui

import (
	"testing"
	"time"
)

func TestDragEdge(t *testing.T) {
	const padY, rows, cellH = 6, 10, 20
	bottom := padY + rows*cellH
	cases := []struct {
		name      string
		y         int
		dir, dist int
	}{
		{"first pixel of the grid", padY, 0, 0},
		{"inside", 100, 0, 0},
		{"last pixel of the grid", bottom - 1, 0, 0},
		{"one pixel above", padY - 1, -1, 1},
		{"one line above", padY - cellH, -1, 1},
		{"just over one line above", padY - cellH - 1, -1, 2},
		{"far above, outside the window", -500, -1, (padY + 500 + cellH - 1) / cellH},
		{"first pixel below", bottom, 1, 1},
		{"last pixel of first line below", bottom + cellH - 1, 1, 1},
		{"second line below", bottom + cellH, 1, 2},
	}
	for _, c := range cases {
		dir, dist := dragEdge(c.y, padY, rows, cellH)
		if dir != c.dir || dist != c.dist {
			t.Errorf("%s: dragEdge(%d) = (%d, %d), want (%d, %d)", c.name, c.y, dir, dist, c.dir, c.dist)
		}
	}
}

func TestAutoScrollLinesSpeedGrowsWithDistanceAndSaturates(t *testing.T) {
	rate := func(dist int) int {
		n, _ := autoScrollLines(dist, time.Second, 0)
		return n
	}
	if !(rate(1) < rate(2) && rate(2) < rate(5)) {
		t.Fatalf("speed must grow with the distance: %d %d %d", rate(1), rate(2), rate(5))
	}
	if rate(autoScrollMaxDist) != rate(autoScrollMaxDist*10) {
		t.Fatalf("speed must saturate at the cap: %d vs %d", rate(autoScrollMaxDist), rate(autoScrollMaxDist*10))
	}
	if n, _ := autoScrollLines(0, time.Second, 0); n != 0 {
		t.Fatalf("no distance, no scroll, got %d", n)
	}
}

func TestAutoScrollLinesIsFrameRateIndependent(t *testing.T) {
	one, _ := autoScrollLines(3, 2*time.Second, 0)
	total, carry := 0, 0.0
	for i := 0; i < 200; i++ {
		var n int
		n, carry = autoScrollLines(3, 10*time.Millisecond, carry)
		total += n
	}
	if diff := total - one; diff < -1 || diff > 1 {
		t.Fatalf("200 small frames scrolled %d lines, one big frame %d", total, one)
	}
}

func TestHistoryWheelMovesTheConfiguredLinesPerEventWhateverTheDelta(t *testing.T) {
	t.Cleanup(ResetWheelStep)
	for _, step := range []int{1, 7} {
		SetWheelStep(step)
		for _, dy := range []float32{-1, -10, -120, -500} {
			if got := historyWheelLines(dy); got != step {
				t.Errorf("step %d: historyWheelLines(%v) = %d, want %d", step, dy, got, step)
			}
			if got := historyWheelLines(-dy); got != -step {
				t.Errorf("step %d: historyWheelLines(%v) = %d, want %d", step, -dy, got, -step)
			}
			if got := wheelDirection(dy); got != 1 {
				t.Errorf("wheelDirection(%v) = %d, want 1", dy, got)
			}
			if got := wheelDirection(-dy); got != -1 {
				t.Errorf("wheelDirection(%v) = %d, want -1", -dy, got)
			}
		}
		if historyWheelLines(0) != 0 || wheelDirection(0) != 0 {
			t.Error("no delta, no scroll")
		}
	}
}
