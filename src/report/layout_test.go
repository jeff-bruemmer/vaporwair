package report

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

// FixedWidth reports where the tabwriter actually starts the trailing column.
func TestLayoutFixedWidthMatchesTabwriter(t *testing.T) {
	cols := []Column{
		{Name: "Time"},
		{Name: "Temp", Unit: temperatureUnit},
		{Name: "Feels", Unit: temperatureUnit},
		{Name: "Conditions"},
	}
	rows := [][]string{
		{"19:00", "51", "51", "Clear"},
		{"Wednesday", "-5", "12", "Chance Rain And Snow Showers"},
	}

	var out bytes.Buffer
	NewLayout(cols, rows, MaxReportWidth).Write(&out)

	header, _, _ := strings.Cut(out.String(), "\n")
	start := strings.Index(header, "Conditions")
	if start < 0 {
		t.Fatalf("header has no Conditions column: %q", header)
	}
	if got := NewLayout(cols, rows, MaxReportWidth).FixedWidth(); got != start {
		t.Errorf("FixedWidth() = %d, tabwriter starts Conditions at %d\n%s", got, start, out.String())
	}
}

// A column before the trailing one costs its width and padding.
func TestLayoutFixedWidthGrowsWithColumn(t *testing.T) {
	cols := []Column{{Name: "Day"}, {Name: "Low", Unit: temperatureUnit}, {Name: "Conditions"}}
	rows := [][]string{{"Tonight", "37", "Mostly Clear"}}
	base := NewLayout(cols, rows, MaxReportWidth).FixedWidth()

	moreCols := []Column{cols[0], cols[1], {Name: "Gust", Unit: windSpeedUnit}, cols[2]}
	moreRows := [][]string{{rows[0][0], rows[0][1], "12", rows[0][2]}}
	more := NewLayout(moreCols, moreRows, MaxReportWidth).FixedWidth()

	if more <= base {
		t.Errorf("adding a column left FixedWidth at %d", more)
	}
}

// A trailing cell that is too long is cut with "..." inside the report width.
func TestLayoutTruncatesTrailingCell(t *testing.T) {
	cols := []Column{{Name: "Day"}, {Name: "Low", Unit: temperatureUnit}, {Name: "Conditions"}}
	long := "Chance Rain And Snow Showers then Mostly Cloudy and Breezy with More Wind Later"
	rows := [][]string{{"Wednesday", "-5", long}}

	var out bytes.Buffer
	NewLayout(cols, rows, 48).Write(&out)

	for i, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if n := utf8.RuneCountInString(line); n > 48 {
			t.Errorf("line %d is %d columns (> 48): %q", i+1, n, line)
		}
	}
	if !strings.Contains(out.String(), "...") {
		t.Errorf("long trailing cell is not truncated:\n%s", out.String())
	}
	if strings.Contains(out.String(), long) {
		t.Errorf("long trailing cell was not shortened:\n%s", out.String())
	}
}

// LabelWidth adds padding to the widest label and never goes below minwidth.
func TestLabelWidth(t *testing.T) {
	tests := []struct {
		name   string
		labels []string
		want   int
	}{
		{"widest label plus padding", []string{"Temperature", "Air Quality", "High Wednesday"}, 17},
		{"minwidth floor", []string{"Low", "High"}, 10},
		{"alert labels", []string{"Alert", "What", "Details"}, 10},
	}
	for _, tt := range tests {
		if got := LabelWidth(tt.labels...); got != tt.want {
			t.Errorf("%s: LabelWidth(%v) = %d, want %d", tt.name, tt.labels, got, tt.want)
		}
	}
}
