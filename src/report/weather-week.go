package report

import "fmt"

// weekDayWidth reserves room for a long period name like "This Afternoon", so the
// Conditions column is cut to a width that fits any day label.
const weekDayWidth = len("This Afternoon")

func WeatherWeek(r *Renderer, m Model) {
	fmt.Fprintln(r.Out, r.Title("Week Ahead"))
	days := m.Days
	showGust := anyGustDays(days)

	// No humidity column: NOAA's daily periods don't include it.
	cols := []Column{{Name: "Day", MinWidth: weekDayWidth}, {Name: "Low", Unit: temperatureUnit}, {Name: "High", Unit: temperatureUnit}, {Name: "Precip", Unit: percentUnit}, {Name: "Wind", Unit: windSpeedUnit, MinWidth: windCellWidth}}
	if showGust {
		cols = append(cols, Column{Name: "Gust", Unit: windSpeedUnit})
	}
	cols = append(cols, Column{Name: "Conditions"})

	rows := make([][]string, 0, len(days))
	for _, day := range days {
		// Period name (e.g., "Today", "Monday") is clearer than abbreviated weekday
		dayLabel := day.Point.PeriodName
		if dayLabel == "" {
			dayLabel = day.Start.Format("Mon")
		}
		// A night period has no daytime high; NOAA's value is just the warmest hour left.
		high := "-"
		if day.High != nil {
			high = fmt.Sprintf("%.0f", *day.High)
		}
		precip, conditions := weekOutlook(day)
		row := []string{
			dayLabel,
			fmt.Sprintf("%.0f", day.Low),
			high,
			fmt.Sprintf("%.0f", precip),
			fmt.Sprintf("%.0f %s", day.WindMph, day.WindDir),
		}
		if showGust {
			row = append(row, optionalCell(day.GustMph))
		}
		row = append(row, conditions)
		rows = append(rows, row)
	}

	NewLayout(cols, rows, r.Width).Write(r.Out)
}

// weekOutlook returns the higher of a day's and its night's precipitation chance, and the
// day's conditions. A night that is wetter by a significant chance is named, so a high
// chance never sits unexplained beside "Sunny".
func weekOutlook(d Day) (precipPct float64, conditions string) {
	night := d.Overnight
	if night == nil || night.PrecipPct <= d.PrecipPct {
		return d.PrecipPct, d.Point.Summary
	}
	if night.Point.PrecipProbability < PrecipSignificantThreshold || night.Point.Summary == "" {
		return night.PrecipPct, d.Point.Summary
	}
	return night.PrecipPct, "Night: " + night.Point.Summary
}

// anyGustDays reports whether any day has a gust, so an all-blank Gust column can be dropped.
func anyGustDays(days []Day) bool {
	for _, d := range days {
		if d.GustMph != nil {
			return true
		}
	}
	return false
}
