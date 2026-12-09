package report

import (
	"fmt"
	"strings"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// conditionsSection prints today's forecast paragraph and current conditions.
func conditionsSection(r *Renderer, w weather.Forecast, a []air.Forecast) {
	daily := w.Daily.Data[0]

	// Name the section after NOAA's period ("This Afternoon", "Tonight") so it's right at any hour.
	fmt.Fprintln(r.TW, r.Title(periodLabel(w)))
	summary := daily.DetailedForecast
	if summary == "" {
		summary = daily.Summary
	}
	if summary != "" {
		fmt.Fprintln(r.TW, strings.Join(r.WrapText(r.AddPeriod(summary), r.Width), "\n"))
	}
	fmt.Fprintln(r.TW)

	fmt.Fprintln(r.TW, r.Title("Current Conditions"))
	conditionFields(r, w, a)
}

// futureHours returns up to n hours that start after now. The hour in progress is
// already covered by Current Conditions.
func futureHours(r *Renderer, w weather.Forecast, n int) []weather.DataPoint {
	now := float64(r.Now().Unix())
	for i, h := range w.Hourly.Data {
		if h.Time > now {
			return r.LimitData(w.Hourly.Data[i:], n)
		}
	}
	return nil
}

// InsightsReport provides today's forecast, what to wear, and next few hours.
func InsightsReport(r *Renderer, w weather.Forecast, a []air.Forecast) {
	WeatherAlerts(r, w)

	conditionsSection(r, w, a)
	r.TW.Flush()

	fmt.Fprintln(r.Out)
	ClothingSummary(r, w, a)

	// Next few hours: the hourly report's table, without dewpoint and humidity
	fmt.Fprintln(r.Out)
	fmt.Fprintln(r.Out, r.Title("Next Few Hours"))
	hoursTable(r, futureHours(r, w, DefaultMaxHours), false)
	fmt.Fprintln(r.Out)
}
