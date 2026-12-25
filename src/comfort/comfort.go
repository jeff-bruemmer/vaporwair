// This package finds the most comfortable stretch of a forecast to be outside.
package comfort

import (
	"errors"
	"math"
	"slices"
	"time"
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

// Hour is what an hour is judged on, in the rounded values reports show, so a verdict
// agrees with the numbers printed beside it.
type Hour struct {
	Start      time.Time
	FeelsLikeF float64
	PrecipPct  float64
	WindMph    float64
}

// check is one way an hour can miss the limits.
type check struct {
	issue string
	// over is how far past the limit the hour is; 0 or less is comfortable.
	over func(Limits, Hour) float64
}

// checks lists every limit.
var checks = []check{
	{"too cold", func(l Limits, h Hour) float64 { return l.FeelsLowF - h.FeelsLikeF }},
	{"too hot", func(l Limits, h Hour) float64 { return h.FeelsLikeF - l.FeelsHighF }},
	{"too wet", func(l Limits, h Hour) float64 { return h.PrecipPct - l.PrecipMax }},
	{"too windy", func(l Limits, h Hour) float64 { return h.WindMph - l.WindMaxMph }},
}

// penalty is how uncomfortable an hour is: 0 within the limits, plus a point for each
// degree, mph, or percent beyond them.
func (l Limits) penalty(h Hour) float64 {
	total := 0.0
	for _, c := range checks {
		total += max(0, c.over(l, h))
	}
	return total
}

// Issues names the limits that some hour misses, such as "too cold". None is comfortable.
func (l Limits) Issues(hours []Hour) []string {
	issues := []string{}
	for _, c := range checks {
		if slices.ContainsFunc(hours, func(h Hour) bool { return c.over(l, h) > 0 }) {
			issues = append(issues, c.issue)
		}
	}
	return issues
}

// Best finds the least uncomfortable stretch of WindowHours consecutive hours, the
// earliest when several tie, and returns it as the range hours[start:end]. A comfortable
// stretch runs on for as long as it stays comfortable. The range is empty when no stretch
// is long enough. Hours must be in order.
func (l Limits) Best(hours []Hour) (start, end int) {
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
		return 0, 0
	}
	end = bestStart + l.WindowHours
	for bestPenalty == 0 && end < len(hours) && consecutive(hours[end-1:end+1]) && l.penalty(hours[end]) == 0 {
		end++
	}
	return bestStart, end
}

// consecutive reports whether each hour starts an hour after the one before it.
func consecutive(hours []Hour) bool {
	for i := 1; i < len(hours); i++ {
		if hours[i].Start.Sub(hours[i-1].Start) != time.Hour {
			return false
		}
	}
	return true
}
