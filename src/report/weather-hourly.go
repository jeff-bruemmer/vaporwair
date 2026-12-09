package report

import (
	"fmt"
)

func WeatherHourly(r *Renderer, m Model) {
	fmt.Fprintln(r.Out, r.Title("Hourly Summary"))
	hoursTable(r, m.HourlyHours(), true)
}

// hoursTable prints one row per hour. Insights' Next Few Hours and the hourly report share it,
// so both use the same columns in the same order; detail adds dewpoint and humidity.
// Precip and Gust columns appear only when some hour has a value.
func hoursTable(r *Renderer, hours []Hour, detail bool) {
	showPrecip, showGust := anyPrecip(hours), anyGustHours(hours)

	// Units live in the second header row so cells hold bare numbers and the table fits 80 columns.
	cols := []Column{{Name: "Time"}, {Name: "Temp", Unit: temperatureUnit}, {Name: "Feels", Unit: temperatureUnit}}
	if detail {
		cols = append(cols, Column{Name: "Dew", Unit: temperatureUnit})
	}
	if showPrecip {
		cols = append(cols, Column{Name: "Precip", Unit: percentUnit})
	}
	if detail {
		cols = append(cols, Column{Name: "Humid", Unit: percentUnit})
	}
	cols = append(cols, Column{Name: "Wind", Unit: windSpeedUnit, MinWidth: windCellWidth})
	if showGust {
		cols = append(cols, Column{Name: "Gust", Unit: windSpeedUnit})
	}
	cols = append(cols, Column{Name: "Conditions"})

	// Leave conditions blank when unchanged from the row above, so changes stand out.
	rows := make([][]string, 0, len(hours))
	prevConditions := ""
	for _, h := range hours {
		conditions := h.Point.Summary
		if h.Point.Summary == prevConditions {
			conditions = ""
		}
		prevConditions = h.Point.Summary

		row := []string{
			r.FormatTime(h.Point.Time),
			fmt.Sprintf("%.0f", h.TempF),
			fmt.Sprintf("%.0f", h.FeelsLikeF),
		}
		if detail {
			dewpoint := 0.0
			if h.DewpointF != nil {
				dewpoint = *h.DewpointF
			}
			row = append(row, fmt.Sprintf("%.0f", dewpoint))
		}
		if showPrecip {
			row = append(row, fmt.Sprintf("%.0f", h.PrecipPct))
		}
		if detail {
			row = append(row, fmt.Sprintf("%.0f", h.HumidityPct))
		}
		row = append(row, fmt.Sprintf("%.0f %s", h.WindMph, h.WindDir))
		if showGust {
			row = append(row, gustCell(h.GustMph))
		}
		row = append(row, conditions)
		rows = append(rows, row)
	}

	NewLayout(cols, rows, r.Width).Write(r.Out)
}

// anyPrecip reports whether any hour has a chance of precipitation,
// so an all-zero Precip column can be dropped.
func anyPrecip(hours []Hour) bool {
	for _, h := range hours {
		if h.Point.PrecipProbability > 0 {
			return true
		}
	}
	return false
}

// anyGustHours reports whether any hour has a gust, so an all-blank Gust column can be dropped.
func anyGustHours(hours []Hour) bool {
	for _, h := range hours {
		if h.GustMph != nil {
			return true
		}
	}
	return false
}

// gustCell formats a gust speed, or "-" for an hour or day without one.
func gustCell(g *float64) string {
	if g != nil {
		return fmt.Sprintf("%.0f", *g)
	}
	return "-"
}
