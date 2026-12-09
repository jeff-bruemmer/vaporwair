package report

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode/utf8"
)

// windCellWidth reserves room for a wind cell with a three-letter direction, e.g. "18 NNW".
const windCellWidth = len("18 NNW")

// Column is one table column: its header and the unit shown beneath it. MinWidth
// reserves room when the cell contents alone would let the trailing column run wide.
type Column struct {
	Name     string
	Unit     string
	MinWidth int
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

// TrailingWidth is the room left for the trailing cell, at least the minimum a
// truncated cell needs to read.
func (l *Layout) TrailingWidth() int { return max(l.width-l.fixed, 12) }

// Write lays out the header, units row, and rows with the table tabwriter parameters,
// truncating the trailing cell to the room left in the report width.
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

// writeRow writes one row. A data row's trailing cell is shortened to the room left,
// since the tabwriter does not pad or clip the last column.
func (l *Layout) writeRow(tw *tabwriter.Writer, cells []string, last bool) {
	cells = l.fit(cells)
	lastCell := len(cells) - 1
	text := cells[lastCell]
	if last {
		text = truncate(text, l.TrailingWidth())
	}

	for _, cell := range cells[:lastCell] {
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
		widest := l.cols[col].MinWidth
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

// LabelWidth is the label column of a label/value list: the widest label with its
// colon plus padding, and never less than minwidth.
func LabelWidth(labels ...string) int {
	widest := 0
	for _, label := range labels {
		widest = max(widest, utf8.RuneCountInString(strings.TrimSuffix(label, ":"))+1)
	}
	return max(widest+padding, minwidth)
}
