package report

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// Air that is unhealthy for everyone outranks routine heat and cold advice, and is known
// from the category before AirNow publishes a number.
func TestAirNoteRank(t *testing.T) {
	const pollutant = "PM2.5"
	now := at(12, 0)
	tests := []struct {
		category  string
		aqi       int
		feelsLike float64
		wantFirst string
	}{
		{"Hazardous", 350, 88, "Hazardous air"},
		{"Very Unhealthy", 250, 10, "Very unhealthy air"},
		{"Unhealthy", -1, 88, "Unhealthy air"},
		{"Unhealthy for Sensitive Groups", 120, 88, "Stay hydrated"},
		{"Unhealthy for Sensitive Groups", -1, 60, "Air unhealthy for sensitive groups"},
		{"Good", 30, 88, "Stay hydrated"},
	}
	for _, tt := range tests {
		a := []air.Forecast{
			{DateForecast: now.Format(airDateLayout), ParameterName: "O3", AQI: 40, Category: air.Category{Name: "Good"}},
			{DateForecast: now.Format(airDateLayout), ParameterName: pollutant, AQI: tt.aqi, Category: air.Category{Name: tt.category}},
		}
		w := hourlyForecast(now, tt.feelsLike)
		w.Hourly.Data[0].ApparentTemperature = tt.feelsLike
		rec := GetClothingRecommendation(testRenderer(nil, now).Formatter, w, a)
		notes := noteTexts(rec)
		if len(notes) == 0 || !strings.HasPrefix(notes[0], tt.wantFirst) {
			t.Errorf("%s at %.0fF: tips = %q, want %q first", tt.category, tt.feelsLike, notes, tt.wantFirst)
		}
	}
}

// Sun gear is for hours when the sun is up. An unknown place keeps the advice.
func TestSunAdviceNeedsDaylight(t *testing.T) {
	phoenix, err := time.LoadLocation("America/Phoenix")
	if err != nil {
		t.Skip("no tz database:", err)
	}
	const lat, lon = 33.45, -112.07
	tests := []struct {
		name     string
		hour     int
		lat, lon float64
		want     bool
	}{
		{"night", 22, lat, lon, false},
		{"afternoon", 14, lat, lon, true},
		{"night, place unknown", 22, 0, 0, true},
	}
	for _, tt := range tests {
		now := time.Date(2026, time.July, 10, tt.hour, 0, 0, 0, phoenix)
		w := hourlyForecast(now, 95, 94, 93)
		for i := range w.Hourly.Data {
			w.Hourly.Data[i].ApparentTemperature = w.Hourly.Data[i].Temperature
		}
		w.Latitude, w.Longitude = tt.lat, tt.lon
		rec := GetClothingRecommendation(testRenderer(nil, now).Formatter, w, nil)
		gear := slices.Contains(rec.Accessories, "Sunglasses")
		tip := slices.ContainsFunc(noteTexts(rec), func(s string) bool { return strings.Contains(s, "sunscreen") })
		if gear != tt.want || tip != tt.want {
			t.Errorf("%s: sun gear %v, sunscreen %v; want %v", tt.name, gear, tip, tt.want)
		}
	}
}

// A dewpoint of 0F shows as a reading, and a missing one does not.
func TestZeroDewpointShown(t *testing.T) {
	fm := testRenderer(nil, at(12, 0)).Formatter
	if got := newHour(fm, weather.DataPoint{DewPoint: ptr(0)}).DewpointF; got == nil || *got != 0 {
		t.Errorf("0F dewpoint = %v, want 0", got)
	}
	if got := newHour(fm, weather.DataPoint{}).DewpointF; got != nil {
		t.Errorf("missing dewpoint = %v, want nil", *got)
	}
}
