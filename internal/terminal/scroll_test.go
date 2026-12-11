package terminal

import (
	"fmt"
	"strings"
	"testing"
)

func writeLines(e *Engine, from, to int) {
	var b strings.Builder
	for i := from; i < to; i++ {
		fmt.Fprintf(&b, "line %d\r\n", i)
	}
	_, _ = e.Write([]byte(b.String()))
}

// topVisible returns the first visible line of the viewport.
func topVisible(e *Engine) string {
	snap := e.Snapshot()
	for _, row := range snap.Lines {
		var sb strings.Builder
		for _, c := range row {
			sb.WriteString(c.Content)
		}
		if s := strings.TrimSpace(sb.String()); s != "" {
			return s
		}
	}
	return ""
}

func TestReadingPositionStaysPutWhenNewOutputArrives(t *testing.T) {
	e := NewEngine(80, 24, 0)
	writeLines(e, 0, 200)
	e.ScrollLines(40)
	before := topVisible(e)
	writeLines(e, 200, 260)
	if after := topVisible(e); after != before {
		t.Fatalf("new output moved the line being read: %q -> %q", before, after)
	}
	if e.ScrollOffset() <= 40 {
		t.Fatalf("offset must grow with the history, got %d", e.ScrollOffset())
	}
}

func TestStaysAtBottomWhenNotScrolled(t *testing.T) {
	e := NewEngine(80, 24, 0)
	writeLines(e, 0, 100)
	writeLines(e, 100, 150)
	if e.ScrollOffset() != 0 {
		t.Fatalf("live view must keep following the output, offset %d", e.ScrollOffset())
	}
}

func TestScrollAnchorClampsWhenHistoryIsFull(t *testing.T) {
	e := NewEngine(80, 24, 50)
	writeLines(e, 0, 120)
	e.ScrollLines(1000)
	writeLines(e, 120, 400)
	if e.ScrollOffset() > e.ScrollbackLen() {
		t.Fatalf("offset %d beyond history %d", e.ScrollOffset(), e.ScrollbackLen())
	}
}

func TestScrollAndBackToBottomKeepsHistory(t *testing.T) {
	e := NewEngine(80, 24, 0)
	writeLines(e, 0, 300)
	n := e.ScrollbackLen()
	e.ScrollLines(100)
	e.ScrollToBottom()
	if e.ScrollOffset() != 0 || e.ScrollbackLen() != n {
		t.Fatalf("history lost: offset %d, scrollback %d (was %d)", e.ScrollOffset(), e.ScrollbackLen(), n)
	}
	e.ScrollLines(10)
	if e.ScrollOffset() != 10 {
		t.Fatalf("history must remain reachable, offset %d", e.ScrollOffset())
	}
}

func TestAlternateScreenNeverScrollsHistory(t *testing.T) {
	e := NewEngine(80, 24, 0)
	writeLines(e, 0, 100)
	_, _ = e.Write([]byte("\x1b[?1049h"))
	e.ScrollLines(20)
	if e.ScrollOffset() != 0 {
		t.Fatalf("alternate screen must not scroll the shell history, offset %d", e.ScrollOffset())
	}
}

func TestReadingPositionStaysPutWhenHistoryIsFull(t *testing.T) {
	e := NewEngine(80, 24, 2000) // same limit as agent sessions
	writeLines(e, 0, 3000)       // output larger than the history: the ring is already full
	if e.ScrollbackLen() != 2000 {
		t.Fatalf("history must be capped at 2000 lines, got %d", e.ScrollbackLen())
	}
	e.ScrollLines(300)
	before := topVisible(e)
	writeLines(e, 3000, 3200) // 200 new lines, 200 old lines dropped from the far end
	if after := topVisible(e); after != before {
		t.Fatalf("line being read moved with a full history: %q -> %q", before, after)
	}
	if e.ScrollbackLen() != 2000 {
		t.Fatalf("history must stay capped at 2000, got %d", e.ScrollbackLen())
	}
}

func TestFullHistoryKeepsNewestLinesAndDropsOnlyTheOldest(t *testing.T) {
	e := NewEngine(80, 24, 2000)
	writeLines(e, 0, 5000)
	e.ScrollLines(10000) // as far up as the history goes
	if got, want := topVisible(e), "line 2977"; got != want {
		t.Fatalf("oldest kept line = %q, want %q (5000 written, 23 on screen plus the cursor row, 2000 kept)", got, want)
	}
	e.ScrollToBottom()
	e.ScrollLines(1)
	if e.ScrollOffset() != 1 {
		t.Fatalf("history not reachable after returning to the end: %d", e.ScrollOffset())
	}
}

