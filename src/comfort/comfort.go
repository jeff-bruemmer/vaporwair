// This package finds the most comfortable stretch of a forecast to be outside.
package comfort

import (
	"errors"
	"math"

	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// Limits are what counts as comfortable outside. They live in the config file.
type Limits struct {
	FeelsLowF   float64 `json:"feelslow"`
	FeelsHighF  float64 `json:"feelshigh"`
	WindMaxMph  float64 `json:"windmax"`
	PrecipMax   float64 `json:"precipmax"`   // percent chance
	WindowHours int     `json:"windowhours"` // shortest stretch worth going out for
	Daylight    bool    `json:"daylight"`    // only while the sun is up
}

// Defaults suit a run or a brisk walk.
func Defaults() Limits {
	return Limits{FeelsLowF: 40, FeelsHighF: 75, WindMaxMph: 15, PrecipMax: 20, WindowHours: 2, Daylight: true}
}

// Validate reports limits that no hour, or no window, could meet.
func (l Limits) Validate() error {
	if l.FeelsLowF > l.FeelsHighF {
		return errors.New("comfort: feelslow is above feelshigh")
	}
	if l.WindowHours < 1 || l.WindowHours > 24 {
		return errors.New("comfort: windowhours must be from 1 to 24")
	}
	return nil
}

// check is one way an hour can miss the limits.
type check struct {
	issue string
	// over is how far past the limit the hour is, in the units reports show; 0 or less
	// is comfortable.
	over func(Limits, weather.DataPoint) float64
}

// checks lists every limit. Values are rounded first, so a verdict agrees with the
// numbers printed beside it.
var checks = []check{
	{"too cold", func(l Limits, h weather.DataPoint) float64 { return l.FeelsLowF - math.Round(h.ApparentTemperature) }},
	{"too hot", func(l Limits, h weather.DataPoint) float64 { return math.Round(h.ApparentTemperature) - l.FeelsHighF }},
	{"too wet", func(l Limits, h weather.DataPoint) float64 { return math.Round(h.PrecipProbability*100) - l.PrecipMax }},
	{"too windy", func(l Limits, h weather.DataPoint) float64 { return math.Round(h.WindSpeed) - l.WindMaxMph }},
}

// penalty is how uncomfortable an hour is: 0 within the limits, plus a point for each
// degree, mph, or percent beyond them.
func (l Limits) penalty(h weather.DataPoint) float64 {
	total := 0.0
	for _, c := range checks {
		total += max(0, c.over(l, h))
	}
	return total
}

// Issues names the limits that some hour misses, such as "too cold". None is comfortable.
func (l Limits) Issues(hours []weather.DataPoint) []string {
	issues := []string{}
	for _, c := range checks {
		for _, h := range hours {
			if c.over(l, h) > 0 {
				issues = append(issues, c.issue)
				break
			}
		}
	}
	return issues
}

// Best returns the least uncomfortable stretch of WindowHours consecutive hours, the
// earliest when several tie. A comfortable stretch runs on for as long as it stays
// comfortable. It returns nil when no stretch is long enough. Hours must be in order.
func (l Limits) Best(hours []weather.DataPoint) []weather.DataPoint {
	bestStart, bestPenalty := -1, math.Inf(1)
	for start := 0; start+l.WindowHours <= len(hours); start++ {
		window := hours[start : start+l.WindowHours]
		if !consecutive(window) {
			continue
		}
		total := 0.0
		for _, h := range window {
			total += l.penalty(h)
		}
		if total < bestPenalty {
			bestStart, bestPenalty = start, total
		}
	}
	if bestStart < 0 {
		return nil
	}
	end := bestStart + l.WindowHours
	for bestPenalty == 0 && end < len(hours) && consecutive(hours[end-1:end+1]) && l.penalty(hours[end]) == 0 {
		end++
	}
	return hours[bestStart:end]
}

// consecutive reports whether each hour starts an hour after the one before it.
func consecutive(hours []weather.DataPoint) bool {
	for i := 1; i < len(hours); i++ {
		if hours[i].Time-hours[i-1].Time != 3600 {
			return false
		}
	}
	return true
}
