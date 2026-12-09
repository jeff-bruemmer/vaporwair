package report

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

// jsonRenderer is a renderer used only for its formatting and clock; data functions
// do not write to it.
func jsonRenderer() *Renderer { return testRenderer(nil, time.Now()) }

// -json is for scripts, so its values match what the text reports show.
func TestJSONMatchesReports(t *testing.T) {
	w, a := fixtureForecast()

	hours := HourlyData(Build(w, a, jsonRenderer()))["hours"].([]HourJSON)
	if len(hours) != DefaultHourlyLimit {
		t.Fatalf("hourly -json has %d hours, want %d", len(hours), DefaultHourlyLimit)
	}
	h := hours[0]
	if h.TempF != 10 || h.FeelsLikeF != -2 || h.PrecipPct != 60 || h.WindDir != "NW" {
		t.Errorf("first hour = %+v", h)
	}
	if h.GustMph == nil || *h.GustMph != 30 || h.DewpointF == nil || *h.DewpointF != -5 {
		t.Errorf("first hour gust/dewpoint = %v/%v, want 30/-5", h.GustMph, h.DewpointF)
	}

	days := DaysData(Build(w, a, jsonRenderer()))["days"].([]DayJSON)
	if len(days) != 7 || days[0].Name != "Today" || days[0].HighF == nil || *days[0].HighF != 12 || days[0].LowF != -5 {
		t.Errorf("days[0] = %+v", days[0])
	}
	if days[0].PressureInHg == nil || *days[0].PressureInHg != 30.02 || days[1].PressureInHg != nil {
		t.Error("pressure should be reported for today only")
	}

	alerts := AlertsData(Build(w, a, jsonRenderer()))["alerts"].([]AlertJSON)
	if len(alerts) != 1 || alerts[0].Event != "Winter Storm Warning" || alerts[0].Onset == nil {
		t.Errorf("alerts = %+v", alerts)
	}

	aqi := InsightsData(Build(w, a, jsonRenderer()))["aqi_today"].(*AQITodayJSON)
	if aqi == nil || aqi.AQI != 155 || aqi.Pollutant != "PM2.5" {
		t.Errorf("aqi_today = %+v, want the day's highest, 155 PM2.5", aqi)
	}

	outfit := ClothingData(Build(w, a, jsonRenderer()))["outfit"].(OutfitJSON)
	hasAirTip := slices.ContainsFunc(outfit.Tips, func(tip string) bool { return strings.HasPrefix(tip, "Unhealthy air") })
	if outfit.Outfit == "" || !hasAirTip {
		t.Errorf("outfit = %+v, want the unhealthy air tip", outfit)
	}
}

// Missing values are null, never a misleading 0.
func TestJSONNulls(t *testing.T) {
	w := eveningForecast()
	tonight := DaysData(Build(w, nil, jsonRenderer()))["days"].([]DayJSON)[0]
	if !tonight.Night || tonight.HighF != nil {
		t.Errorf("Tonight = %+v, want night with a null high", tonight)
	}

	_, a := fixtureForecast()
	rows := AirData(Build(w, a, jsonRenderer()))["air"].([]AirJSON)
	if rows[0].AQI == nil || *rows[0].AQI != 42 || rows[2].AQI != nil {
		t.Errorf("air rows = %+v, want the pending AQI null", rows)
	}

	if got := InsightsData(Build(w, nil, jsonRenderer()))["aqi_today"].(*AQITodayJSON); got != nil {
		t.Errorf("aqi_today with no air data = %+v, want nil", got)
	}

	b, err := json.Marshal(SummaryData(Build(w, nil, jsonRenderer())))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"aqi_today":null`, `"alerts":[]`, `"gust_mph":null`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("summary JSON missing %s:\n%s", want, b)
		}
	}

	// A failed alerts check is null, not [], which would read as none active.
	w.AlertsUnavailable = true
	for name, data := range map[string]map[string]any{"alerts": AlertsData(Build(w, nil, jsonRenderer())), "summary": SummaryData(Build(w, nil, jsonRenderer())), "insights": InsightsData(Build(w, nil, jsonRenderer()))} {
		if b, err := json.Marshal(data); err != nil || !strings.Contains(string(b), `"alerts":null`) {
			t.Errorf("%s JSON with alerts unavailable should have \"alerts\":null (err %v):\n%s", name, err, b)
		}
	}
}

// The JSON adapters read the model's resolved values, not the raw forecast.
func TestJSONReadsModel(t *testing.T) {
	w, a := fixtureForecast()
	m := Build(w, a, jsonRenderer())

	hours := HourlyData(m)["hours"].([]HourJSON)
	if len(hours) != len(m.HourlyHours()) {
		t.Fatalf("JSON has %d hours, model has %d", len(hours), len(m.HourlyHours()))
	}
	for i, h := range m.HourlyHours() {
		if hours[i].TempF != h.TempF || hours[i].DewpointF != h.DewpointF || hours[i].GustMph != h.GustMph {
			t.Errorf("hour %d JSON = %+v, model = %+v", i, hours[i], h)
		}
	}

	days := DaysData(m)["days"].([]DayJSON)
	if days[0].LowF != m.Days[0].Low || days[0].HighF != m.Days[0].High {
		t.Errorf("day JSON = %+v, model = %+v", days[0], m.Days[0])
	}

	air := AirData(m)["air"].([]AirJSON)
	if len(air) != len(m.Air) || air[0].AQI != m.Air[0].AQI {
		t.Errorf("air JSON = %+v, model = %+v", air, m.Air)
	}
	if aqi := InsightsData(m)["aqi_today"].(*AQITodayJSON); aqi.AQI != m.AQI.Value {
		t.Errorf("aqi JSON = %+v, model = %+v", aqi, m.AQI)
	}
}
