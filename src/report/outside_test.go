package report

import (
	"strings"
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/comfort"
)

func TestOutside(t *testing.T) {
	loc := time.FixedZone("EDT", -4*60*60)
	now := time.Date(2026, time.October, 6, 21, 0, 0, 0, loc)
	w := longForecast(now, 48) // 60F, calm and dry
	for i := range w.Hourly.Data {
		w.Hourly.Data[i].ApparentTemperature = 60
	}
	w.Latitude, w.Longitude = 44.4759, -73.2121
	limits := comfort.Defaults()
	build := func() Model { return BuildWith(w, nil, testFormatter(now), Settings{Comfort: limits}) }

	// Tonight is dark, so the first stretch is Wednesday's daylight.
	m := build()
	if len(m.Outings) != 2 || m.Outings[0].Start.Day() != 7 || m.Outings[0].Start.Hour() != 7 || m.Outings[0].End.Hour() != 18 {
		t.Fatalf("outings = %+v, want Wednesday 07:00-18:00 first", m.Outings)
	}
	out := captureAt(t, now, func(r *Renderer) { OutsideReport(r, m) })
	if !strings.Contains(out, "Wed  07:00-18:00  60") || !strings.Contains(out, "Comfortable") {
		t.Errorf("outside report:\n%s", out)
	}

	// 39.6F is shown as 40F, the lowest comfortable temperature, so it is judged as 40F.
	for i := range w.Hourly.Data {
		w.Hourly.Data[i].ApparentTemperature = 39.6
	}
	if got := build().Outings[0]; len(got.Issues) != 0 {
		t.Errorf("39.6F issues = %v, want none", got.Issues)
	}
	for i := range w.Hourly.Data {
		w.Hourly.Data[i].ApparentTemperature = 60
	}

	limits.Daylight = false
	if m := build(); m.Outings[0].Start.Hour() != 21 {
		t.Errorf("without the daylight limit, tonight counts: %+v", m.Outings[0])
	}

	limits.FeelsHighF, limits.FeelsLowF = 50, 40
	window := OutsideData(build())["windows"].([]OutingJSON)[0]
	if window.Comfortable || window.Issues[0] != "too hot" {
		t.Errorf("JSON window = %+v, want too hot", window)
	}
}
