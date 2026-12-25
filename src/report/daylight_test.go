package report

import (
	"strings"
	"testing"
	"time"
)

// Insights shows the daylight still to come: today's until sunset, then the next day's.
func TestDaylight(t *testing.T) {
	loc := time.FixedZone("EDT", -4*60*60)
	insights := func(now time.Time) string {
		w := eveningForecast()
		w.Latitude, w.Longitude = 44.4759, -73.2121
		w.Daily.Data[0].Time = float64(time.Date(2026, time.October, 6, 12, 0, 0, 0, loc).Unix())
		w.Daily.Data[1].Time = float64(time.Date(2026, time.October, 7, 6, 0, 0, 0, loc).Unix())
		return captureAt(t, now, func(r *Renderer) { InsightsReport(r, Build(w, nil, r.Formatter)) })
	}
	if out := insights(time.Date(2026, time.October, 6, 14, 0, 0, 0, loc)); !strings.Contains(out, "Daylight:") {
		t.Errorf("afternoon should show today's daylight:\n%s", out)
	}
	if out := insights(time.Date(2026, time.October, 6, 21, 0, 0, 0, loc)); !strings.Contains(out, "Daylight Wednesday:") {
		t.Errorf("after dark should show tomorrow's daylight:\n%s", out)
	}

	day := DaysData(Build(eveningForecast(), nil, testFormatter(at(19, 11))))["days"].([]DayJSON)[0]
	if day.Sunrise != nil || day.Sunset != nil {
		t.Errorf("a forecast without coordinates has no daylight: %+v", day)
	}
}
