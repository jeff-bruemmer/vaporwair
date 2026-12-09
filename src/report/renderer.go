package report

import (
	"io"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"
)

// Renderer writes one report: where it goes, how wide it is, whether it is styled,
// and its label/value tabwriter. Formatter supplies its clock and value formatting.
type Renderer struct {
	Out   io.Writer
	Width int
	Color bool
	TW    *tabwriter.Writer
	Formatter
}

// flushingWriter flushes the tabwriter before a direct write, so buffered rows never
// appear after text that was written while they were pending.
type flushingWriter struct {
	tw  *tabwriter.Writer
	out io.Writer
}

func (w flushingWriter) Write(p []byte) (int, error) {
	if err := w.tw.Flush(); err != nil {
		return 0, err
	}
	return w.out.Write(p)
}

// NewRenderer builds a renderer over out. Width is capped at MaxReportWidth so reports
// stay readable on wide terminals. Color and now are supplied by the caller so tests
// and the program each choose their own.
func NewRenderer(out io.Writer, width int, now func() time.Time, color bool) *Renderer {
	tw := tabwriter.NewWriter(out, minwidth, tabwidth, padding, padchar, flags)
	return &Renderer{
		Out:       flushingWriter{tw: tw, out: out},
		Width:     min(width, MaxReportWidth),
		Color:     color,
		TW:        tw,
		Formatter: NewFormatter(now),
	}
}

// Flush writes the label/value tabwriter's buffered rows.
func (r *Renderer) Flush() {
	r.TW.Flush()
}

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
