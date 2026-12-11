package ui

import "time"

const (
	// autoScrollInterval is how often a new frame is requested while the pointer is held outside the text.
	autoScrollInterval = 50 * time.Millisecond
	// autoScrollBaseRate is the speed, in lines per second, for each line of distance from the edge.
	autoScrollBaseRate = 15.0
	// autoScrollMaxDist caps the distance that counts toward the speed (8 lines: up to 120 lines/s).
	autoScrollMaxDist = 8
)

// dragEdge reports whether the pointer at pixel y is above (-1) or below (+1) the text grid, or inside it (0),
// and how many lines away it is (at least 1 when outside). The grid spans rows*cellH pixels starting at padY.
func dragEdge(y, padY, rows, cellH int) (dir, distRows int) {
	if cellH <= 0 {
		return 0, 0
	}
	if y < padY {
		d := (padY - y + cellH - 1) / cellH
		return -1, max(d, 1)
	}
	if bottom := padY + rows*cellH; y >= bottom {
		d := (y-bottom)/cellH + 1
		return 1, d
	}
	return 0, 0
}

// autoScrollLines converts elapsed time into whole lines to scroll, keeping the fraction in carry so the total
// depends only on time and not on how many frames were drawn.
func autoScrollLines(distRows int, elapsed time.Duration, carry float64) (n int, newCarry float64) {
	if distRows <= 0 || elapsed <= 0 {
		return 0, carry
	}
	distRows = min(distRows, autoScrollMaxDist)
	carry += autoScrollBaseRate * float64(distRows) * elapsed.Seconds()
	n = int(carry)
	return n, carry - float64(n)
}
