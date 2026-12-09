package report

import (
	"fmt"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// weekDayWidth reserves room for a long period name like "This Afternoon", so the
// Conditions column is cut to a width that fits any day label.
const weekDayWidth = len("This Afternoon")

func WeatherWeek(r *Renderer, w weather.Forecast, a []air.Forecast) {
	fmt.Fprintln(r.Out, r.Title("Week Ahead"))
	days := r.LimitData(w.Daily.Data, 7)
	showGust := anyGust(days)

	// No humidity column: NOAA's daily periods don't include it.
	cols := []Column{{Name: "Day", MinWidth: weekDayWidth}, {Name: "Low", Unit: temperatureUnit}, {Name: "High", Unit: temperatureUnit}, {Name: "Precip", Unit: percentUnit}, {Name: "Wind", Unit: windSpeedUnit, MinWidth: windCellWidth}}
	if showGust {
		cols = append(cols, Column{Name: "Gust", Unit: windSpeedUnit})
	}
	cols = append(cols, Column{Name: "Conditions"})

	rows := make([][]string, 0, len(days))
	for _, day := range days {
		// Period name (e.g., "Today", "Monday") is clearer than abbreviated weekday
		dayLabel := day.PeriodName
		if dayLabel == "" {
			dayLabel = time.Unix(int64(day.Time), 0).Format("Mon")
		}
		// A night period has no daytime high; NOAA's value is just the warmest hour left.
		high := "-"
		if !IsNightPeriod(day) {
			high = fmt.Sprintf("%.0f", day.TemperatureMax)
		}
		row := []string{
			dayLabel,
			fmt.Sprintf("%.0f", day.TemperatureMin),
			high,
			fmt.Sprintf("%.0f", r.ToPercent(day.PrecipProbability)),
			fmt.Sprintf("%.0f %s", day.WindSpeed, DegreesToCardinal(day.WindBearing)),
		}
		if showGust {
			row = append(row, gustCell(day.WindGust))
		}
		row = append(row, day.Summary)
		rows = append(rows, row)
	}

	NewLayout(cols, rows, r.Width).Write(r.Out)
}

// anyGust reports whether any data point has a gust, so an all-blank Gust column can be dropped.
func anyGust(data []weather.DataPoint) bool {
	for _, d := range data {
		if d.WindGust > 0 {
			return true
		}
	}
	return false
}

// gustCell formats a gust speed, or "-" for an hour or day without one.
func gustCell(g float64) string {
	if g > 0 {
		return fmt.Sprintf("%.0f", g)
	}
	return "-"
}
