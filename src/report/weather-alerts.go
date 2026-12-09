package report

import (
	"fmt"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// WeatherAlertsReport displays a dedicated report for active weather alerts.
// This shows all available NOAA alert fields including onset time and expiration.
func WeatherAlertsReport(r *Renderer, w weather.Forecast, a []air.Forecast) {
	fmt.Fprintln(r.Out, r.Title("Weather Alerts"))

	if w.AlertsUnavailable {
		fmt.Fprintln(r.Out, alertsUnavailable)
		return
	}
	if len(w.Alerts) == 0 {
		fmt.Fprintln(r.Out, "No active weather alerts for this location.")
		fmt.Fprintln(r.Out)
		fmt.Fprintln(r.Out, "For the week ahead, run: vaporwair week")
		return
	}

	fmt.Fprintf(r.Out, "Active alerts: %d\n", len(w.Alerts))
	fmt.Fprintln(r.Out)

	for i, alert := range w.Alerts {
		if i > 0 {
			fmt.Fprintln(r.Out)
		}

		fmt.Fprintln(r.Out, AlertHeadline(alert.Title))

		if alert.Time > 0 {
			onsetTime := time.Unix(int64(alert.Time), 0)
			fmt.Fprintf(r.TW, "Effective:\t%s\n", onsetTime.Format("Mon Jan 2, 15:04 MST"))
		}

		if alert.Expires > 0 {
			expiryTime := time.Unix(int64(alert.Expires), 0)
			fmt.Fprintf(r.TW, "Expires:\t%s\n", expiryTime.Format("Mon Jan 2, 15:04 MST"))
		}

		// Before onset, count down to the start; once in effect, to the end
		now := r.Now()
		if onset := unixOrZero(alert.Time); onset.After(now) {
			fmt.Fprintf(r.TW, "Starts In:\t%s\n", hoursMinutes(onset.Sub(now)))
		} else if alert.Expires > 0 {
			if left := time.Unix(int64(alert.Expires), 0).Sub(now); left > 0 {
				fmt.Fprintf(r.TW, "Time Remaining:\t%s\n", hoursMinutes(left))
			}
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
