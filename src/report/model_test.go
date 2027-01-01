package report

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
)

// TestModelResolvesFactsOnce builds the shared fixture and checks the values both
// adapters read: the current hour, rounding, missing dewpoint and gust, high and low,
// and the outfit window.
func TestModelResolvesFactsOnce(t *testing.T) {
	now := time.Now().Truncate(time.Hour)
	w, a := fixtureForecast()
	w.Hourly.Data[0].DewPoint = nil
	w.Hourly.Data[0].WindGust = 0
	w.Hourly.Data[0].Temperature = 10.6
	w.Hourly.Data[0].ApparentTemperature = -2.4

	r := testRenderer(nil, now)
	m := Build(w, a, r.Formatter)
	if got := m.Current.Point.Time; got != float64(now.Unix()) {
		t.Errorf("current hour starts at %.0f, want %.0f", got, float64(now.Unix()))
	}
	if m.Current.TempF != 11 || m.Current.FeelsLikeF != -2 {
		t.Errorf("current temperatures = %.0f/%.0f, want rounded 11/-2", m.Current.TempF, m.Current.FeelsLikeF)
	}
	if m.Current.DewpointF != nil {
		t.Errorf("missing dewpoint = %v, want nil", *m.Current.DewpointF)
	}
	if m.Current.GustMph != nil {
		t.Errorf("missing gust = %v, want nil", *m.Current.GustMph)
	}
	if m.Today == nil || m.Today.High == nil || *m.Today.High != 12 || m.Today.Low != -5 {
		t.Errorf("today high/low = %+v, want 12/-5", m.Today)
	}
	if len(m.Days) < 2 || m.Days[1].High == nil || *m.Days[1].High != 12 {
		t.Errorf("tomorrow = %+v, want a high of 12", m.Days)
	}

	wantEnd := NewWindow(w, now).ClothingEnd()
	if !m.Outfit.Until.Equal(wantEnd) {
		t.Errorf("outfit until %s, want %s", m.Outfit.Until, wantEnd)
	}
	if len(m.OutfitHours) == 0 {
		t.Fatal("outfit window has no hours")
	}
	for _, h := range m.OutfitHours {
		if h.Point.Time >= float64(wantEnd.Unix()) {
			t.Errorf("outfit hour %s is outside the window ending %s", time.Unix(int64(h.Point.Time), 0), wantEnd)
		}
	}
	if m.OutfitLowF != r.Round(m.Outfit.Coldest) {
		t.Errorf("outfit low = %.0f, want the rounded coldest feels-like", m.OutfitLowF)
	}
}

// A night period has no daytime high in the model or in the JSON adapter.
func TestModelNightDayMatchesJSON(t *testing.T) {
	now := at(19, 11)
	m := Build(eveningForecast(), nil, testRenderer(nil, now).Formatter)

	if m.Today == nil || !m.Today.Night || m.Today.High != nil || m.Today.Low != 37 {
		t.Fatalf("today = %+v, want a night with a 37 low and no high", m.Today)
	}
	if len(m.Days) < 2 || m.Days[1].High == nil || *m.Days[1].High != 61 {
		t.Fatalf("tomorrow high = %+v, want 61", m.Days[1].High)
	}

	days := DaysData(m)["days"].([]DayJSON)
	if !days[0].Night || days[0].HighF != nil || days[0].LowF != 37 {
		t.Errorf("JSON tonight = %+v, want night, null high, 37 low", days[0])
	}
	if days[1].HighF == nil || *days[1].HighF != 61 {
		t.Errorf("JSON tomorrow high = %v, want 61", days[1].HighF)
	}
}

// Zero is a real reading for dewpoint and visibility, not "not reported".
func TestModelKeepsReportedZeroDewpointAndVisibility(t *testing.T) {
	now := time.Now().Truncate(time.Hour)
	w, a := fixtureForecast()
	w.Daily.Data[0].DewPoint = ptr(0)
	w.Daily.Data[0].Visibility = ptr(0)

	m := Build(w, a, testRenderer(nil, now).Formatter)
	if m.Today == nil || m.Today.DewpointF == nil || *m.Today.DewpointF != 0 {
		t.Fatalf("today dewpoint = %+v, want 0", m.Today)
	}
	if m.Today.VisibilityMi == nil || *m.Today.VisibilityMi != 0 {
		t.Fatalf("today visibility = %+v, want 0", m.Today)
	}

	days := DaysData(m)["days"].([]DayJSON)
	if days[0].VisibilityMi == nil || *days[0].VisibilityMi != 0 {
		t.Errorf("JSON visibility = %v, want 0", days[0].VisibilityMi)
	}

	out := captureAt(t, now, func(r *Renderer) { WeatherDaily(r, m) })
	if !regexp.MustCompile(`Dewpoint:\s+0F`).MatchString(out) {
		t.Errorf("daily report hides 0 dewpoint:\n%s", out)
	}
	if !regexp.MustCompile(`Visibility:\s+0 miles`).MatchString(out) {
		t.Errorf("daily report hides 0 visibility:\n%s", out)
	}
}

