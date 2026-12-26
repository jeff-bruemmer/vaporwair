package report

import (
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// CapitalizeFirst capitalizes the first letter of a string.
// Handles special cases like "rain/snow" -> "Rain/Snow".
func CapitalizeFirst(s string) string {
	if len(s) == 0 {
		return s
	}

	if s == "rain/snow" {
		return "Rain/Snow"
	}

	runes := []rune(s)
	if runes[0] >= 'a' && runes[0] <= 'z' {
		runes[0] = runes[0] - 32
	}

	return string(runes)
}

// GetPrecipTypeOrDefault returns a capitalized precipitation type string,
// or "Precipitation" as the default if the input is empty.
func GetPrecipTypeOrDefault(precipType string) string {
	if precipType != "" {
		return CapitalizeFirst(precipType)
	}
	return "Precipitation"
}

// FormatTemperatureString returns a temperature string with "feels like" if the difference exceeds threshold.
// Uses FeelsLikeDiffThreshold (3°F) to determine when to show the "feels like" temperature.
func FormatTemperatureString(actual, feelsLike float64, unit string) string {
	diff := feelsLike - actual
	if diff > FeelsLikeDiffThreshold || diff < -FeelsLikeDiffThreshold {
		return fmt.Sprintf("%.0f%s (feels %.0f%s)", actual, unit, feelsLike, unit)
	}
	return fmt.Sprintf("%.0f%s", actual, unit)
}

// FormatTemperatureWithFeelsLike prints temperature with "feels like" if the difference exceeds threshold.
// Uses FeelsLikeDiffThreshold (3°F) to determine when to show the "feels like" temperature.
func FormatTemperatureWithFeelsLike(tw *tabwriter.Writer, label string, actual, feelsLike float64, unit string) {
	diff := feelsLike - actual
	if diff > FeelsLikeDiffThreshold || diff < -FeelsLikeDiffThreshold {
		fmt.Fprintf(tw, "%s:\t%.0f%s (feels like %.0f%s)\n", label, actual, unit, feelsLike, unit)
	} else {
		fmt.Fprintf(tw, "%s:\t%.0f%s\n", label, actual, unit)
	}
}

// airDateLayout is the form of an AirNow forecast date.
const airDateLayout = time.DateOnly

// airOn returns the forecasts for date's day, in any order. AirNow dates are the
// location's, so date must be in the forecast's time zone.
func airOn(a []air.Forecast, date time.Time) []air.Forecast {
	day := date.Format(airDateLayout)
	var on []air.Forecast
	for _, f := range a {
		if strings.TrimSpace(f.DateForecast) == day {
			on = append(on, f)
		}
	}
	return on
}

// GetHighestAQIForToday finds the maximum AQI value among the air quality forecasts for
// now's date. Returns the AQI value, pollutant particle name, and category description.
// Returns (-1, "", "") if no valid data is available.
func GetHighestAQIForToday(a []air.Forecast, now time.Time) (aqi int, particle, category string) {
	aqi = -1

	for _, measurement := range airOn(a, now) {
		if measurement.AQI > aqi {
			aqi = measurement.AQI
			particle = measurement.ParameterName
			category = measurement.Category.Name
		}
	}

	return aqi, particle, category
}

// DegreesToCardinal converts wind bearing in degrees to cardinal direction.
func DegreesToCardinal(degrees float64) string {
	directions := []string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}
	index := int((degrees + 11.25) / 22.5)
	return directions[index%16]
}

// LabeledText is one labeled section of a longer piece of text.
type LabeledText struct {
	Label string
	Text  string
}

// ParseNWSDescription splits an NWS alert description of the form
// "* WHAT...text * WHERE...text" into labeled sections ("What", "Where").
// Returns nil if the description doesn't follow that structure.
func ParseNWSDescription(desc string) []LabeledText {
	normalized := strings.Join(strings.Fields(desc), " ")
	if !strings.HasPrefix(normalized, "* ") {
		return nil
	}

	var sections []LabeledText
	for _, part := range strings.Split(normalized[2:], " * ") {
		label, text, ok := strings.Cut(part, "...")
		if !ok || label == "" || label != strings.ToUpper(label) {
			return nil
		}
		sections = append(sections, LabeledText{
			Label: CapitalizeFirst(strings.ToLower(label)),
			Text:  strings.TrimSpace(text),
		})
	}
	return sections
}

// FormatUntil formats a future time as clock time with a relative offset, e.g. "Wed 05:00 (in 15h)".
// The weekday is omitted when t falls on the same day as now.
func FormatUntil(t, now time.Time) string {
	at := clockAt(t, now)
	d := t.Sub(now)
	if d <= 0 {
		return at
	}
	return fmt.Sprintf("%s (in %s)", at, FormatDuration(d))
}

// clockAt formats t as "15:04", or "Mon 15:04" when it falls on a different day than ref.
func clockAt(t, ref time.Time) string {
	if !sameDate(t, ref) {
		return t.Format("Mon 15:04")
	}
	return t.Format(clockLayout)
}

// clockRange formats a span as clock times, e.g. "06:55-18:24".
func clockRange(start, end time.Time) string {
	return start.Format(clockLayout) + "-" + end.Format(clockLayout)
}

