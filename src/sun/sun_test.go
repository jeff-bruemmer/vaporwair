package sun

import (
	"testing"
	"time"
)

// Published times, to within the equation's accuracy.
func TestTimes(t *testing.T) {
	const tolerance = 3 * time.Minute
	tests := []struct {
		name, zone, date string
		lat, lon         float64
		rise, set        string
	}{
		{"New York, June solstice", "America/New_York", "2025-06-21", 40.7128, -74.0060, "05:25", "20:31"},
		{"New York, December solstice", "America/New_York", "2025-12-21", 40.7128, -74.0060, "07:17", "16:32"},
		{"Honolulu, far from UTC", "Pacific/Honolulu", "2025-06-21", 21.3069, -157.8583, "05:50", "19:16"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tt.zone)
			if err != nil {
				t.Skip("no time zone database")
			}
			parse := func(clock string) time.Time {
				at, err := time.ParseInLocation("2006-01-02 15:04", tt.date+" "+clock, loc)
				if err != nil {
					t.Fatal(err)
				}
				return at
			}
			// The answer is for the date, whatever the hour.
			for _, clock := range []string{"00:01", "12:00", "23:59"} {
				rise, set, ok := Times(tt.lat, tt.lon, parse(clock))
				if !ok || rise.Sub(parse(tt.rise)).Abs() > tolerance || set.Sub(parse(tt.set)).Abs() > tolerance {
					t.Errorf("at %s: %s-%s %v, want %s-%s", clock, rise, set, ok, tt.rise, tt.set)
				}
			}
		})
	}
}

// Utqiagvik, Alaska has weeks with no sunrise and weeks with no sunset.
func TestPolar(t *testing.T) {
	const lat, lon = 71.29, -156.79
	for month, up := range map[time.Month]bool{time.June: true, time.December: false} {
		at := time.Date(2025, month, 21, 12, 0, 0, 0, time.FixedZone("AK", -9*60*60))
		if _, _, ok := Times(lat, lon, at); ok {
			t.Errorf("%s: reported a sunrise", month)
		}
		if IsUp(lat, lon, at) != up {
			t.Errorf("%s: IsUp = %v, want %v", month, !up, up)
		}
	}
}

// In Alaska solar noon is near 14:00, so evening light runs past midnight. The hour after
// midnight belongs to the daylight of the date before.
func TestIsUpAcrossMidnight(t *testing.T) {
	alaska := time.FixedZone("AKDT", -8*60*60)
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2025, month, day, hour, minute, 0, 0, alaska)
	}
	tests := []struct {
		name     string
		lat, lon float64
		at       time.Time
		want     bool
	}{
		{"Fairbanks, before a sunset after midnight", 64.84, -147.72, at(time.June, 21, 0, 30), true},
		{"Fairbanks, between sunset and sunrise", 64.84, -147.72, at(time.June, 21, 1, 50), false},
		{"Fairbanks, after sunrise", 64.84, -147.72, at(time.June, 21, 3, 30), true},
		{"New York, just after midnight", 40.71, -74.01, at(time.June, 21, 20, 30), false},
	}
	for _, tt := range tests {
		if got := IsUp(tt.lat, tt.lon, tt.at); got != tt.want {
			t.Errorf("%s: IsUp = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Solar noons are not exactly 24 hours apart, which must not open a gap in polar day.
func TestIsUpThroughoutPolarDay(t *testing.T) {
	const lat, lon = 71.29, -156.79
	start := time.Date(2025, time.June, 20, 0, 0, 0, 0, time.FixedZone("AKDT", -8*60*60))
	for at := start; at.Before(start.Add(48 * time.Hour)); at = at.Add(time.Second) {
		if !IsUp(lat, lon, at) {
			t.Fatalf("the sun is down at %s, in polar day", at)
		}
	}
}
