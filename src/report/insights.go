package report

import (
	"fmt"
	"strings"
)

// conditionsSection prints today's forecast paragraph and current conditions.
func conditionsSection(r *Renderer, m Model) {
	if m.Today == nil {
		return
	}
	daily := m.Today.Point

	// Name the section after NOAA's period ("This Afternoon", "Tonight") so it's right at any hour.
	fmt.Fprintln(r.TW, r.Title(periodLabel(m)))
	summary := daily.DetailedForecast
	if summary == "" {
		summary = daily.Summary
	}
	if summary != "" {
		fmt.Fprintln(r.TW, strings.Join(r.WrapText(r.AddPeriod(summary), r.Width), "\n"))
	}
	fmt.Fprintln(r.TW)

	fmt.Fprintln(r.TW, r.Title("Current Conditions"))
	conditionFields(r, m)
}

// InsightsReport provides today's forecast, what to wear, and next few hours.
func InsightsReport(r *Renderer, m Model) {
	WeatherAlerts(r, m)

	conditionsSection(r, m)
	r.TW.Flush()

	fmt.Fprintln(r.Out)
	ClothingSummary(r, m)

	// Next few hours: the hourly report's table, without dewpoint and humidity
	fmt.Fprintln(r.Out)
	fmt.Fprintln(r.Out, r.Title("Next Few Hours"))
	hoursTable(r, m.Next, false)
	fmt.Fprintln(r.Out)
}
