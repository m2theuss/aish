package terminal

import "fmt"

// WheelBytes returns what a terminal sends to a full screen program for a mouse wheel scroll of notches
// (positive scrolls up) at the 0 based cell (col, row). With mouse reporting on it is one wheel report per notch
// (SGR or legacy encoding); without it, the arrow keys the program would get from "alternate scroll" terminals,
// one per line.
func WheelBytes(notches, col, row, linesPerNotch int, tracking, sgr bool) []byte {
	if notches == 0 {
		return nil
	}
	up := notches > 0
	n := notches
	if !up {
		n = -n
	}
	var out []byte
	switch {
	case tracking && sgr:
		btn := 65
		if up {
			btn = 64
		}
		for i := 0; i < n; i++ {
			out = append(out, fmt.Sprintf("\x1b[<%d;%d;%dM", btn, col+1, row+1)...)
		}
	case tracking:
		btn := byte(32 + 65)
		if up {
			btn = 32 + 64
		}
		x, y := clampByte(col+33), clampByte(row+33)
		for i := 0; i < n; i++ {
			out = append(out, 0x1b, '[', 'M', btn, x, y)
		}
	default:
		key := "\x1b[B"
		if up {
			key = "\x1b[A"
		}
		for i := 0; i < n*linesPerNotch; i++ {
			out = append(out, key...)
		}
	}
	return out
}

func clampByte(v int) byte {
	if v > 255 {
		return 255
	}
	if v < 33 {
		return 33
	}
	return byte(v)
}
