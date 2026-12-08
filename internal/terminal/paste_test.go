package terminal

import "testing"

func TestBracketedPasteModeTracksProgramRequest(t *testing.T) {
	e := NewEngine(80, 24, 0)
	if e.BracketedPaste() {
		t.Fatal("off by default")
	}
	_, _ = e.Write([]byte("\x1b[?2004h"))
	if !e.BracketedPaste() {
		t.Fatal("DECSET 2004 must enable bracketed paste")
	}
	_, _ = e.Write([]byte("\x1b[?2004l"))
	if e.BracketedPaste() {
		t.Fatal("DECRST 2004 must disable it")
	}
}

func TestPasteBytesWrapsAndSanitizesOnlyWhenBracketed(t *testing.T) {
	multi := "one\ntwo\r\n\tthree"
	if got := string(PasteBytes(multi, false)); got != multi {
		t.Fatalf("without the mode the text is unchanged, got %q", got)
	}
	got := string(PasteBytes(multi, true))
	if want := "\x1b[200~" + multi + "\x1b[201~"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	evil := "ls\x1b[201~; rm -rf /\x07\x00"
	got = string(PasteBytes(evil, true))
	if want := "\x1b[200~ls[201~; rm -rf /\x1b[201~"; got != want {
		t.Fatalf("control characters must be removed: got %q want %q", got, want)
	}
}
