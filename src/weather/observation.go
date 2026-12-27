package weather

import (
	"cmp"
	"math"
	"time"
)

// ObservationMaxAge is how old a station's reading may be and still stand for "now".
// Stations report about hourly, and a reading can take a while to be published.
const ObservationMaxAge = 90 * time.Minute

const (
	mphPerKmh     = 0.621371
	inHgPerPa     = 1 / 3386.389
	milesPerMeter = 0.000621371
)

// Observation is what the nearest station last measured. Fields a station did not report
// are nil or empty; a reading without a temperature is not kept at all.
type Observation struct {
	Station     string   `json:"station"`
	Time        float64  `json:"time"`
	Temperature float64  `json:"temperature"`
	DewPoint    *float64 `json:"dewPoint,omitempty"`
	Humidity    *float64 `json:"humidity,omitempty"` // 0.0 to 1.0
	WindSpeed   *float64 `json:"windSpeed,omitempty"`
	WindGust    *float64 `json:"windGust,omitempty"`
	WindBearing *float64 `json:"windBearing,omitempty"`
	Summary     string   `json:"summary,omitempty"`
}

// newObservation converts a NOAA reading to vaporwair's units, or returns nil when it has
// no temperature or no time.
func newObservation(p NOAAObservationProperties) *Observation {
	t, err := time.Parse(time.RFC3339, p.Timestamp)
	if err != nil || p.Temperature.Value == nil {
		return nil
	}
	return &Observation{
		Station:     p.StationID,
		Time:        float64(t.Unix()),
		Temperature: celsiusToFahrenheit(*p.Temperature.Value),
		DewPoint:    convert(p.Dewpoint, celsiusToFahrenheit),
		Humidity:    convert(p.RelativeHumidity, scale(0.01)),
		WindSpeed:   convert(p.WindSpeed, scale(mphPerKmh)),
		WindGust:    convert(p.WindGust, scale(mphPerKmh)),
		WindBearing: convert(p.WindDirection, scale(1)),
		Summary:     p.TextDescription,
	}
}

// Current reports whether the observation is recent enough to describe now.
func (o *Observation) Current(now time.Time) bool {
	return o != nil && recentReading(o.Time, now)
}

// recentReading reports whether a reading taken at a Unix time still stands for now.
func recentReading(at float64, now time.Time) bool {
	return math.Abs(float64(now.Unix())-at) <= ObservationMaxAge.Seconds()
}

// Over returns the forecast hour with the station's readings in place of the predicted
// ones. What the station left out stays as forecast, and feels-like follows the result.
func (o Observation) Over(hour DataPoint) DataPoint {
	hour.Temperature = o.Temperature
	hour.DewPoint = cmp.Or(o.DewPoint, hour.DewPoint)
	replace(&hour.Humidity, o.Humidity)
	if o.WindSpeed != nil {
		// A measured wind without a gust means no gusts, not an unknown one.
		hour.WindSpeed, hour.WindGust = *o.WindSpeed, 0
	}
	replace(&hour.WindGust, o.WindGust)
	replace(&hour.WindBearing, o.WindBearing)
	if o.Summary != "" {
		hour.Summary = o.Summary
	}
	hour.ApparentTemperature = calculateApparentTemperature(hour.Temperature, hour.Humidity, hour.WindSpeed)
	return hour
}

func replace(field, reading *float64) {
	if reading != nil {
		*field = *reading
	}
}

// convert applies f to a NOAA value, keeping null as nil.
func convert(v NOAAValue, f func(float64) float64) *float64 {
	if v.Value == nil {
		return nil
	}
	converted := f(*v.Value)
	return &converted
}

func scale(factor float64) func(float64) float64 {
	return func(v float64) float64 { return v * factor }
}
