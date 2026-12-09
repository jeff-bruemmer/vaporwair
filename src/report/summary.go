package report

import (
	"fmt"
	"strings"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// Summary prints a glance of a few lines: now, high and low, what to wear, air, and alerts.
// It is meant for a tmux pane or login message; Insights has the full picture.
func Summary(r *Renderer, w weather.Forecast, a []air.Forecast) {
	current := NewWindow(w, r.Now()).Current()
	now := []string{FormatTemperatureString(r.Round(current.Temperature), r.Round(current.ApparentTemperature), temperatureUnit)}
	if current.Summary != "" {
		now = append(now, current.Summary)
	}
	now = append(now, "wind "+FormatWindString(current.WindSpeed, current.WindBearing, current.WindGust, windSpeedUnit, false))
	fmt.Fprintf(r.TW, formatString, "Now", strings.Join(now, ", "))
	printHighLow(r, w)

	rec := GetClothingRecommendation(r, w, a)
	fmt.Fprintf(r.TW, formatString, "Outfit", rec.Outfit)
	if len(rec.Notes) > 0 {
		fmt.Fprintf(r.TW, formatString, "Tip", rec.Notes[0].Text)
	}

	aqi, ok := airQualityLine(a)
	if !ok {
		aqi = airQualityStatus(a)
	}
	fmt.Fprintf(r.TW, formatString, "Air Quality", aqi)

	if len(w.Alerts) > 0 {
		headline := alertHeadlineWithWindow(w.Alerts[0], r.Now())
		if more := len(w.Alerts) - 1; more > 0 {
			headline += fmt.Sprintf(" (+%d more)", more)
		}
		fmt.Fprintf(r.TW, formatString, "Alert", headline)
	} else if w.AlertsUnavailable {
		fmt.Fprintf(r.TW, formatString, "Alert", "could not check (rerun with -refresh)")
	}
	r.TW.Flush()
}
