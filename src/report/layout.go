package report

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode/utf8"
)

// Column is one table column: its header and the unit shown beneath it.
type Column struct {
	Name string
	Unit string
}

// Layout is a table described as data. It measures the columns with the same cells
// and tabwriter parameters that Write lays out, so the fixed width and the trailing
// cell's wrap come from one model.
type Layout struct {
	cols  []Column
	rows  [][]string
	width int
	fixed int
}

// NewLayout measures a table of cols and rows for a report width.
func NewLayout(cols []Column, rows [][]string, width int) *Layout {
	l := &Layout{cols: cols, rows: rows, width: width}
	l.fixed = l.fixedWidth()
	return l
}

// FixedWidth is what the columns before the trailing one consume, padding included.
// The trailing cell is not padded, so it starts at this column.
func (l *Layout) FixedWidth() int { return l.fixed }

// WrapWidth is the room left for the trailing cell inside the report width.
func (l *Layout) WrapWidth() int { return max(l.width-l.fixed, 1) }

// Write lays out the header, units row, and rows with the table tabwriter parameters,
// wrapping the trailing cell under its own column.
func (l *Layout) Write(out io.Writer) {
	if len(l.cols) == 0 {
		return
	}

	tw := tabwriter.NewWriter(out, 0, tabwidth, padding, padchar, flags)
	header := make([]string, len(l.cols))
	units := make([]string, len(l.cols))
	hasUnits := false
	for i, c := range l.cols {
		header[i], units[i] = c.Name, c.Unit
		hasUnits = hasUnits || c.Unit != ""
	}
	l.writeRow(tw, header, false)
	if hasUnits {
		l.writeRow(tw, units, false)
	}
	for _, row := range l.rows {
		l.writeRow(tw, row, true)
	}
	tw.Flush()
}

// writeRow writes one row. A wrapped trailing cell continues under its own column,
// with the cells before it left empty so the tabwriter keeps the alignment.
func (l *Layout) writeRow(tw *tabwriter.Writer, cells []string, wrapLast bool) {
	cells = l.fit(cells)
	last := len(cells) - 1
	text := cells[last]
	if wrapLast {
		lines := wrapText(text, l.WrapWidth())
		for i, line := range lines {
			if i == 0 {
				for _, cell := range cells[:last] {
					fmt.Fprintf(tw, "%s\t", cell)
				}
			} else {
				for range cells[:last] {
					fmt.Fprint(tw, "\t")
				}
			}
			fmt.Fprintln(tw, line)
		}
		return
	}

	for _, cell := range cells[:last] {
		fmt.Fprintf(tw, "%s\t", cell)
	}
	fmt.Fprintln(tw, text)
}

// fit pads or trims a row to the layout's column count, since the header and rows
// carry the same cells.
func (l *Layout) fit(cells []string) []string {
	if len(cells) == len(l.cols) {
		return cells
	}
	fitted := make([]string, len(l.cols))
	copy(fitted, cells)
	return fitted
}

// fixedWidth adds the widest cell in each non-trailing column, plus padding.
func (l *Layout) fixedWidth() int {
	if len(l.cols) < 2 {
		return 0
	}

	width := 0
	for col := range len(l.cols) - 1 {
		widest := 0
		for _, cells := range l.allRows() {
			if col < len(cells) {
				widest = max(widest, utf8.RuneCountInString(cells[col]))
			}
		}
		width += widest + padding
	}
	return width
}

// allRows is the header, the units row, and every data row, since each one sets a
// column's width.
func (l *Layout) allRows() [][]string {
	rows := make([][]string, 0, len(l.rows)+2)
	header := make([]string, len(l.cols))
	units := make([]string, len(l.cols))
	hasUnits := false
	for i, c := range l.cols {
		header[i], units[i] = c.Name, c.Unit
		hasUnits = hasUnits || c.Unit != ""
	}
	rows = append(rows, header)
	if hasUnits {
		rows = append(rows, units)
	}
	return append(rows, l.rows...)
}

// LabelWidth is the label column of a label/value list rendered by TW: the widest
// label with its colon, at least minwidth, plus padding.
func LabelWidth(labels ...string) int {
	widest := 0
	for _, label := range labels {
		widest = max(widest, utf8.RuneCountInString(strings.TrimSuffix(label, ":"))+1)
	}
	return max(widest, minwidth) + padding
}

// wrapText wraps text to width at word boundaries, counted in runes. The renderer's
// WrapText and a table's trailing cell share it.
func wrapText(text string, width int) []string {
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
