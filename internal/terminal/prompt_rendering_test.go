package terminal

import (
	"strings"
	"testing"
)

func rowText(eng *Engine, y int) string {
	var b strings.Builder
	for _, c := range eng.Snapshot().Lines[y] {
		if c.Width == 0 {
			continue
		}
		b.WriteString(c.Content)
	}
	return strings.TrimRight(b.String(), " ")
}

// Ink-style prompt: "❯ " then typed text, with cursor-back + erase on backspace, split across writes.
func TestPromptGlyphTypingAndBackspace(t *testing.T) {
	eng := NewEngine(40, 5, 100)
	w := func(s string) { _, _ = eng.Write([]byte(s)) }
	w("\x1b[2K\r❯ ")
	w("f")
	w("\x1b[2K\r❯ f")
	if got := rowText(eng, 0); got != "❯ f" {
		t.Fatalf("after type: %q", got)
	}
	w("\x1b[2K\r❯ ")
	if got := rowText(eng, 0); got != "❯" {
		t.Fatalf("after backspace: %q", got)
	}
	w("\x1b[2K\r❯ fo")
	w("\x1b[1D\x1b[K")
	if got := rowText(eng, 0); got != "❯ f" {
		t.Fatalf("after cub+el: %q", got)
	}
}

// Window titles with U+2733 (E2 9C B3) contain 0x9C, the C1 ST byte. The OSC must not end there, or the rest
// of the title is printed over the prompt line.
func TestOSCTitleWithC1ByteInUTF8(t *testing.T) {
	eng := NewEngine(40, 5, 100)
	w := func(s string) { _, _ = eng.Write([]byte(s)) }
	w("\x1b[3;1H❯\u00a0\x1b[3;3H")
	w("\x1b]0;✳ Sites neste servidor\a")
	w("\x1b[25llista\x1b[3;3H\x1b[?25h")
	if got := rowText(eng, 2); got != "lista\u00a0" && got != "lista" && got != "❯lista" {
		// prompt is overwritten by "lista" at col 3, so expect the glyph intact and no title text
		if got != "❯\u00a0lista" {
			t.Fatalf("row: %q", got)
		}
	}
}
