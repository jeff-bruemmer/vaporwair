// This package computes when the sun is up, from coordinates and a date alone.
package sun

import (
	"math"
	"time"
)

// The sunrise equation: https://en.wikipedia.org/wiki/Sunrise_equation
// It is accurate to a minute or two away from the poles.
const (
	axialTilt  = 23.4397  // degrees
	perihelion = 102.9372 // degrees
	// horizon is the sun's altitude at sunrise: refraction and its radius put the
	// center below the horizon.
	horizon = -0.833 // degrees

	day = 24 * time.Hour
)

// epoch is the J2000 epoch, which the equation counts days from.
var epoch = time.Date(2000, time.January, 1, 12, 0, 0, 0, time.UTC)

// Times returns sunrise and sunset on t's date, in t's location. It reports false when
// the sun does not rise or does not set that day.
func Times(lat, lon float64, t time.Time) (rise, set time.Time, ok bool) {
	noon, half := daylight(lat, lon, t)
	if half <= 0 || half >= day/2 {
		return time.Time{}, time.Time{}, false
	}
	return noon.Add(-half), noon.Add(half), true
}

// IsUp reports whether the sun is up at t. It measures from the solar noon nearest t,
// which can be on the date before or after: where solar noon is late, daylight runs past
// midnight.
func IsUp(lat, lon float64, t time.Time) bool {
	noon, half := daylight(lat, lon, t)
	for _, days := range []int{-1, 1} {
		n, h := daylight(lat, lon, t.AddDate(0, 0, days))
		if t.Sub(n).Abs() < t.Sub(noon).Abs() {
			noon, half = n, h
		}
	}
	// Solar noons can be slightly over 24 hours apart, so polar day is its own case.
	polarDay := half >= day/2
	return polarDay || t.Sub(noon).Abs() < half
}

// daylight returns solar noon on t's date and half the length of its daylight: 0 in
// polar night, 12 hours in polar day.
func daylight(lat, lon float64, t time.Time) (noon time.Time, half time.Duration) {
	date := time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC)
	meanNoon := math.Round(date.Sub(epoch).Hours()/24) - lon/360

	anomaly := math.Mod(357.5291+0.98560028*meanNoon, 360)
	center := 1.9148*sin(anomaly) + 0.0200*sin(2*anomaly) + 0.0003*sin(3*anomaly)
	longitude := math.Mod(anomaly+center+180+perihelion, 360)
	transit := meanNoon + 0.0053*sin(anomaly) - 0.0069*sin(2*longitude)

	sinDeclination := sin(longitude) * sin(axialTilt)
	cosDeclination := math.Sqrt(1 - sinDeclination*sinDeclination)
	cosHourAngle := (sin(horizon) - sin(lat)*sinDeclination) / (cos(lat) * cosDeclination)
	hourAngle := math.Acos(max(-1, min(1, cosHourAngle)))

	noon = epoch.Add(time.Duration(transit * float64(day))).In(t.Location())
	return noon, time.Duration(hourAngle / (2 * math.Pi) * float64(day))
}

func sin(degrees float64) float64 { return math.Sin(degrees * math.Pi / 180) }
func cos(degrees float64) float64 { return math.Cos(degrees * math.Pi / 180) }
