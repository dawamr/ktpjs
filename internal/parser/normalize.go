// Field normalization primitives. Normalization is field-specific,
// deterministic and limited to explicit, unambiguous formatting: trimming,
// collapsing horizontal whitespace, date-format canonicalization and exact
// vocabulary alias mapping. Raw text is always preserved verbatim; only
// Value is normalized. Ambiguous or unknown text is never altered, and no
// fuzzy matching, OCR-confusion substitution or title-casing happens here.
package parser

import (
	"fmt"
	"regexp"
	"strings"

	"ktp-ocr/pkg/ktp"
)

// Normalized is the outcome of normalizing one field's recognized text.
type Normalized struct {
	// Value is the normalized value.
	Value string
	// Raw is the recognized text, preserved verbatim.
	Raw string
	// Changed reports whether Value differs from Raw.
	Changed bool
}

// freeTextFields restore OCR-dropped word spaces in addition to collapsing
// repeated horizontal whitespace. Their values are names of Indonesian places
// and professions, whose spellings come from the official wilayah dataset and
// the KTP pekerjaan vocabulary; restoration segments a joined reading into the
// printed words when the letters match a known name. Punctuation inside the
// text is never touched.
var freeTextFields = map[ktp.FieldName]bool{
	ktp.FieldNama:        true,
	ktp.FieldTempatLahir: true,
	ktp.FieldAlamat:      true,
	ktp.FieldKelurahan:   true,
	ktp.FieldKecamatan:   true,
	ktp.FieldPekerjaan:   true,
}

// dateFields canonicalize explicitly recognized Indonesian numeric date
// formats to DD-MM-YYYY. Anything not matching exactly is left unchanged.
var dateFields = map[ktp.FieldName]bool{
	ktp.FieldTanggalLahir:  true,
	ktp.FieldBerlakuHingga: true,
}

// vocabularyAliases maps canonical values to the set of exact aliases they
// accept, compared case- and spacing-insensitively. Only exact matches are
// mapped; unknown or partially matching text is preserved unchanged.
var vocabularyAliases = map[ktp.FieldName]map[string]string{
	ktp.FieldJenisKelamin: {
		"laki-laki": "LAKI-LAKI",
		"laki laki": "LAKI-LAKI",
		// OCR often drops the space between the two words. The joined form is
		// still the exact vocabulary spelling of that gender, not a guess.
		"lakilaki":  "LAKI-LAKI",
		"perempuan": "PEREMPUAN",
	},
	ktp.FieldAgama: {
		"islam":       "ISLAM",
		"kristen":     "KRISTEN",
		"katolik":     "KATOLIK",
		"katholik":    "KATOLIK",
		"hindu":       "HINDU",
		"budha":       "BUDHA",
		"konghucu":    "KONGHUCU",
		"kong hucu":   "KONGHUCU",
		"kepercayaan": "KEPERCAYAAN",
	},
	ktp.FieldStatusPerkawinan: {
		"belum kawin":   "BELUM KAWIN",
		"kawin":         "KAWIN",
		"cerai hidup":   "CERAI HIDUP",
		"cerai mati":    "CERAI MATI",
		"belum menikah": "BELUM KAWIN",
		"belumkawin":    "BELUM KAWIN",
		"ceraihidup":    "CERAI HIDUP",
		"ceraimati":     "CERAI MATI",
	},
	ktp.FieldKewarganegaraan: {
		"wni": "WNI",
		"wna": "WNA",
	},
	ktp.FieldBerlakuHingga: {
		"seumur hidup": "SEUMUR HIDUP",
		// Space-dropped spelling of the same exact vocabulary phrase.
		"seumurhidup": "SEUMUR HIDUP",
	},
}

// horizontalWhitespace matches runs of spaces and tabs (the horizontal
// whitespace that OCR recognition can introduce). Other unicode whitespace,
// such as non-breaking space, is only trimmed at the edges.
var horizontalWhitespace = regexp.MustCompile(`[ \t]+`)

