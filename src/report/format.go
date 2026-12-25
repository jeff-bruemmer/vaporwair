package report

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// Formatter is the clock and the value formatting that reports and their data share.
// The clock's location is the forecast's, so every time a report shows is local to the
// place it describes, not to the computer running it.
// It has no writer: a Renderer adds output around it.
type Formatter struct {
	now func() time.Time
}

// NewFormatter builds a formatter over now, defaulting to time.Now.
func NewFormatter(now func() time.Time) Formatter {
	if now == nil {
		now = time.Now
	}
	return Formatter{now: now}
}

// Now is the formatter's notion of the current time.
func (f Formatter) Now() time.Time { return f.now() }

// In returns the formatter with its clock in loc.
func (f Formatter) In(loc *time.Location) Formatter {
	return Formatter{now: func() time.Time { return f.now().In(loc) }}
}

// Time converts a Unix time to a time in the clock's location.
func (f Formatter) Time(t float64) time.Time {
	return time.Unix(int64(t), 0).In(f.now().Location())
}

// Round rounds a float64 to the nearest integer value.
func (f Formatter) Round(v float64) float64 { return round(v, 0) }

// round rounds v to places decimals. It never returns the negative zero that math.Round
// gives for values just below 0, which would print as "-0".
func round(v float64, places int) float64 {
	p := math.Pow10(places)
	r := math.Round(v*p) / p
	if r == 0 {
		return 0
	}
	return r
}

// ToPercent converts a decimal fraction to a percent.
func (f Formatter) ToPercent(fraction float64) float64 { return fraction * 100 }

// FormatTime formats a Unix time as clock time.
func (f Formatter) FormatTime(t float64) string {
	return f.Time(t).Format(clockLayout)
}

// AddPeriod adds a period to the end of s if one is not present.
func (f Formatter) AddPeriod(s string) string {
	if strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

// WrapText wraps text to specified width, breaking on word boundaries.
// Width is measured in runes so multi-byte characters like ° count as one column.
// Returns a slice of strings, one for each line.
func (f Formatter) WrapText(text string, width int) []string {
	if utf8.RuneCountInString(text) <= width {
		return []string{text}
	}

	words := strings.Fields(text)
	var lines []string
	var currentLine string

	for _, word := range words {
		if currentLine == "" {
			currentLine = word
		} else if utf8.RuneCountInString(currentLine)+1+utf8.RuneCountInString(word) <= width {
			currentLine += " " + word
		} else {
			lines = append(lines, currentLine)
			currentLine = word
		}
	}

	if currentLine != "" {
		lines = append(lines, currentLine)
	}

	return lines
}

// Truncate shortens s to at most n runes, ending in "..." when cut.
func (f Formatter) Truncate(s string, n int) string { return truncate(s, n) }

// truncate shortens s to at most n runes, ending in "..." when cut.
func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	if n <= 3 {
		return string(runes[:n])
	}
	return string(runes[:n-3]) + "..."
}
