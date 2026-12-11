package layout

import (
	"math"
	"strings"

	imgpkg "ktp-ocr/internal/image"
)

// valueColumnFraction is the fallback value-column x as a fraction of the
// card width (card width = max box X1 across all rows). Value from the
// Phase 4 plan (ktp-kit reference ratio); not tuned per image.
const valueColumnFraction = 0.237

// colonSplitWindow is the +/- character window around the proportional cut
// in which the split searches for the nearest space.
const colonSplitWindow = 3

// ValueColumn estimates the value-column x for a row set. Evidence lines
// are lines whose text contains ':': the value part after the first colon
// starts at a proportional position inside the box, and the median of those
// positions is the column. With no colon evidence the column falls back to
// valueColumnFraction of the card width.
func ValueColumn(rows []Row) int {
	cardWidth := 0
	var candidates []int
	for _, r := range rows {
		for _, l := range r.Lines {
			if l.Box == nil {
				continue
			}
			if l.Box.X1 > cardWidth {
				cardWidth = l.Box.X1
			}
			if x, ok := valueStartX(l); ok {
				candidates = append(candidates, x)
			}
		}
	}
	if len(candidates) == 0 {
		if cardWidth == 0 {
			return 0
		}
		return int(math.Round(valueColumnFraction * float64(cardWidth)))
	}
	return medianInt(candidates)
}

// valueStartX returns the proportional x where the value after the first
// colon starts inside the box.
func valueStartX(l Line) (int, bool) {
	text := l.Text
	i := strings.IndexByte(text, ':')
	if i < 0 {
		return 0, false
	}
	rest := text[i+1:]
	skip := len(rest) - len(strings.TrimLeft(rest, " \t"))
	start := i + 1 + skip
	if start >= len(text) {
		return 0, false
	}
	frac := float64(start) / float64(len(text))
	x := float64(l.Box.X0) + frac*float64(l.Box.X1-l.Box.X0)
	return int(math.Round(x)), true
}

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

// SplitRow classifies a row's lines into a label column and a value column.
// A line starting at/after valueX is a value; a line ending at/before it is
// a label; a line crossing it splits at the first ':' after the label part,
// else at the space nearest the proportional x cut (within +/-3 chars of
// the cut, then anywhere). Multiple parts join with a space in x order.
// Text is returned verbatim (trim only); no OCR correction happens here.
// The returned confidence is the confidence of the first line that carried
// value text, or nil when the row has no value.
func SplitRow(row Row, valueX int) (label, value string, conf *float64) {
	var labelParts, valueParts []string
	for _, l := range row.Lines {
		if l.Box == nil {
			if t := strings.TrimSpace(l.Text); t != "" {
				valueParts = append(valueParts, t)
			}
			continue
		}
		lText, vText := splitLine(l, valueX)
		if lText != "" {
			labelParts = append(labelParts, lText)
		}
		if vText != "" {
			valueParts = append(valueParts, vText)
			if conf == nil {
				conf = l.Confidence
			}
		}
	}
	return strings.Join(labelParts, " "), strings.Join(valueParts, " "), conf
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
	if i := nearestSpace(text, cut); i >= 0 {
		return strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+1:])
	}
	if cut <= 0 {
		return "", text
	}
	return text[:cut], text[cut:]
}

func proportionalCut(text string, b *imgpkg.Box, valueX int) int {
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
