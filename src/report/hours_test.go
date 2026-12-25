package report

import (
	"strings"
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/comfort"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

func TestParseDay(t *testing.T) {
	now := at(19, 11) // a Tuesday
	for name, want := range map[string]int{"today": 6, "Tomorrow": 7, "tue": 6, "Wed": 7, "monday": 12} {
		if got, err := ParseDay(name, now); err != nil || got.Day() != want {
			t.Errorf("ParseDay(%q) = %v, %v; want Oct %d", name, got, err, want)
		}
	}
	for _, name := range []string{"", "t", "tu", "someday", "tuesdays"} {
		if _, err := ParseDay(name, now); err == nil {
			t.Errorf("ParseDay(%q) should fail", name)
		}
	}
}

// longForecast is n mild hours starting at start.
func longForecast(start time.Time, n int) weather.Forecast {
	temps := make([]float64, n)
	for i := range temps {
		temps[i] = 60
	}
	return hourlyForecast(start, temps...)
}

func TestHourlyRange(t *testing.T) {
	now := at(19, 11)
	hourly := func(hr HourRange) (Model, string) {
		m := BuildWith(longForecast(at(19, 0), 72), nil, testFormatter(now), Settings{Hours: hr, Comfort: comfort.Defaults()})
		return m, captureAt(t, now, func(r *Renderer) { WeatherHourly(r, m) })
	}

	if m, out := hourly(HourRange{Count: 48}); len(m.HourlyHours()) != 48 || strings.Count(out, "Wed") != 1 || !strings.Contains(out, "Thu") {
		t.Errorf("48 hours should name each day once:\n%s", out)
	}
	m, out := hourly(HourRange{Day: "wed"})
	hours := m.HourlyHours()
	if len(hours) != 24 || hours[0].Start.Hour() != 0 || !strings.Contains(out, "HOURLY SUMMARY: WED OCT 7") {
		t.Errorf("wed has %d hours:\n%s", len(hours), out)
	}
	if got := len(HourlyData(m)["hours"].([]HourJSON)); got != 24 {
		t.Errorf("JSON has %d hours, want the same 24", got)
	}
	if _, out := hourly(HourRange{Day: "mon"}); !strings.Contains(out, "No hourly forecast") {
		t.Errorf("a day past the forecast should say so:\n%s", out)
	}
	if _, out := hourly(HourRange{}); strings.Contains(out, "Day") {
		t.Errorf("the default range needs no Day column:\n%s", out)
	}
}
