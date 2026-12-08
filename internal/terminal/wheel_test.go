package terminal

import "testing"

func TestMouseReportingModesTrackProgramRequests(t *testing.T) {
	e := NewEngine(80, 24, 0)
	if tr, sg := e.MouseReporting(); tr || sg {
		t.Fatal("off by default")
	}
	_, _ = e.Write([]byte("\x1b[?1002h\x1b[?1006h"))
	if tr, sg := e.MouseReporting(); !tr || !sg {
		t.Fatalf("tracking %v sgr %v", tr, sg)
	}
	_, _ = e.Write([]byte("\x1b[?1002l\x1b[?1006l"))
	if tr, sg := e.MouseReporting(); tr || sg {
		t.Fatal("must turn off again")
	}
}

func TestWheelBytes(t *testing.T) {
	cases := []struct {
		name              string
		notches, col, row int
		tracking, sgr     bool
		want              string
	}{
		{"sgr up", 2, 4, 9, true, true, "\x1b[<64;5;10M\x1b[<64;5;10M"},
		{"sgr down", -1, 0, 0, true, true, "\x1b[<65;1;1M"},
		{"legacy up", 1, 0, 0, true, false, "\x1b[M" + string([]byte{96, 33, 33})},
		{"arrows up", 1, 3, 3, false, false, "\x1b[A"},
		{"arrows down", -2, 3, 3, false, false, "\x1b[B\x1b[B"},
		{"none", 0, 0, 0, true, true, ""},
	}
	for _, c := range cases {
		if got := string(WheelBytes(c.notches, c.col, c.row, 1, c.tracking, c.sgr)); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
