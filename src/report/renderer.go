package report

import (
	"io"
	"math"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// Renderer holds everything one report needs to write: where it goes, how wide it is,
// whether it is styled, its two tabwriters, and its notion of now.
type Renderer struct {
	Out   io.Writer
	Width int
	Color bool
	TW    *tabwriter.Writer
	Table *tabwriter.Writer
	now   func() time.Time
}

// NewRenderer builds a renderer over out. Width is capped at MaxReportWidth so reports
// stay readable on wide terminals. Color and now are supplied by the caller so tests
// and the program each choose their own.
func NewRenderer(out io.Writer, width int, now func() time.Time, color bool) *Renderer {
	if now == nil {
		now = time.Now
	}
	return &Renderer{
		Out:   out,
		Width: min(width, MaxReportWidth),
		Color: color,
		TW:    tabwriter.NewWriter(out, minwidth, tabwidth, padding, padchar, flags),
		Table: tabwriter.NewWriter(out, 0, tabwidth, padding, padchar, flags),
		now:   now,
	}
}

// Flush writes both tabwriters' buffered rows. TW comes first because it holds the
// label/value lists that precede the tables in a report.
func (r *Renderer) Flush() {
	r.TW.Flush()
	r.Table.Flush()
}

// Now is the renderer's notion of the current time.
func (r *Renderer) Now() time.Time { return r.now() }

// Title returns a bold section heading padded with "=" to the renderer's width.
func (r *Renderer) Title(t string) string {
	title := "== " + strings.ToUpper(t) + " "

	// Calculate remaining space and fill with =
	remaining := r.Width - utf8.RuneCountInString(title)
	if remaining > 0 {
		title += strings.Repeat("=", remaining)
	} else {
		title += "=="
	}

	return r.Bold(title)
}

// AddPeriod adds a period to the end of s if one is not present.
func (r *Renderer) AddPeriod(s string) string {
	if strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

// ToPercent converts a decimal fraction to a percent.
func (r *Renderer) ToPercent(f float64) float64 {
	return f * 100
}

// Round rounds a float64 to the nearest integer value.
func (r *Renderer) Round(v float64) float64 {
	return math.Round(v)
}

// FormatTime formats a Unix time as clock time.
func (r *Renderer) FormatTime(t float64) string {
	return time.Unix(int64(t), 0).Format("15:04")
}

// LimitData returns at most the first l data points.
func (r *Renderer) LimitData(d []weather.DataPoint, l int) []weather.DataPoint {
	return d[:min(len(d), l)]
}

// WrapText wraps text to specified width, breaking on word boundaries.
// Width is measured in runes so multi-byte characters like ° count as one column.
// Returns a slice of strings, one for each line.
func (r *Renderer) WrapText(text string, width int) []string {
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
func (r *Renderer) Truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	if n <= 3 {
		return string(runes[:n])
	}
	return string(runes[:n-3]) + "..."
}