// The outfit and its JSON hours cover the same window.
func TestModelOutfitWindowMatchesJSON(t *testing.T) {
	now := at(19, 11)
	m := Build(eveningForecast(), nil, testRenderer(nil, now).Formatter)

	outfit := ClothingData(m)["outfit"].(OutfitJSON)
	if outfit.Until != m.Outfit.Until.Format(time.RFC3339) {
		t.Errorf("JSON outfit until %q, want %q", outfit.Until, m.Outfit.Until.Format(time.RFC3339))
	}
	if outfit.FeelsLikeLowF != m.OutfitLowF || outfit.HighF != m.OutfitHighF {
		t.Errorf("JSON outfit temperatures = %.0f/%.0f, want %.0f/%.0f", outfit.FeelsLikeLowF, outfit.HighF, m.OutfitLowF, m.OutfitHighF)
	}

	hours := ClothingData(m)["hours"].([]HourJSON)
	if len(hours) != len(m.OutfitHours) {
		t.Fatalf("JSON outfit has %d hours, model has %d", len(hours), len(m.OutfitHours))
	}
	for i, h := range m.OutfitHours {
		if hours[i].Time != h.Start.Format(time.RFC3339) {
			t.Errorf("outfit hour %d = %q, want %q", i, hours[i].Time, h.Start.Format(time.RFC3339))
		}
	}
}

// Text and JSON show the same rounded temperatures and the same missing values.
func TestTextAndJSONAgreeOnHourFacts(t *testing.T) {
	now := time.Now().Truncate(time.Hour)
	w, a := fixtureForecast()
	w.Hourly.Data[0].DewPoint = nil
	w.Hourly.Data[0].WindGust = 0
	w.Hourly.Data[0].Temperature = 10.6
	w.Hourly.Data[0].ApparentTemperature = -2.4

	m := Build(w, a, testRenderer(nil, now).Formatter)
	hour := HourlyData(m)["hours"].([]HourJSON)[0]
	if hour.TempF != 11 || hour.FeelsLikeF != -2 {
		t.Errorf("JSON temperatures = %.0f/%.0f, want 11/-2", hour.TempF, hour.FeelsLikeF)
	}
	if hour.DewpointF != nil || hour.GustMph != nil {
		t.Errorf("JSON missing values = %v/%v, want null", hour.DewpointF, hour.GustMph)
	}

	out := captureAt(t, now, func(r *Renderer) { WeatherHourly(r, Build(w, a, r.Formatter)) })
	var row string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, now.Format("15:04")) {
			row = line
			break
		}
	}
	if row == "" {
		t.Fatalf("hourly report has no row for the current hour:\n%s", out)
	}
	fields := strings.Fields(row)
	if len(fields) < 9 || fields[1] != "11" || fields[2] != "-2" || fields[3] != "-" || fields[8] != "-" {
		t.Errorf("hourly row = %q, want rounded 11/-2, no dewpoint, and no gust", row)
	}
}

// Today's air quality is the rows dated today, wherever they sit in AirNow's answer.
func TestAirQualityIsForToday(t *testing.T) {
	now := time.Date(2026, time.October, 6, 9, 0, 0, 0, time.UTC)
	row := func(days int, pollutant string, aqi int, category string) air.Forecast {
		return airRow(now.AddDate(0, 0, days), pollutant, aqi, category)
	}
	tests := []struct {
		name       string
		rows       []air.Forecast
		wantAQI    int
		wantStatus string
	}{
		{"no rows", nil, -1, "unavailable"},
		{"only tomorrow", []air.Forecast{row(1, "PM2.5", 155, "Unhealthy")}, -1, "forecast not yet available"},
		{"grouped by pollutant", []air.Forecast{
			row(0, "O3", 42, "Good"), row(1, "O3", 60, "Moderate"), row(0, "PM2.5", 155, "Unhealthy"),
		}, 155, "Good (numeric forecast pending)"},
		{"today has a category but no number", []air.Forecast{
			row(1, "O3", 60, "Moderate"), row(0, "O3", -1, "Moderate"),
		}, -1, "Moderate (numeric forecast pending)"},
	}
	for _, tt := range tests {
		if got, _, _ := GetHighestAQIForToday(tt.rows, now); got != tt.wantAQI {
			t.Errorf("%s: AQI = %d, want %d", tt.name, got, tt.wantAQI)
		}
		if got := airQualityStatus(tt.rows, now); got != tt.wantStatus {
			t.Errorf("%s: status = %q, want %q", tt.name, got, tt.wantStatus)
		}
	}
}
