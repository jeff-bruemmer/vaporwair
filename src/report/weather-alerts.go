package report

import (
	"fmt"
	"time"
)

// alertTimeLayout is a full date and time with its zone, since alerts can span days.
const alertTimeLayout = "Mon Jan 2, 15:04 MST"

// WeatherAlertsReport displays a dedicated report for active weather alerts.
// This shows all available NOAA alert fields including onset time and expiration.
func WeatherAlertsReport(r *Renderer, m Model) {
	fmt.Fprintln(r.Out, r.Title("Weather Alerts"))

	if m.AlertsUnavailable {
		fmt.Fprintln(r.Out, alertsUnavailable)
		return
	}
	if len(m.Alerts) == 0 {
		fmt.Fprintln(r.Out, "No active weather alerts for this location.")
		fmt.Fprintln(r.Out)
		fmt.Fprintln(r.Out, "For the week ahead, run: vaporwair week")
		return
	}

	fmt.Fprintf(r.Out, "Active alerts: %d\n", len(m.Alerts))
	fmt.Fprintln(r.Out)

	for i, alert := range m.Alerts {
		if i > 0 {
			fmt.Fprintln(r.Out)
		}

		fmt.Fprintln(r.Out, AlertHeadline(alert.Title))

		if !alert.Onset.IsZero() {
			fmt.Fprintf(r.TW, "Effective:\t%s\n", alert.Onset.Format(alertTimeLayout))
		}
		if !alert.Expires.IsZero() {
			fmt.Fprintf(r.TW, "Expires:\t%s\n", alert.Expires.Format(alertTimeLayout))
		}

		// Before onset, count down to the start; once in effect, to the end
		if alert.Onset.After(m.Now) {
			fmt.Fprintf(r.TW, "Starts In:\t%s\n", hoursMinutes(alert.Onset.Sub(m.Now)))
		} else if alert.Expires.After(m.Now) {
			fmt.Fprintf(r.TW, "Time Remaining:\t%s\n", hoursMinutes(alert.Expires.Sub(m.Now)))
		}

		printAlertSections(r, alert.Description, "Time Remaining:")
		r.TW.Flush()
	}
}

// hoursMinutes renders a duration as "9 hours, 48 minutes", or "48 minutes" under an hour.
func hoursMinutes(d time.Duration) string {
	hours := int(d.Hours())
	minutes := plural(int(d.Minutes())%60, "minute")
	if hours > 0 {
		return plural(hours, "hour") + ", " + minutes
	}
	return minutes
}

// plural formats a count with its unit, e.g. "1 hour", "48 minutes".
func plural(n int, unit string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, unit)
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