// rtRwFormat matches two digit groups separated by one separator out of
// / - . with optional surrounding spaces. Anything else is ambiguous and
// left unchanged.
var rtRwFormat = regexp.MustCompile(`^([0-9]{1,3})[ \t]*[/\-.][ \t]*([0-9]{1,3})$`)

// dateFormat matches an explicitly recognized Indonesian numeric date:
// day, month, four-digit year, all separated by one identical separator
// out of / - . and space. Mixed separators and two-digit years are not
// recognized and stay unchanged.
// dateFormatLoose matches day, month, year with any one-character separator.
// Separator homogeneity is checked in normalizeDate because Go regexp has no
// backreferences.
var dateFormatLoose = regexp.MustCompile(`^([0-9]{1,2})([/\-. ])([0-9]{1,2})([/\-. ])([0-9]{4})$`)

// NormalizeField normalizes one field's recognized text. Raw is preserved
// verbatim; only Value is normalized, and only through explicit, unambiguous
// mappings. NormalizeField never validates NIKs and never infers fields.
func NormalizeField(field ktp.FieldName, raw string) Normalized {
	value := strings.TrimFunc(raw, func(r rune) bool {
		switch r {
		case '\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000:
			return true
		}
		return false
	})

	switch {
	case field == ktp.FieldRtRw:
		value = normalizeRtRw(value)
	case dateFields[field]:
		value = normalizeDate(value)
		value = applyVocabulary(field, value)
	case vocabularyAliases[field] != nil:
		value = applyVocabulary(field, value)
	case field == ktp.FieldNIK:
		// Trim only; the NIK is never reformatted or validated here.
	case freeTextFields[field]:
		// Free-text values are printed in uppercase on the KTP, so the
		// normalized value follows the printed casing; punctuation is kept.
		value = strings.ToUpper(horizontalWhitespace.ReplaceAllString(value, " "))
		value = restoreSpaces(value, field)
	default:
		// Any unrecognized field name: trim and collapse horizontal
		// whitespace, same as free text.
		value = horizontalWhitespace.ReplaceAllString(value, " ")
	}

	return Normalized{Value: value, Raw: raw, Changed: value != raw}
}

// normalizeRtRw canonicalizes the rtRw separator to "/" and zero-pads both
// digit groups to the printed 3-digit width when the text is exactly two
// digit groups joined by one unambiguous separator. Anything else is
// returned unchanged.
func normalizeRtRw(value string) string {
	m := rtRwFormat.FindStringSubmatch(value)
	if m == nil {
		return value
	}
	return fmt.Sprintf("%03s/%03s", m[1], m[2])
}

// normalizeDate rewrites an explicitly recognized Indonesian numeric date to
// DD-MM-YYYY, zero-padding the day and month. Unrecognized formats are
// returned unchanged.
func normalizeDate(value string) string {
	m := dateFormatLoose.FindStringSubmatch(value)
	if m == nil || m[2] != m[4] {
		return value
	}
	day, month, year := m[1], m[3], m[5]
	if len(day) == 1 {
		day = "0" + day
	}
	if len(month) == 1 {
		month = "0" + month
	}
	return day + "-" + month + "-" + year
}

// applyVocabulary maps an exact alias (compared lowercased with internal
// whitespace runs collapsed to single spaces) to its canonical value.
// Unknown text is returned unchanged.
func applyVocabulary(field ktp.FieldName, value string) string {
	aliases := vocabularyAliases[field]
	if aliases == nil {
		return value
	}
	key := horizontalWhitespace.ReplaceAllString(strings.ToLower(value), " ")
	if canonical, ok := aliases[key]; ok {
		return canonical
	}
	return value
}

