// Package layout reconstructs detected text lines into rows and splits each
// row into a label column and a value column. It is pure Go: no image
// decoding, no OCR, no model calls, and no parser import, so it can be used
// and tested with synthetic geometry alone.
//
// Box geometry uses parser.Box (inclusive min, exclusive max, image
// coordinates) as the carrier; image.Box is an alias of the same type.
// Lines without a box have no geometry and cannot take part in row
// reconstruction.
package layout

import (
	"sort"

	"ktp-ocr/internal/parser"
)

// Box is the layout carrier for line geometry. It is parser.Box: the same
// type the decode stage attaches to TextLine, so the pipeline passes boxes
// across without conversion. (image.Box is an alias of parser.Box too.)
type Box = parser.Box

// Line is one recognized text line with optional box geometry. Text and
// Confidence mirror parser.TextLine; Box is nil when the source stage had no
// geometry (legacy or fake detector).
type Line struct {
	Text       string
	Confidence *float64
	Box        *Box
}

// Row is one reconstructed row: its lines sorted by x, and CY the row
// center y (mean of the member box centers).
type Row struct {
	Lines []Line
	CY    float64
}

// Stats reports what row grouping saw and dropped.
type Stats struct {
	Input      int
	WithoutBox int
	Rows       int
}

// rowToleranceFactor is the merge tolerance as a fraction of the median box
// height. Relative, never a hardcoded pixel constant, so it scales with
// image resolution. Value from the Phase 4 plan (ktp-kit reference ratio).
const rowToleranceFactor = 0.55

// GroupRows clusters lines by center-y proximity. The tolerance is
// 0.55 * median box height (median over all non-nil boxes). Lines without a
// box are dropped and counted in the returned stats. Rows are sorted by CY
// then by min x; lines within a row are sorted by x. The sort is stable with
// a full tie-break, so the output is deterministic.
func GroupRows(lines []Line) ([]Row, Stats) {
	stats := Stats{Input: len(lines)}
	boxed := make([]Line, 0, len(lines))
	for _, l := range lines {
		if l.Box == nil {
			stats.WithoutBox++
			continue
		}
		boxed = append(boxed, l)
	}
	if len(boxed) == 0 {
		return nil, stats
	}

	tolerance := rowToleranceFactor * medianHeight(boxed)

	sort.SliceStable(boxed, func(i, j int) bool { return lineLess(boxed[i], boxed[j]) })

	var rows []Row
	for _, l := range boxed {
		cy := center(l.Box)
		if len(rows) > 0 && abs(cy-rows[len(rows)-1].CY) < tolerance {
			rows[len(rows)-1].Lines = append(rows[len(rows)-1].Lines, l)
			rows[len(rows)-1].CY = rowCenterY(rows[len(rows)-1])
			continue
		}
		rows = append(rows, Row{Lines: []Line{l}, CY: cy})
	}

	for i := range rows {
		ls := rows[i].Lines
		sort.SliceStable(ls, func(a, b int) bool { return lineLess(ls[a], ls[b]) })
		rows[i].Lines = ls
	}
	sort.SliceStable(rows, func(i, j int) bool { return rowLess(rows[i], rows[j]) })

	stats.Rows = len(rows)
	return rows, stats
}

func center(b *Box) float64 { return float64(b.Y0+b.Y1) / 2 }

func rowCenterY(r Row) float64 {
	sum := 0.0
	for _, l := range r.Lines {
		sum += center(l.Box)
	}
	return sum / float64(len(r.Lines))
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// lineLess is the full deterministic order: center y, then min x, then the
// remaining box edges, then text.
func lineLess(a, b Line) bool {
	ab, bb := a.Box, b.Box
	if c := center(ab) - center(bb); c != 0 {
		return c < 0
	}
	if ab.X0 != bb.X0 {
		return ab.X0 < bb.X0
	}
	if ab.Y0 != bb.Y0 {
		return ab.Y0 < bb.Y0
	}
	if ab.X1 != bb.X1 {
		return ab.X1 < bb.X1
	}
	if ab.Y1 != bb.Y1 {
		return ab.Y1 < bb.Y1
	}
	return a.Text < b.Text
}

func rowLess(a, b Row) bool {
	if a.CY != b.CY {
		return a.CY < b.CY
	}
	ax, bx := rowMinX(a), rowMinX(b)
	if ax != bx {
		return ax < bx
	}
	for i := 0; i < len(a.Lines) && i < len(b.Lines); i++ {
		if a.Lines[i].Text != b.Lines[i].Text {
			return a.Lines[i].Text < b.Lines[i].Text
		}
	}
	return len(a.Lines) < len(b.Lines)
}

func rowMinX(r Row) int {
	m := r.Lines[0].Box.X0
	for _, l := range r.Lines[1:] {
		if l.Box.X0 < m {
			m = l.Box.X0
		}
	}
	return m
}

// medianHeight is the median of box heights, ignoring degenerate
// (non-positive) heights when any positive height exists.
func medianHeight(lines []Line) float64 {
	heights := make([]int, 0, len(lines))
	for _, l := range lines {
		if h := l.Box.Y1 - l.Box.Y0; h > 0 {
			heights = append(heights, h)
		}
	}
	if len(heights) == 0 {
		// All heights degenerate: fall back to raw heights so the
		// tolerance is still 0 and every line stays its own row.
		for _, l := range lines {
			heights = append(heights, l.Box.Y1-l.Box.Y0)
		}
	}
	sort.Ints(heights)
	n := len(heights)
	if n%2 == 1 {
		return float64(heights[n/2])
	}
	return float64(heights[n/2-1]+heights[n/2]) / 2
}
