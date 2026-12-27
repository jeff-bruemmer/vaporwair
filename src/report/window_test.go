package report

import (
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// hourlyForecast returns hours starting at the given time, one per hour, that feel like
// their temperature.
func hourlyForecast(start time.Time, temps ...float64) weather.Forecast {
	var w weather.Forecast
	for i, temp := range temps {
		w.Hourly.Data = append(w.Hourly.Data, weather.DataPoint{
			Time:                float64(start.Add(time.Duration(i) * time.Hour).Unix()),
			Temperature:         temp,
			ApparentTemperature: temp,
		})
	}
	return w
}

// Current is the hour in progress, else the nearest future hour, else Currently.
func TestWindowCurrent(t *testing.T) {
	start := at(19, 0)
	w := hourlyForecast(start, 51, 48, 45)
	w.Currently = weather.DataPoint{Temperature: 50}

	tests := []struct {
		name string
		now  time.Time
		want float64
	}{
		{"hour in progress", at(19, 30), 51},
		{"start of the next hour", start.Add(time.Hour), 48},
		{"boundary at hour.Time+3600", start.Add(time.Hour), 48},
		{"nearest future hour", at(18, 30), 51},
		{"after the last hour falls back to Currently", at(23, 30), 50},
	}
	for _, tt := range tests {
		if got := NewWindow(w, tt.now).Current().Temperature; got != tt.want {
			t.Errorf("%s: Current() = %.0f, want %.0f", tt.name, got, tt.want)
		}
	}
}

// Upcoming starts after now, so the hour in progress is not in it.
func TestWindowUpcoming(t *testing.T) {
	start := at(19, 0)
	w := hourlyForecast(start, 51, 48, 45)
	win := NewWindow(w, at(19, 30))

	if got := win.Upcoming(2); len(got) != 2 || got[0].Temperature != 48 || got[1].Temperature != 45 {
		t.Errorf("Upcoming(2) = %+v, want the 20:00 and 21:00 hours", got)
	}
	if got := win.Upcoming(10); len(got) != 2 {
		t.Errorf("Upcoming(10) = %d hours, want the 2 that are left", len(got))
	}
	if got := NewWindow(w, at(18, 30)).Upcoming(1); len(got) != 1 || got[0].Temperature != 51 {
		t.Errorf("Upcoming(1) before the first hour = %+v, want the 19:00 hour", got)
	}
}

// Until starts with the hour in progress and stops before end.
func TestWindowUntil(t *testing.T) {
	start := at(19, 0)
	w := hourlyForecast(start, 51, 48, 45, 43)
	win := NewWindow(w, at(19, 30))

	got := win.Until(start.Add(3 * time.Hour))
	if len(got) != 3 || got[0].Temperature != 51 || got[2].Temperature != 45 {
		t.Errorf("Until(22:00) = %+v, want the 19:00 through 21:00 hours", got)
	}
}

// Empty hourly data falls back to Currently.
func TestWindowCurrentFallsBackToCurrently(t *testing.T) {
	w := weather.Forecast{Currently: weather.DataPoint{Temperature: 75}}
	if got := NewWindow(w, at(19, 30)).Current().Temperature; got != 75 {
		t.Errorf("Current() with no hourly data = %.0f, want Currently's 75", got)
	}
}

// The feels-like range falls back to the first daily period when the window has no hours.
func TestWindowFeelsLikeRangeDailyFallback(t *testing.T) {
	w := eveningForecast()
	w.Hourly.Data = nil
	win := NewWindow(w, at(19, 30))
	coldest, warmest, coldestAt := FeelsLikeRange(w, win.Until(win.ClothingEnd()))
	if coldest != 37 || warmest != 51 || coldestAt != 0 {
		t.Errorf("FeelsLikeRange = %.0f/%.0f at %.0f, want the daily low 37 and high 51", coldest, warmest, coldestAt)
	}
}

// The clothing window ends at midnight, capped to ClothingHours, with a late-night minimum.
func TestClothingWindowEnd(t *testing.T) {
	tests := []struct {
		now  time.Time
		want time.Time
	}{
		{at(7, 0), at(19, 0)},                   // capped at ClothingHours
		{at(14, 0), at(0, 0).AddDate(0, 0, 1)},  // ends at midnight
		{at(19, 11), at(0, 0).AddDate(0, 0, 1)}, // evening: not tomorrow's pre-dawn
		{at(23, 0), at(2, 0).AddDate(0, 0, 1)},  // late night: at least ClothingMinHours
	}
	for _, tt := range tests {
		if got := NewWindow(weather.Forecast{}, tt.now).ClothingEnd(); !got.Equal(tt.want) {
			t.Errorf("ClothingEnd(%s) = %s, want %s", tt.now.Format("15:04"), got.Format("Mon 15:04"), tt.want.Format("Mon 15:04"))
		}
	}
}
