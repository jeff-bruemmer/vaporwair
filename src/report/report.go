package report

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	minwidth = 10
	tabwidth = 0
	padding  = 2
	padchar  = ' '
	flags    = 0
)

// Unit symbols. Output is ASCII only, so temperatures read "46F".
// Symbol units attach to the number ("46F", "83%"); word units take a space ("6 mph").
var temperatureUnit = "F"
var windSpeedUnit = "mph"
var pressureUnit = "inHg"
var distanceUnit = "miles"
var percentUnit = "%"

// MaxReportWidth caps line length so reports stay readable on wide terminals.
const MaxReportWidth = 80

// Format string for tabwriter label/value rows
const formatString = "%s:\t%s\n" // e.g., "Currently: Mostly Cloudy"

// winsize struct for terminal size detection
type winsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

// GetTerminalWidth detects the current terminal width. When stdout isn't a terminal
// (output is piped), it uses $COLUMNS if set, else 80 columns.
func GetTerminalWidth() int {
	ws := &winsize{}
	retCode, _, _ := syscall.Syscall(syscall.SYS_IOCTL,
		uintptr(syscall.Stdout),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(ws)))

	if int(retCode) != -1 && ws.Col != 0 {
		return int(ws.Col)
	}
	if cols, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && cols > 0 {
		return cols
	}
	return 80
}

// printHighLow prints today's high and low. In the evening NOAA's first period is a night
// with no daytime high (its "high" is just the warmest hour left tonight, about the current
// temperature), so it prints tonight's low and tomorrow's high instead.
func printHighLow(r *Renderer, m Model) {
	if m.Today == nil {
		return
	}
	first := *m.Today
	if first.High != nil {
		fmt.Fprintf(r.TW, "High / Low:\t%.0f%s / %.0f%s\n", *first.High, temperatureUnit, first.Low, temperatureUnit)
		return
	}
	fmt.Fprintf(r.TW, "Low %s:\t%.0f%s\n", first.Point.PeriodName, first.Low, temperatureUnit)
	if len(m.Days) > 1 {
		next := m.Days[1]
		label := next.Point.PeriodName
		if label == "" {
			label = "Tomorrow"
		}
		high := 0.0
		if next.High != nil {
			high = *next.High
		}
		fmt.Fprintf(r.TW, "High %s:\t%.0f%s\n", label, high, temperatureUnit)
	}
}

// printDaylight prints the next sunset's daylight: today's, or after dark the next day's.
func printDaylight(r *Renderer, m Model) {
	for _, d := range m.Days {
		if d.Sun == nil || !d.Sun.Set.After(m.Now) {
			continue
		}
		label := "Daylight"
		if !sameDate(d.Start, m.Now) && d.Point.PeriodName != "" {
			label += " " + d.Point.PeriodName
		}
		fmt.Fprintf(r.TW, formatString, label, d.Sun)
		return
	}
}

// conditionFields prints Insights' current-conditions list: what you'd decide on now.
// Pressure and visibility are left to the daily report.
func conditionFields(r *Renderer, m Model) {
	if m.Today == nil {
		return
	}
	daily := m.Today.Point
	current := m.Current

	FormatTemperatureWithFeelsLike(r.TW, "Temperature", current.TempF, current.FeelsLikeF, temperatureUnit)
	printHighLow(r, m)
	printDaylight(r, m)
	if daily.TemperatureTrend != "" {
		fmt.Fprintf(r.TW, formatString, "Temperature Trend", daily.TemperatureTrend)
	}

	// A low chance is noise; Next Few Hours shows any chance hour by hour.
	if daily.PrecipProbability >= PrecipSignificantThreshold {
		fmt.Fprintf(r.TW, "%s Chance:\t%.0f%s\n",
			GetPrecipTypeOrDefault(daily.PrecipType),
			m.Today.PrecipPct,
			percentUnit)
	}

	fmt.Fprintf(r.TW, "Humidity:\t%.0f%s\n", current.HumidityPct, percentUnit)
	if current.DewpointF != nil {
		fmt.Fprintf(r.TW, "Dewpoint:\t%.0f%s\n", *current.DewpointF, temperatureUnit)
	}

	windStr := current.WindString(true)
	fmt.Fprintf(r.TW, "Wind:\t%s\n", windStr)

	if aqi, ok := airQualityLine(m); ok {
		fmt.Fprintf(r.TW, formatString, "Air Quality", aqi)
	}
	if m.Observed != nil {
		fmt.Fprintf(r.TW, formatString, "Observed", fmt.Sprintf("%s at %s", m.Observed.Station, m.Observed.At.Format(clockLayout)))
	}
}

