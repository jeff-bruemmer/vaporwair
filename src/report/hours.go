package report

import (
	"cmp"
	"fmt"
	"strings"
	"time"
)

// MaxHours is the most hours the hourly report can show. NOAA forecasts about 6.5 days.
const MaxHours = 168

// minDayPrefix is the shortest weekday abbreviation accepted: "wed", not "we".
const minDayPrefix = 3

// HourRange is which hours the hourly report shows: one day's when Day is set, else the
// next Count. The zero value is the default range.
type HourRange struct {
	Count int
	Day   string // "today", "tomorrow", or a weekday such as "wed"
}

// ParseDay returns the date a day name means at now: today, tomorrow, or the next such
// weekday, counting today.
func ParseDay(name string, now time.Time) (time.Time, error) {
	name = strings.ToLower(name)
	switch name {
	case "today":
		return now, nil
	case "tomorrow":
		return now.AddDate(0, 0, 1), nil
	}
	if len(name) >= minDayPrefix {
		for i := range 7 {
			day := now.AddDate(0, 0, i)
			if strings.HasPrefix(strings.ToLower(day.Weekday().String()), name) {
				return day, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("unknown day %q; use today, tomorrow, or a weekday such as wed", name)
}

// resolve returns the hours in the range, from hours that start with the one in progress,
// and the date they are for when the range names a day.
func (hr HourRange) resolve(hours []Hour, now time.Time) ([]Hour, *time.Time) {
	if hr.Day == "" {
		return hours[:min(len(hours), cmp.Or(hr.Count, DefaultHourlyLimit))], nil
	}
	day, err := ParseDay(hr.Day, now)
	if err != nil {
		return nil, nil
	}
	var selected []Hour
	for _, h := range hours {
		if sameDate(h.Start, day) {
			selected = append(selected, h)
		}
	}
	return selected, &day
}

func sameDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}
