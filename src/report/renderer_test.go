package report

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

// testRenderer returns a renderer over out with a fixed clock and no color.
func testRenderer(out io.Writer, now time.Time) *Renderer {
	return NewRenderer(out, MaxReportWidth, func() time.Time { return now }, false)
}

// Two renderers hold their own writer, width, color, and clock: running one report
// through each must leave neither one's output in the other, and both must match.
func TestRenderersWriteIndependently(t *testing.T) {
	w, a := fixtureForecast()
	now := at(19, 11)
	var first, second bytes.Buffer
	r1 := testRenderer(&first, now)
	r2 := testRenderer(&second, now)

	InsightsReport(r1, Build(w, a, r1))
	InsightsReport(r2, Build(w, a, r2))
	r1.Flush()
	r2.Flush()

	if first.String() == "" {
		t.Fatal("renderer wrote no report")
	}
	if first.String() != second.String() {
		t.Errorf("two identical renderers produced different output:\nfirst:\n%s\nsecond:\n%s", first.String(), second.String())
	}
}

// A renderer clamps its width to MaxReportWidth, reads its own clock, and styles
// only when color is enabled.
func TestRendererHoldsWidthClockAndColor(t *testing.T) {
	now := at(19, 11)
	var out bytes.Buffer
	r := NewRenderer(&out, 200, func() time.Time { return now }, true)
	if r.Width != MaxReportWidth {
		t.Errorf("Width = %d, want %d", r.Width, MaxReportWidth)
	}
	if got := r.Now(); !got.Equal(now) {
		t.Errorf("Now() = %s, want %s", got, now)
	}
	if !strings.Contains(r.Bold("x"), ansiBold) {
		t.Error("Bold() has no ANSI styling when color is on")
	}
	plain := testRenderer(io.Discard, now)
	if strings.Contains(plain.Bold("x"), ansiBold) {
		t.Error("Bold() has ANSI styling when color is off")
	}
	if got, want := strings.Count(plain.Title("Current Conditions"), "="), 2+MaxReportWidth-len("== CURRENT CONDITIONS "); got != want {
		t.Errorf("Title() has %d '=', want %d", got, want)
	}
}
