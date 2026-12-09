package report

import (
	"fmt"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

func WeatherHourly(r *Renderer, w weather.Forecast, a []air.Forecast) {
	fmt.Fprintln(r.Out, r.Title("Hourly Summary"))
	hoursTable(r, r.LimitData(NewWindow(w, r.Now()).FromCurrent(), DefaultHourlyLimit), true)
}

// hoursTable prints one row per hour. Insights' Next Few Hours and the hourly report share it,
// so both use the same columns in the same order; detail adds dewpoint and humidity.
// Precip and Gust columns appear only when some hour has a value.
func hoursTable(r *Renderer, hours []weather.DataPoint, detail bool) {
	showPrecip, showGust := anyPrecip(hours), anyGust(hours)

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
		conditions := h.Summary
		if h.Summary == prevConditions {
			conditions = ""
		}
		prevConditions = h.Summary

		row := []string{
			r.FormatTime(h.Time),
			fmt.Sprintf("%.0f", r.Round(h.Temperature)),
			fmt.Sprintf("%.0f", r.Round(h.ApparentTemperature)),
		}
		if detail {
			row = append(row, fmt.Sprintf("%.0f", h.DewPoint))
		}
		if showPrecip {
			row = append(row, fmt.Sprintf("%.0f", r.ToPercent(h.PrecipProbability)))
		}
		if detail {
			row = append(row, fmt.Sprintf("%.0f", r.ToPercent(h.Humidity)))
		}
		row = append(row, fmt.Sprintf("%.0f %s", h.WindSpeed, DegreesToCardinal(h.WindBearing)))
		if showGust {
			row = append(row, gustCell(h.WindGust))
		}
		row = append(row, conditions)
		rows = append(rows, row)
	}

	NewLayout(cols, rows, r.Width).Write(r.Out)
}

// anyPrecip reports whether any data point has a chance of precipitation,
// so an all-zero Precip column can be dropped.
func anyPrecip(data []weather.DataPoint) bool {
	for _, d := range data {
		if d.PrecipProbability > 0 {
			return true
		}
	}
	return false
}
