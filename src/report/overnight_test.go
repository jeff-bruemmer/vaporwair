package report

import (
	"strings"
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// stormyNight is a dry day from 06:00 to 18:00, then a night of storms, then a next day.
func stormyNight() weather.Forecast {
	unix := func(t time.Time) float64 { return float64(t.Unix()) }
	night := weather.DataPoint{
		Time: unix(at(18, 0)), End: unix(at(30, 0)), PeriodName: "Tonight", Night: true,
		Summary: "Severe Thunderstorms", DetailedForecast: "Severe thunderstorms, some with hail.",
		PrecipProbability: 0.9, PrecipType: "rain", WindSpeed: 25, TemperatureMin: 60,
	}
	var w weather.Forecast
	w.Daily.Data = []weather.DataPoint{
		{Time: unix(at(6, 0)), End: unix(at(18, 0)), PeriodName: "Today", Summary: "Sunny",
			DetailedForecast: "Sunny.", TemperatureMax: 80, TemperatureMin: 60, Overnight: &night},
		{Time: unix(at(30, 0)), End: unix(at(42, 0)), PeriodName: "Wednesday", Summary: "Clear", TemperatureMax: 75, TemperatureMin: 55},
	}
	return w
}

// A wet night after a dry day shows in the week, daily, and JSON reports.
func TestReportsShowWetNight(t *testing.T) {
	now := at(12, 0)
	m := Build(stormyNight(), nil, testFormatter(now))

	week := captureAt(t, now, func(r *Renderer) { WeatherWeek(r, m) })
	if !strings.Contains(week, "90") || !strings.Contains(week, "Night: Severe Thunderstorms") {
		t.Errorf("week hides the wet night:\n%s", week)
	}
	daily := captureAt(t, now, func(r *Renderer) { WeatherDaily(r, m) })
	for _, want := range []string{"Night Rain:", "Night Wind:", "Night Forecast:", "Severe thunderstorms, some with hail."} {
		if !strings.Contains(daily, want) {
			t.Errorf("daily lacks %q:\n%s", want, daily)
		}
	}
	day := DaysData(m)["days"].([]DayJSON)[0]
	if day.PrecipPct != 0 || day.Overnight == nil || day.Overnight.PrecipPct != 90 {
		t.Errorf("JSON day = %+v, overnight = %+v", day, day.Overnight)
	}
}

// Once the daytime is over its night is current, even offline, and the input is unchanged.
func TestDropPastSwitchesToNight(t *testing.T) {
	w := stormyNight()
	for _, tt := range []struct {
		now  time.Time
		want string
		days int
	}{
		{at(17, 59), "Today", 2},
		{at(18, 0), "Tonight", 2},
		{at(21, 0), "Tonight", 2},
		{at(30, 0), "Wednesday", 1},
	} {
		got, _ := DropPast(w, nil, tt.now)
		if got.Daily.Data[0].PeriodName != tt.want || len(got.Daily.Data) != tt.days {
			t.Errorf("at %v: %q first of %d, want %q of %d", tt.now, got.Daily.Data[0].PeriodName, len(got.Daily.Data), tt.want, tt.days)
		}
	}
	if w.Daily.Data[0].PeriodName != "Today" {
		t.Error("DropPast modified its input, which main saves to the cache")
	}
}

// Heat safety follows how hot it feels, not the thermometer.
func TestHeatWarningCountsHumidity(t *testing.T) {
	now := at(12, 0)
	w := weather.Forecast{Hourly: weather.DataBlock{Data: []weather.DataPoint{
		{Time: float64(now.Unix()), Temperature: 92, ApparentTemperature: 108},
	}}}
	tips := strings.Join(noteTexts(GetClothingRecommendation(testFormatter(now), w, nil)), "\n")
	if !strings.Contains(tips, "Avoid strenuous outdoor activity") {
		t.Errorf("no heat warning at 92F that feels like 108F:\n%s", tips)
	}
}

// The outfit covers the cold the station measures now, not the milder forecast.
func TestOutfitUsesObservation(t *testing.T) {
	now := at(12, 10)
	w := hourlyForecast(at(12, 0), 38, 45, 50)
	for i := range w.Hourly.Data {
		w.Hourly.Data[i].ApparentTemperature = w.Hourly.Data[i].Temperature
	}
	w.Observed = &weather.Observation{Station: "KBTV", Time: float64(now.Unix()), Temperature: 28}
	m := Build(w, nil, testFormatter(now))
	if m.OutfitLowF != 28 || m.Outfit.Outfit != OutfitDescWinter {
		t.Errorf("outfit for %.0fF: %s; want the measured 28F", m.OutfitLowF, m.Outfit.Outfit)
	}
	if m.Forecast[0].TempF != 38 {
		t.Errorf("first forecast hour = %.0f, want it to stay the forecast", m.Forecast[0].TempF)
	}
}
