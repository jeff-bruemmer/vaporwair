package weather

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

// A real station payload: Celsius and km/h, with a null gust and an empty description.
const sampleObservation = `{"stationId":"KDEN","timestamp":"2026-12-25T14:53:00+00:00","textDescription":"",
"temperature":{"value":3.3},"dewpoint":{"value":-10.6},"windDirection":{"value":250},
"windSpeed":{"value":9.36},"windGust":{"value":null},"relativeHumidity":{"value":35.35}}`

func parseObservation(t *testing.T, body string) *Observation {
	t.Helper()
	var p NOAAObservationProperties
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	return newObservation(p)
}

func TestObservationOverForecast(t *testing.T) {
	forecast := DataPoint{Time: 1, Temperature: 50, Humidity: 0.9, WindSpeed: 20, WindGust: 35, Summary: "Clear", PrecipProbability: 0.4}
	got := parseObservation(t, sampleObservation).Over(forecast)

	near := func(name string, got, want float64) {
		if math.Abs(got-want) > 0.05 {
			t.Errorf("%s = %.2f, want %.2f", name, got, want)
		}
	}
	near("temperature", got.Temperature, 37.94)
	near("dewpoint", *got.DewPoint, 12.92)
	near("humidity", got.Humidity, 0.35)
	near("wind", got.WindSpeed, 5.82)
	near("gust", got.WindGust, 0)
	near("bearing", got.WindBearing, 250)
	near("precip stays as forecast", got.PrecipProbability, 0.4)
	near("feels-like", got.ApparentTemperature, calculateApparentTemperature(got.Temperature, got.Humidity, got.WindSpeed))
	if got.Summary != "Clear" {
		t.Errorf("summary = %q, want the forecast's when the station has none", got.Summary)
	}
}

func TestObservationNeedsTemperature(t *testing.T) {
	if got := parseObservation(t, `{"timestamp":"2026-12-25T14:53:00+00:00","temperature":{"value":null}}`); got != nil {
		t.Errorf("observation without a temperature = %+v, want nil", got)
	}
}

func TestObservationCurrent(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	aged := func(age time.Duration) *Observation { return &Observation{Time: float64(now.Add(-age).Unix())} }
	if !aged(time.Hour).Current(now) || aged(2*time.Hour).Current(now) || (*Observation)(nil).Current(now) {
		t.Error("want an hour-old reading current, a two-hour-old or missing one not")
	}
}