func TestReadingPositionClampsAtOldestLineWhenItIsDropped(t *testing.T) {
	e := NewEngine(80, 24, 100)
	writeLines(e, 0, 300)
	e.ScrollLines(10000) // reading the very oldest kept line
	writeLines(e, 300, 400)
	if e.ScrollOffset() != e.ScrollbackLen() {
		t.Fatalf("a dropped line leaves the view on the oldest kept one: offset %d history %d", e.ScrollOffset(), e.ScrollbackLen())
	}
}

func TestSelectionStaysOnTextWhenFullHistoryDropsLines(t *testing.T) {
	e := NewEngine(80, 24, 100)
	writeLines(e, 0, 300)
	e.ScrollLines(50)
	e.StartSelection(0, 5)
	e.UpdateSelection(79, 7)
	before := e.SelectedText()
	if strings.Count(before, "\n") != 2 {
		t.Fatalf("expected a three line selection, got %q", before)
	}
	writeLines(e, 300, 350) // 50 lines pushed: the ring is full and drops the 50 oldest
	if after := e.SelectedText(); after != before {
		t.Fatalf("selection slid with the full history: %q -> %q", before, after)
	}
	if !e.HasSelection() {
		t.Fatal("selection must still be active")
	}
}

func TestSelectionDroppedEntirelyIsCleared(t *testing.T) {
	e := NewEngine(80, 24, 100)
	writeLines(e, 0, 300)
	e.ScrollLines(10000)
	e.StartSelection(0, 2)
	e.UpdateSelection(79, 4)
	if e.SelectedText() == "" {
		t.Fatal("selection must exist before new output")
	}
	writeLines(e, 300, 500) // far more than the 100 kept lines
	if e.HasSelection() || e.SelectedText() != "" {
		t.Fatalf("a selection whose lines were all dropped must go away, got %q", e.SelectedText())
	}
}

func TestSelectionPartiallyDroppedStartsAtOldestKeptLine(t *testing.T) {
	e := NewEngine(80, 24, 100)
	writeLines(e, 0, 300)
	e.ScrollLines(10000)
	e.StartSelection(0, 0)
	e.UpdateSelection(79, 10)
	writeLines(e, 300, 305) // five oldest lines drop
	got := e.SelectedText()
	if !e.HasSelection() || got == "" {
		t.Fatal("part of the selection remains, it must stay active")
	}
	lines := strings.Split(got, "\n")
	if len(lines) != 6 {
		t.Fatalf("expected the 6 surviving lines, got %d: %q", len(lines), got)
	}
	e.ScrollLines(10000)
	if first := topVisible(e); lines[0] != first {
		t.Fatalf("selection must start at the oldest kept line %q, starts at %q", first, lines[0])
	}
}

func TestClearHistoryRemovesSelectionInsideIt(t *testing.T) {
	e := NewEngine(80, 24, 100)
	writeLines(e, 0, 200)
	e.ScrollLines(30)
	e.StartSelection(0, 2)
	e.UpdateSelection(79, 4)
	if e.SelectedText() == "" {
		t.Fatal("selection must exist before clearing")
	}
	_, _ = e.Write([]byte("\x1b[3J"))
	if e.HasSelection() || e.SelectedText() != "" {
		t.Fatalf("clearing the history must undo a selection that was in it, got %q", e.SelectedText())
	}
}

func TestSelectionExtendsAcrossScrolledHistory(t *testing.T) {
	e := NewEngine(80, 24, 0)
	writeLines(e, 0, 400)
	e.StartSelection(0, 23)
	e.ScrollLines(100)
	e.UpdateSelection(0, 0)
	got := e.SelectedText()
	lines := strings.Split(got, "\n")
	if len(lines) <= 24 {
		t.Fatalf("selection must be longer than the screen, got %d lines", len(lines))
	}
	if want := topVisible(e); lines[0] != want {
		t.Fatalf("selection must start at the top of the scrolled view %q, got %q", want, lines[0])
	}
}
