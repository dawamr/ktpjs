// NIK digit repair and region-prefix snapping. Repair cleans one candidate
// NIK string: it strips separators, maps a small explicit set of OCR
// confusions to digits, and extracts 16-digit runs. It never inserts a
// digit: every output digit comes from an input digit or a mapped input
// character. A run becomes a candidate only when ValidateNIK passes. The
// repaired value is never identity verification.

package validation

import "strings"

// ocrToDigit maps OCR-confusable characters to their digit readings. It is
// a small explicit set, applied ONLY inside numeric-field candidates: it is
// never applied to free text. No character maps to more than one digit and
// no digit is ever inserted.
var ocrToDigit = map[byte]byte{
	'O': '0', 'o': '0', 'D': '0', 'Q': '0',
	'I': '1', 'l': '1', '|': '1', '!': '1',
	'Z': '2', 'z': '2',
	'S': '5', 's': '5',
	'B': '8', 'b': '8',
	'G': '6',
}

// nikSeparators are stripped before run extraction: separators inside one
// printed NIK ("3175 0110 ...") must not break the digit run.
const nikSeparators = " -._"

// RepairNIK cleans one candidate NIK string. It strips separators, maps OCR
// confusions to digits, and extracts digit runs. A run maps to a candidate
// only when every character is a digit or a mapped confusion character, the
// run is exactly 16 characters long, and ValidateNIK passes: longer runs are
// ambiguous and yield no candidate, and no digit is ever inserted.
// Candidates are returned in input order, deduplicated. A candidate that
// fails the region or birth-date check stays rejected. With zero or several
// candidates the caller must not change the field value.
func RepairNIK(raw string) []string {
	var candidates []string
	seen := map[string]bool{}

	// Strip separators first so they never split one printed NIK.
	stripped := strings.Map(func(r rune) rune {
		if strings.ContainsRune(nikSeparators, r) {
			return -1
		}
		return r
	}, raw)

	// Runs of digit-or-confusable characters; any other character ends a
	// run (letters outside the confusion set are hard boundaries).
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		run := stripped[start:end]
		start = -1
		if len(run) != 16 {
			return
		}
		digits := confusionDigits(run)
		if digits == "" || seen[digits] {
			return
		}
		// Structural acceptance gate: only candidates that pass
		// ValidateNIK (length, known region prefix, valid birth-date
		// component) are returned. A repaired string that fails region
		// or date stays rejected.
		if _, warns := ValidateNIK(digits); len(warns) != 0 {
			return
		}
		seen[digits] = true
		candidates = append(candidates, digits)
	}
	for i := 0; i < len(stripped); i++ {
		c := stripped[i]
		isRun := c >= '0' && c <= '9' || ocrToDigit[c] != 0
		if !isRun {
			flush(i)
			continue
		}
		if start < 0 {
			start = i
		}
	}
	flush(len(stripped))
	return candidates
}

// confusionDigits maps a run of digits and OCR-confusable characters to
// digits. It returns "" when any character is not digit or confusion
// character (the caller has already bounded the run, so this guards the
// helper's contract).
func confusionDigits(run string) string {
	out := make([]byte, 0, len(run))
	for i := 0; i < len(run); i++ {
		c := run[i]
		switch {
		case c >= '0' && c <= '9':
			out = append(out, c)
		default:
			d, ok := ocrToDigit[c]
			if !ok {
				return ""
			}
			out = append(out, d)
		}
	}
	return string(out)
}

// SnapNIKRegion checks a 6-digit NIK region prefix against the approved
// wilayah table and returns the known code for the prefix, or "" when the
// prefix is unknown or not 6 ASCII digits. It never rewrites the prefix
// from a fuzzy match alone: only exact table membership snaps.
func SnapNIKRegion(code6 string) string {
	if len(code6) != 6 {
		return ""
	}
	for i := 0; i < 6; i++ {
		if code6[i] < '0' || code6[i] > '9' {
			return ""
		}
	}
	if !knownRegionCode(code6) {
		return ""
	}
	return code6
}
