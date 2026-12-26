package report

import (
	"cmp"
	"slices"
	"sort"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// ClothingHours caps how far ahead clothing recommendations look.
const ClothingHours = 12

// ClothingMinHours is the shortest window, so a late-night check still covers a few hours.
const ClothingMinHours = 3

// Window is a forecast's hours seen from one moment: the hour in progress, the hours
// still to come, and the window clothing advice covers. It decides those boundaries once
// so every report and its JSON agree.
type Window struct {
	now       time.Time
	hours     []weather.DataPoint
	currently weather.DataPoint
}

// NewWindow builds the window for a forecast at now. The hours are sorted by start time.
func NewWindow(f weather.Forecast, now time.Time) *Window {
	hours := slices.Clone(f.Hourly.Data)
	slices.SortFunc(hours, func(a, b weather.DataPoint) int { return cmp.Compare(a.Time, b.Time) })
	return &Window{now: now, hours: hours, currently: f.Currently}
}

// Current returns the hour in progress, else the nearest future hour, else Currently.
func (w *Window) Current() weather.DataPoint {
	now := float64(w.now.Unix())
	for _, h := range w.hours {
		if h.Time <= now && now < h.Time+3600 {
			return h
		}
	}
	for _, h := range w.hours {
		if h.Time >= now {
			return h
		}
	}
	return w.currently
}

// withCurrent returns the window with p in place of the hour in progress, when p is that
// hour. The original window is unchanged.
func (w *Window) withCurrent(p weather.DataPoint) *Window {
	hours := slices.Clone(w.hours)
	for i, h := range hours {
		if h.Time == p.Time && h.Time <= float64(w.now.Unix()) {
			hours[i] = p
		}
	}
	return &Window{now: w.now, hours: hours, currently: w.currently}
}

// Upcoming returns at most n hours that start after now. The hour in progress is
// already covered by Current.
func (w *Window) Upcoming(n int) []weather.DataPoint {
	i := sort.Search(len(w.hours), func(i int) bool {
		return w.hours[i].Time > float64(w.now.Unix())
	})
	return Limit(w.hours[i:], n)
}

// FromCurrent returns the hours from the one in progress onward. NOAA's hourly feed can
// lag by an hour or two, so an hour that started within the last hour still counts.
func (w *Window) FromCurrent() []weather.DataPoint {
	hourStart := float64(w.now.Add(-time.Hour).Unix())
	i := sort.Search(len(w.hours), func(i int) bool {
		return w.hours[i].Time > hourStart
	})
	return w.hours[i:]
}

// Until returns the hours from the one in progress up to, but not including, end.
func (w *Window) Until(end time.Time) []weather.DataPoint {
	var hours []weather.DataPoint
	for _, h := range w.FromCurrent() {
		if h.Time >= float64(end.Unix()) {
			break
		}
		hours = append(hours, h)
	}
	return hours
}

// ClothingEnd is when the hours you'd dress for end: midnight, so an evening
// recommendation isn't driven by tomorrow's pre-dawn low. Late at night the window
// still spans at least ClothingMinHours, and never more than ClothingHours.
func (w *Window) ClothingEnd() time.Time {
	now := w.now
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	end := min(midnight.Unix(), now.Add(ClothingHours*time.Hour).Unix())
	end = max(end, now.Add(ClothingMinHours*time.Hour).Unix())
	return time.Unix(end, 0).In(now.Location())
}

// Limit returns at most the first n data points.
func Limit(hours []weather.DataPoint, n int) []weather.DataPoint {
	return hours[:min(len(hours), n)]
}
