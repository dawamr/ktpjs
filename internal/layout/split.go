package layout

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

// valueColumnFraction is the fallback value-column x as a fraction of the
// card width (card width = max box X1 across all rows). Value from the
// Phase 4 plan (ktp-kit reference ratio); not tuned per image.
const valueColumnFraction = 0.237

// valueColumnBandLo/Hi bound the expected value-column x as fractions of the
// card width, used only when the row geometry yields no label/value pair
// evidence (e.g. every row is a single crossing box). Values from the
// ktp-kit reference heuristic; not tuned per image.
const (
	valueColumnBandLo = 0.17
	valueColumnBandHi = 0.33
)

// nikLabel is the one label whose row marks the top of the value column
// (the NIK number is the first value on the card). Case-insensitive.
const nikLabel = "nik"

// CardWidthLines returns the card-width proxy: the maximum box X1 over all
// boxed lines. Zero when no line has geometry.
func CardWidthLines(lines []Line) int {
	w := 0
	for _, l := range lines {
		if l.Box != nil && l.Box.X1 > w {
			w = l.Box.X1
		}
	}
	return w
}

// CardWidthRows returns the card-width proxy over a row set: the maximum box
// X1. Zero when no line has geometry.
func CardWidthRows(rows []Row) int {
	w := 0
	for _, r := range rows {
		for _, l := range r.Lines {
			if l.Box != nil && l.Box.X1 > w {
				w = l.Box.X1
			}
		}
	}
	return w
}

// ValueColumn estimates the value-column x for a row set. The primary
// evidence is row geometry: on a KTP every field row places its label in the
// left column and its value in the value column, so in a row with at least
// two boxes the first box that starts after the leftmost box ends marks the
// value column. The median of those marks across rows is the column, which
// keeps the estimate independent of how much of the card width the detector
// captured. With no pair evidence the column falls back to the band median
// of valueColumnBand evidence lines, then to valueColumnFraction of the card
// width.
func ValueColumn(rows []Row) int {
	return ValueColumnForCard(rows, CardWidthRows(rows))
}

// ValueColumnForCard is ValueColumn with an explicit card width, for callers
// that measured the card on the full line set. The explicit width is only
// used by the band/fallback paths; pair evidence needs no card width.
func ValueColumnForCard(rows []Row, cardWidth int) int {
	nikBottom := 0.0
	for _, r := range rows {
		for _, l := range r.Lines {
			if l.Box != nil && normalizeLabel(l.Text) == nikLabel {
				for _, nl := range r.Lines {
					if nl.Box != nil && float64(nl.Box.Y1) > nikBottom {
						nikBottom = float64(nl.Box.Y1)
					}
				}
			}
		}
	}
	var pairs []int
	for _, r := range rows {
		boxes := boxesByX(r)
		if len(boxes) < 2 {
			continue
		}
		left := boxes[0]
		for _, b := range boxes[1:] {
			if b.Box.X0 < left.Box.X1 {
				continue
			}
			if nikBottom > 0 && center(b.Box) < nikBottom {
				break
			}
			pairs = append(pairs, b.Box.X0)
			break
		}
	}
	if len(pairs) > 0 {
		return medianInt(pairs)
	}
	if cardWidth == 0 {
		return 0
	}
	lo := valueColumnBandLo * float64(cardWidth)
	hi := valueColumnBandHi * float64(cardWidth)
	var band []int
	for _, r := range rows {
		for _, l := range r.Lines {
			if l.Box == nil {
				continue
			}
			x0 := float64(l.Box.X0)
			if x0 < lo || x0 > hi {
				continue
			}
			if nikBottom > 0 && center(l.Box) < nikBottom {
				continue
			}
			band = append(band, l.Box.X0)
		}
	}
	if len(band) == 0 {
		return int(math.Round(valueColumnFraction * float64(cardWidth)))
	}
	return medianInt(band)
}

// boxesByX returns the row's boxed lines sorted by left edge.
func boxesByX(r Row) []Line {
	out := make([]Line, 0, len(r.Lines))
	for _, l := range r.Lines {
		if l.Box != nil {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Box.X0 < out[j].Box.X0 })
	return out
}

// normalizeLabel lowercases, trims and collapses horizontal whitespace, the
// same normalization the parser applies before label lookup. Local copy to
// keep layout free of parser imports beyond the Box type.
func normalizeLabel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return horizontalSpace.ReplaceAllString(s, " ")
}

var horizontalSpace = regexp.MustCompile(`\s+`)

// colonSplitWindow is the +/- character window around the proportional cut
// in which the split searches for the nearest space.
const colonSplitWindow = 3

