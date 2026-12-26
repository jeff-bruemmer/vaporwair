package report

import (
	"cmp"
	"fmt"
	"strings"
)

// WeatherDaily displays comprehensive daily forecast with all available NOAA fields.
// There is no overall summary on top: NOAA's is the first day's forecast, shown below.
func WeatherDaily(r *Renderer, m Model) {
	fmt.Fprintln(r.Out, r.Title("Daily Forecast"))

	data := m.Days

	// Collect every day's fields first, so all days share one label column.
	// tabwriter sizes each flush separately, which made the columns shift from day to day.
	days := make([][]LabeledText, len(data))
	var labels []string
	for i, day := range data {
		days[i] = dailyFields(r, day)
		for _, f := range days[i] {
			labels = append(labels, f.Label)
		}
	}
	labelWidth := LabelWidth(labels...)
	wrapWidth := max(r.Width-labelWidth, 30)
	indent := strings.Repeat(" ", labelWidth)

	for i, day := range data {
		if i > 0 {
			fmt.Fprintln(r.Out)
		}

		dayLabel := day.Point.PeriodName
		if dayLabel == "" {
			dayLabel = day.Start.Format("Monday, Jan 2")
		}
		fmt.Fprintln(r.Out, r.Bold(dayLabel))

		for _, f := range days[i] {
			lines := r.WrapText(f.Text, wrapWidth)
			fmt.Fprintf(r.Out, "%-*s%s\n", labelWidth, f.Label+":", strings.Join(lines, "\n"+indent))
		}
	}
}

// dailyFields returns one day's labeled values, in display order.
func dailyFields(r *Renderer, day Day) []LabeledText {
	var fields []LabeledText
	add := func(label, format string, args ...any) {
		fields = append(fields, LabeledText{Label: label, Text: fmt.Sprintf(format, args...)})
	}

	// Temperature information (0F and below are real readings, so no "> 0" guards).
	// A night period has no daytime high; NOAA's value is just the warmest hour left.
	if day.High != nil {
		add("High", "%.0f%s", *day.High, temperatureUnit)
	}
	add("Low", "%.0f%s", day.Low, temperatureUnit)
	if day.Sun != nil && !day.Night {
		add("Daylight", "%s", day.Sun)
	}
	if day.Point.TemperatureTrend != "" {
		add("Temperature Trend", "%s", day.Point.TemperatureTrend)
	}

	if day.Point.PrecipProbability > 0 {
		add(GetPrecipTypeOrDefault(day.Point.PrecipType)+" Chance", "%.0f%s", day.PrecipPct, percentUnit)
	}

	if day.Point.WindSpeed > 0 {
		add("Wind", "%s", day.WindString(true))
	}

	if day.Point.Humidity > 0 {
		add("Humidity", "%.0f%s", day.HumidityPct, percentUnit)
	}
	// NOAA's daily periods usually omit dewpoint (stored as 0). A converted Celsius
	// reading is essentially never exactly 0F, so 0 here means missing.
	if day.DewpointF != nil {
		add("Dewpoint", "%.0f%s", *day.DewpointF, temperatureUnit)
	}

	// Pressure and visibility come from a live observation, so only today has them
	if day.PressureInHg != nil {
		add("Pressure", "%.2f %s", *day.PressureInHg, pressureUnit)
	}
	if day.VisibilityMi != nil {
		add("Visibility", "%.0f %s", *day.VisibilityMi, distanceUnit)
	}

	if day.Point.DetailedForecast != "" {
		add("Forecast", "%s", r.AddPeriod(day.Point.DetailedForecast))
	} else if day.Point.Summary != "" {
		add("Summary", "%s", r.AddPeriod(day.Point.Summary))
	}

	if night := day.Overnight; night != nil {
		if night.Point.PrecipProbability > 0 {
			add("Night "+GetPrecipTypeOrDefault(night.Point.PrecipType), "%.0f%s", night.PrecipPct, percentUnit)
		}
		if night.Point.WindSpeed > 0 {
			add("Night Wind", "%s", night.WindString(true))
		}
		if text := cmp.Or(night.Point.DetailedForecast, night.Point.Summary); text != "" {
			add("Night Forecast", "%s", r.AddPeriod(text))
		}
	}
	return fields
}