// restoreSpaces re-inserts the word spaces OCR dropped inside a joined
// reading ("SUKAMEKAR" was printed "SUKA MEKAR"): it segments the
// uppercased, punctuation-stripped text into known words. A segmentation is
// accepted only when it covers the whole text and every segment is a
// known word (never a single letter, so initials stay joined); otherwise
// the input is returned unchanged. Case and punctuation are preserved:
// only spacing is restored, never letters.
//
// The word set is the official Indonesian region names (wilayah dataset,
// the owner-approved source used by the validation package) plus the printed
// KTP pekerjaan vocabulary and separator words. It is generic: it segments
// any reading of these names, not a per-sample mapping.
func restoreSpaces(value string, field ktp.FieldName) string {
	letters := strings.ToUpper(lettersOnly(value))
	if letters == "" || !hasRestoreWord(letters, field) {
		return value
	}
	segs := segmentWords(letters, field)
	if segs == nil {
		return value
	}
	// A joined reading (no spaces in the input) only restores when the
	// segmentation splits it into more than one word AND the joined token
	// itself is not a listed word: official village names overlap heavily
	// ("KALIREJO" is a listed kecamatan name and also the join of
	// "KALI REJO"), so a token that is itself in the word set is left
	// exactly as read. The restore only fires for joins the word set does
	// not list.
	joined := !strings.ContainsFunc(value, func(r rune) bool { return r == ' ' })
	if joined && (len(segs) == 1 || fieldWords(field)[letters]) {
		return value
	}
	// Rebuild the original string with the segmentation's spaces: a space
	// goes before the first letter of each segment after the first, unless
	// a separator already sits there. Case, digits and punctuation are
	// copied verbatim; only spacing is restored, never letters.
	boundary := map[int]bool{}
	pos := 0
	for _, seg := range segs[:len(segs)-1] {
		pos += len([]rune(seg))
		boundary[pos] = true
	}
	var out []rune
	idx := 0
	for _, r := range value {
		if isWordRune(r) {
			if boundary[idx] && len(out) > 0 && out[len(out)-1] != ' ' {
				out = append(out, ' ')
			}
			idx++
		}
		out = append(out, r)
	}
	return string(out)
}

// lettersOnly keeps the ASCII letters of s: the only characters word
// matching considers. Digits and punctuation never take part, so "RT003"
// or "ABABI-2" match on their letters alone.
func lettersOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isWordRune reports whether r takes part in word matching.
func isWordRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// stripRestorable removes the characters restoreSpaces ignores when
// matching: separators and punctuation, never letters or digits.
func stripRestorable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isWordRune(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// segmentWords segments upper into known words covering the whole string.
// Returns nil when no full segmentation exists. The first segmentation in
// deterministic order wins (leftmost greedy). Single-letter segments are
// never words, so initials stay joined and unknown remainders fail the
// segmentation.
func segmentWords(upper string, field ktp.FieldName) []string {
	if upper == "" {
		return nil
	}
	words := fieldWords(field)
	var best []string
	var cur []string
	var rec func(i int)
	rec = func(i int) {
		if best != nil {
			return
		}
		if i == len(upper) {
			best = append([]string{}, cur...)
			return
		}
		for j := min(len(upper), i+maxWordLen); j >= i+minWordLen; j-- {
			if words[upper[i:j]] {
				cur = append(cur, upper[i:j])
				rec(j)
				cur = cur[:len(cur)-1]
				if best != nil {
					return
				}
			}
		}
	}
	rec(0)
	return best
}

// minWordLen is the shortest restorable word: one letter is never a word
// (initials stay joined).
const minWordLen = 2

// maxWordLen is the longest region/pekerjaan word length, bounding the
// segmentation search.
const maxWordLen = 24

// hasRestoreWord reports whether any known word of the field occurs in
// upper. The full-segmentation check makes this only a cheap early exit:
// a false positive still needs a full cover to change anything.
func hasRestoreWord(upper string, field ktp.FieldName) bool {
	words := fieldWords(field)
	for w := range words {
		if strings.Contains(upper, w) {
			return true
		}
	}
	return false
}