func medianInt(v []int) int {
	s := append([]int{}, v...)
	sortInts(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return s[n/2-1] // lower middle for an even count: deterministic
}

func sortInts(s []int) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// valueColumnGap is the largest horizontal gap, in row text heights, allowed
// between two boxes of the value column. A KTP row has one label column and
// one value column; boxes separated by a wider gap (Gol. Darah next to the
// name row, the issue city and date in the right column) belong to a
// different card column and are not part of the row's value.
const valueColumnGap = 3.0

// SplitRow classifies a row's lines into a label column and a value column.
// A line starting at/after valueX is a value; a line ending at/before it is
// a label; a line crossing it splits at the first ':' after the label part,
// else at the space nearest the proportional x cut (within +/-3 chars of
// the cut, then anywhere). Multiple parts join with a space in x order.
// A value box that is separated from the previous value box by more than
// valueColumnGap text heights starts a different card column and is dropped.
// Text is returned verbatim (trim only); no OCR correction happens here.
// The returned confidence is the confidence of the first line that carried
// value text, or nil when the row has no value.
func SplitRow(row Row, valueX int) (label, value string, conf *float64) {
	var labelParts, valueParts []string
	var heights []int
	for _, l := range row.Lines {
		if l.Box != nil && l.Box.Y1 > l.Box.Y0 {
			heights = append(heights, l.Box.Y1-l.Box.Y0)
		}
	}
	gapLimit := 0
	if len(heights) > 0 {
		gapLimit = int(math.Round(valueColumnGap * float64(medianInt(heights))))
	}
	lastValueX1 := -1
	for _, l := range boxesByX(row) {
		lText, vText := splitLine(l, valueX)
		if lText != "" {
			labelParts = append(labelParts, lText)
		}
		if vText == "" {
			continue
		}
		if lastValueX1 >= 0 && gapLimit > 0 && l.Box.X0-lastValueX1 > gapLimit {
			// A different card column; not this row's value.
			continue
		}
		valueParts = append(valueParts, trimValue(vText))
		lastValueX1 = l.Box.X1
		if conf == nil {
			conf = l.Confidence
		}
	}
	for _, l := range row.Lines {
		if l.Box == nil {
			if t := trimValue(l.Text); t != "" {
				valueParts = append(valueParts, t)
			}
		}
	}
	return strings.Join(labelParts, " "), strings.Join(valueParts, " "), conf
}

// trimValue strips separator remnants from the start of a value part: a
// value line like ":PEREMPUAN" carries the label/value separator as its
// first character. Leading colons and whitespace are never value content on
// a KTP, so removing them is separator cleanup, not OCR correction.
func trimValue(s string) string {
	return strings.TrimLeft(strings.TrimSpace(s), ": ")
}

// splitLine splits one line's text into label and value parts using the
// box position against valueX.
func splitLine(l Line, valueX int) (labelText, valueText string) {
	text := strings.TrimSpace(l.Text)
	if text == "" {
		return "", ""
	}
	b := l.Box
	switch {
	case b.X0 >= valueX:
		return "", text
	case b.X1 <= valueX:
		return text, ""
	}
	// The line crosses the value column: split the text.
	if i := strings.IndexByte(text, ':'); i >= 0 {
		return strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+1:])
	}
	cut := proportionalCut(text, b, valueX)
	// A line that starts at (or under a pixel left of) the value column is a
	// value line: rounding the proportional cut to zero means no character of
	// it belongs to the label column, so a space near the start must not
	// steal a leading word ("SEUMUR HIDUP" must not become label "SEUMUR").
	if cut <= 0 {
		return "", text
	}
	if i := nearestSpace(text, cut); i >= 0 {
		return strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+1:])
	}
	if cut >= len(text) {
		return text, ""
	}
	return text[:cut], text[cut:]
}

func proportionalCut(text string, b *Box, valueX int) int {
	width := b.X1 - b.X0
	if width <= 0 {
		return len(text)
	}
	frac := float64(valueX-b.X0) / float64(width)
	cut := int(math.Round(frac * float64(len(text))))
	if cut < 0 {
		cut = 0
	}
	if cut > len(text) {
		cut = len(text)
	}
	return cut
}

// nearestSpace finds the space nearest to cut, first within
// +/-colonSplitWindow chars, then anywhere in the string. Ties prefer the
// lower index.
func nearestSpace(text string, cut int) int {
	if i := nearestSpaceWithin(text, cut, colonSplitWindow); i >= 0 {
		return i
	}
	return nearestSpaceWithin(text, cut, len(text))
}

func nearestSpaceWithin(text string, cut, window int) int {
	best, bestDist := -1, window+1
	for i := 0; i < len(text); i++ {
		if text[i] != ' ' {
			continue
		}
		d := i - cut
		if d < 0 {
			d = -d
		}
		if d <= window && d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}
