package ui

import "testing"

func TestSetWheelStepClampsToTheRange(t *testing.T) {
	t.Cleanup(ResetWheelStep)
	for in, want := range map[int]int{0: 1, -5: 1, 1: 1, 5: 5, 10: 10, 11: 10, 500: 10} {
		SetWheelStep(in)
		if got := WheelStep(); got != want {
			t.Errorf("SetWheelStep(%d): got %d, want %d", in, got, want)
		}
	}
	SetWheelStep(8)
	ResetWheelStep()
	if WheelStep() != 1 {
		t.Fatalf("reset: %d", WheelStep())
	}
}
