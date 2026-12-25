package report

import (
	"strings"
	"testing"
	"time"
)

// Reports show the forecast's clock, not the computer's: 22:00 UTC is 14:00 in Los Angeles.
func TestReportsUseForecastTimezone(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skip("no time zone database")
	}
	now := time.Date(2026, time.December, 9, 22, 0, 0, 0, time.UTC)
	w, a := fixtureAt(now)
	w.Timezone = "America/Los_Angeles"
	zone, err := Location(w, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	fm := testFormatter(now).In(zone)
	m := Build(w, a, fm)

	if got := m.Outfit.Until; !got.Equal(time.Date(2026, time.December, 10, 0, 0, 0, 0, loc)) {
		t.Errorf("outfit until %s, want midnight in Los Angeles", got)
	}
	if got := HourlyData(m)["hours"].([]HourJSON)[0].Time; got != "2026-12-09T14:00:00-08:00" {
		t.Errorf("JSON hour = %q", got)
	}
	if got := *AlertsData(m)["alerts"].([]AlertJSON)[0].Onset; got != "2026-12-09T14:00:00-08:00" {
		t.Errorf("JSON onset = %q", got)
	}
	want := map[string]string{"hourly": "\n14:00", "alerts": "14:00 PST", "insights": "until Thu 10:00"}
	for name, text := range want {
		out := captureAt(t, now, func(r *Renderer) {
			r.Formatter = fm
			allReports()[name](r, m)
		})
		if !strings.Contains(out, text) {
			t.Errorf("%s missing %q:\n%s", name, text, out)
		}
	}
}

func TestLocationFallsBack(t *testing.T) {
	w, _ := fixtureForecast()
	for _, zone := range []string{"", "Nowhere/Land"} {
		w.Timezone = zone
		if got, err := Location(w, time.UTC); got != time.UTC || err == nil {
			t.Errorf("Location(%q) = %v, %v; want the fallback and an error", zone, got, err)
		}
	}
}