// AlertHeadline marks an alert title in plain ASCII, e.g. "! WINTER STORM WARNING".
// Output is black and white, so the marker and capitals carry the emphasis.
func AlertHeadline(title string) string {
	return "! " + strings.ToUpper(title)
}

// alertHeadlineWithWindow is an alert's headline followed by when it applies, e.g.
// "! FROST ADVISORY | Wed 00:00-05:00 (starts in 4h)".
func alertHeadlineWithWindow(a Alert, now time.Time) string {
	headline := AlertHeadline(a.Title)
	if window := FormatAlertWindow(a.Onset, a.Ends, now); window != "" {
		headline += " | " + window
	}
	return headline
}

// aqiConcern lists the EPA categories at which outdoor activity should be limited.
var aqiConcern = map[string]bool{
	"Unhealthy for Sensitive Groups": true,
	"Unhealthy":                      true,
	"Very Unhealthy":                 true,
	"Hazardous":                      true,
}

// AQICategory returns the EPA category name, with a trailing " !" when it is
// "Unhealthy for Sensitive Groups" or worse, so severity reads without color.
func AQICategory(name string) string {
	if aqiConcern[name] {
		return name + " !"
	}
	return name
}

// FeelsLikeRange returns the coldest feels-like temperature (and the hour it occurs)
// and the warmest actual temperature over hours. It falls back to the first daily
// period's low and high, with a zero coldestAt, when hours is empty.
func FeelsLikeRange(w weather.Forecast, hours []weather.DataPoint) (coldest, warmest, coldestAt float64) {
	if len(hours) == 0 {
		if len(w.Daily.Data) > 0 {
			return w.Daily.Data[0].TemperatureMin, w.Daily.Data[0].TemperatureMax, 0
		}
		return 0, 0, 0
	}
	coldest, warmest, coldestAt = hours[0].ApparentTemperature, hours[0].Temperature, hours[0].Time
	for _, h := range hours[1:] {
		if h.ApparentTemperature < coldest {
			coldest, coldestAt = h.ApparentTemperature, h.Time
		}
		warmest = max(warmest, h.Temperature)
	}
	return coldest, warmest, coldestAt
}

// FormatAlertWindow describes when an alert applies relative to now:
// "until Wed 05:00 (in 9h)" once it is in effect, or "Wed 00:00-05:00 (starts in 4h)"
// before its onset. A zero onset or expiry is left out.
func FormatAlertWindow(onset, ends, now time.Time) string {
	if onset.IsZero() || !onset.After(now) {
		if ends.IsZero() {
			return ""
		}
		return "until " + FormatUntil(ends, now)
	}
	window := clockAt(onset, now)
	if !ends.IsZero() {
		window += "-" + clockAt(ends, onset)
	}
	return fmt.Sprintf("%s (starts in %s)", window, FormatDuration(onset.Sub(now)))
}

// unixOrZero converts a Unix timestamp to a time in loc, mapping 0 (missing) to the zero time.
func unixOrZero(t float64, loc *time.Location) time.Time {
	if t <= 0 {
		return time.Time{}
	}
	return time.Unix(int64(t), 0).In(loc)
}

// FormatDuration renders a positive duration compactly: "45m", "4h", "2d".
func FormatDuration(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// Location is the forecast's time zone. When the zone is missing or unknown to this
// system, it is fallback, with an error that says why.
func Location(w weather.Forecast, fallback *time.Location) (*time.Location, error) {
	// LoadLocation("") would mean UTC.
	if w.Timezone == "" {
		return fallback, errors.New("the forecast has no time zone")
	}
	loc, err := time.LoadLocation(w.Timezone)
	if err != nil {
		return fallback, err
	}
	return loc, nil
}

// DropPast removes what a forecast has outlived by now: expired alerts, daily periods that
// have ended, and air forecasts for earlier days. A cache shown offline can be a day old.
// It never writes to the slices it is given, since the caller saves them afterwards.
func DropPast(w weather.Forecast, a []air.Forecast, now time.Time) (weather.Forecast, []air.Forecast) {
	// A period has ended once the next one has started. The last is kept, so Data[0] exists.
	for len(w.Daily.Data) > 1 && w.Daily.Data[1].Time <= float64(now.Unix()) {
		w.Daily.Data = w.Daily.Data[1:]
	}
	// A day's entry lasts until the next morning. Once its daytime is over, its night is current.
	if len(w.Daily.Data) > 0 {
		today := w.Daily.Data[0]
		if today.Overnight != nil && today.End > 0 && today.End <= float64(now.Unix()) {
			w.Daily.Data = append([]weather.DataPoint{*today.Overnight}, w.Daily.Data[1:]...)
		}
	}

	var alerts []weather.Alert
	for _, alert := range w.Alerts {
		if alert.Ends == 0 || alert.Ends > float64(now.Unix()) {
			alerts = append(alerts, alert)
		}
	}
	w.Alerts = alerts

	// AirNow dates are the location's, so "today" is too. Without a zone, now's will do.
	loc, _ := Location(w, now.Location())
	today := now.In(loc).Format(airDateLayout)
	var current []air.Forecast
	for _, f := range a {
		if strings.TrimSpace(f.DateForecast) >= today {
			current = append(current, f)
		}
	}
	return w, current
}
