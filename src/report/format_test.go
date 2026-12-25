package report

import (
	"fmt"
	"testing"
	"time"
)

// Readings just below zero round to 0, never to the "-0" that math.Round returns.
func TestRoundingHasNoNegativeZero(t *testing.T) {
	const wantText = "0"
	fm := NewFormatter(time.Now)
	for _, v := range []float64{-0.5 + 1e-9, -0.4, 0, 0.4} {
		if got := fmt.Sprintf("%.0f", fm.Round(v)); got != wantText {
			t.Errorf("Round(%v) prints %q, want %q", v, got, wantText)
		}
	}
	if got := fmt.Sprintf("%.0f", *reported(-0.4, 0)); got != wantText {
		t.Errorf("reported(-0.4) prints %q, want %q", got, wantText)
	}
	if got := fm.Round(-0.6); got != -1 {
		t.Errorf("Round(-0.6) = %v, want -1", got)
	}
}
