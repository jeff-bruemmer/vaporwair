package report

import (
	"fmt"
	"strings"
)

// Summary prints a glance of a few lines: now, high and low, what to wear, air, and alerts.
// It is meant for a tmux pane or login message; Insights has the full picture.
func Summary(r *Renderer, m Model) {
	current := m.Current
	now := []string{FormatTemperatureString(current.TempF, current.FeelsLikeF, temperatureUnit)}
	if current.Point.Summary != "" {
		now = append(now, current.Point.Summary)
	}
	now = append(now, "wind "+current.WindString(false))
	fmt.Fprintf(r.TW, formatString, "Now", strings.Join(now, ", "))
	printHighLow(r, m)

	rec := m.Outfit
	fmt.Fprintf(r.TW, formatString, "Outfit", rec.Outfit)
	if len(rec.Notes) > 0 {
		fmt.Fprintf(r.TW, formatString, "Tip", rec.Notes[0].Text)
	}

	aqi, ok := airQualityLine(m)
	if !ok {
		aqi = m.AirStatus
	}
	fmt.Fprintf(r.TW, formatString, "Air Quality", aqi)

	if len(m.Alerts) > 0 {
		headline := alertHeadlineWithWindow(m.Alerts[0], m.Now)
		if more := len(m.Alerts) - 1; more > 0 {
			headline += fmt.Sprintf(" (+%d more)", more)
		}
		fmt.Fprintf(r.TW, formatString, "Alert", headline)
	} else if m.AlertsUnavailable {
		fmt.Fprintf(r.TW, formatString, "Alert", "could not check (rerun with -refresh)")
	}
	r.TW.Flush()
}