// airQualityLine formats today's highest AQI, e.g. "30 AQI (OZONE) - Good".
// It reports false when there is no numeric forecast for today.
func airQualityLine(m Model) (string, bool) {
	if m.AQI == nil {
		return "", false
	}
	return fmt.Sprintf("%d AQI (%s) - %s", m.AQI.Value, m.AQI.Pollutant, AQICategory(m.AQI.Category)), true
}

// alertsUnavailable is what the alerts sections say when the alerts request failed.
const alertsUnavailable = "Could not check for weather alerts; rerun with -refresh"

// WeatherAlerts prints a short block for each active alert: the headline with when it
// applies, and what it is. The alerts report has the full NWS text. With no alerts the
// section is left out, unless the check failed, which would then read as none.
func WeatherAlerts(r *Renderer, m Model) {
	if m.AlertsUnavailable {
		fmt.Fprintln(r.Out, r.Title("Weather Alerts"))
		fmt.Fprintln(r.Out, alertsUnavailable)
		fmt.Fprintln(r.Out)
		return
	}
	if len(m.Alerts) == 0 {
		return
	}

	fmt.Fprintln(r.Out, r.Title("Weather Alerts"))
	now := m.Now
	for i, alert := range m.Alerts {
		if i > 0 {
			fmt.Fprintln(r.TW)
		}

		fmt.Fprintf(r.TW, "Alert:\t%s\n", alertHeadlineWithWindow(alert, now))
		if what := alertWhat(r, alert.Description); what != "" {
			wrapWidth := max(r.Width-LabelWidth("Alert", "What", "Details"), 30)
			fmt.Fprintf(r.TW, "What:\t%s\n", strings.Join(r.WrapText(what, wrapWidth), "\n\t"))
		}
	}
	fmt.Fprintf(r.TW, "Details:\tvaporwair alerts\n")
	r.TW.Flush()
	fmt.Fprintln(r.Out)
}

// alertWhat returns an alert's WHAT section, or failing that its first sentence.
func alertWhat(r *Renderer, desc string) string {
	for _, sec := range ParseNWSDescription(desc) {
		if sec.Label == "What" {
			return sec.Text
		}
	}
	text := strings.Join(strings.Fields(desc), " ")
	if i := strings.Index(text, ". "); i >= 0 {
		text = text[:i+1]
	}
	return r.Truncate(text, 160)
}

// printAlertSections writes an NWS alert description to r.TW as labeled sections
// (What, Where, When, ...), or as one "Details" section when it has no such structure.
// widestOther is the longest other label in the same flush, so wrapping accounts for it.
func printAlertSections(r *Renderer, desc, widestOther string) {
	sections := ParseNWSDescription(desc)
	if len(sections) == 0 && desc != "" {
		sections = []LabeledText{{Label: "Details", Text: strings.Join(strings.Fields(desc), " ")}}
	}

	// Wrap to whatever is left after the label column tabwriter will produce.
	labels := []string{widestOther}
	for _, sec := range sections {
		labels = append(labels, sec.Label)
	}
	wrapWidth := max(r.Width-LabelWidth(labels...), 30)

	for _, sec := range sections {
		fmt.Fprintf(r.TW, "%s:\t%s\n", sec.Label, strings.Join(r.WrapText(sec.Text, wrapWidth), "\n\t"))
	}
}
