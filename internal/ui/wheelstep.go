package ui

import (
	"sync/atomic"

	"github.com/matheusmota/aish/internal/settings"
)

const (
	wheelStepMin     = 1  // lines per wheel event
	wheelStepMax     = 10 // lines per wheel event
	wheelStepDefault = 1
)

var wheelStep atomic.Int32

func init() { wheelStep.Store(wheelStepDefault) }

// WheelStep returns how many history lines one wheel event scrolls.
func WheelStep() int { return int(wheelStep.Load()) }

// SetWheelStep sets the lines per wheel event, clamped to [wheelStepMin, wheelStepMax].
func SetWheelStep(n int) {
	if n < wheelStepMin {
		n = wheelStepMin
	}
	if n > wheelStepMax {
		n = wheelStepMax
	}
	wheelStep.Store(int32(n))
}

// ResetWheelStep restores the default (one line per event).
func ResetWheelStep() { wheelStep.Store(wheelStepDefault) }

// settingsWheelKey is the lines-per-wheel-event field of the preferences file.
const settingsWheelKey = "wheelLines"

// loadSavedWheelStep returns the value stored in the preferences file in dir. A missing file or field, a corrupt
// file and any value that is not an integer between wheelStepMin and wheelStepMax give the default (1).
func loadSavedWheelStep(dir string) int {
	n, ok := settings.GetInt(dir, settingsWheelKey)
	if !ok || n < wheelStepMin || n > wheelStepMax {
		return wheelStepDefault
	}
	return n
}

// saveWheelStep writes the value to the preferences file, keeping the other preferences.
func saveWheelStep(dir string, n int) error { return settings.Set(dir, settingsWheelKey, n) }
