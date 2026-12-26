package report

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// AirQuality prints AQI levels for each forecast day and pollutant.
func AirQuality(r *Renderer, m Model) {
	fmt.Fprintln(r.Out, r.Title("Air Quality Forecast"))

	// Category data can exist even when the numeric AQI is still pending (-1)
	hasData := false
	for _, f := range m.Air {
		if f.Category != "" {
			hasData = true
			break
		}
	}
	if !hasData {
		fmt.Fprintln(r.Out, "No air quality data available.")
		return
	}

	// Same layout as the other tables: the date shows once per day, and each day's
	// pollutants are sorted by name so rows line up from one day to the next.
	rows := slices.Clone(m.Air)
	slices.SortStableFunc(rows, func(x, y AirRow) int {
		return cmp.Or(
			cmp.Compare(strings.TrimSpace(x.Date), strings.TrimSpace(y.Date)),
			cmp.Compare(x.Pollutant, y.Pollutant))
	})
	anyPending := false
	prevDate := ""
	airRows := make([][]string, 0, len(rows))
	for _, f := range rows {
		date := formatAQIDate(f.Date)
		day := date
		if date == prevDate {
			day = ""
		}
		prevDate = date

		aqi := "pending"
		if f.AQI != nil {
			aqi = fmt.Sprint(*f.AQI)
		} else {
			anyPending = true
		}
		airRows = append(airRows, []string{day, f.Pollutant, aqi, AQICategory(f.Category)})
	}
	NewLayout([]Column{{Name: "Day"}, {Name: "Pollutant"}, {Name: "AQI"}, {Name: "Category"}}, airRows, r.Width).Write(r.Out)

	if anyPending {
		fmt.Fprintln(r.Out, "\nNote: 'pending' AQI values are published later in the day.")
	}
}

// formatAQIDate turns AirNow's "2025-10-24" into "Fri Oct 24", leaving unparseable dates as-is.
func formatAQIDate(d string) string {
	d = strings.TrimSpace(d)
	t, err := time.Parse(airDateLayout, d)
	if err != nil {
		return d
	}
	return t.Format("Mon Jan 2")
}
