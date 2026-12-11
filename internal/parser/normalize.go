// Field normalization primitives. Normalization is field-specific,
// deterministic and limited to explicit, unambiguous formatting: trimming,
// collapsing horizontal whitespace, date-format canonicalization and exact
// vocabulary alias mapping. Raw text is always preserved verbatim; only
// Value is normalized. Ambiguous or unknown text is never altered, and no
// fuzzy matching, OCR-confusion substitution or title-casing happens here.
package parser

import (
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

// freeTextFields collapse repeated horizontal whitespace in addition to the
// generic trim. Punctuation inside the text is never touched.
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
		"islam":     "ISLAM",
		"kristen":   "KRISTEN",
		"katolik":   "KATOLIK",
		"hindu":     "HINDU",
		"budha":     "BUDHA",
		"konghucu":  "KONGHUCU",
		"kong hucu": "KONGHUCU",
	},
	ktp.FieldStatusPerkawinan: {
		"belum kawin": "BELUM KAWIN",
		"kawin":       "KAWIN",
		"cerai hidup": "CERAI HIDUP",
		"cerai mati":  "CERAI MATI",
		// Space-dropped spellings of the same exact vocabulary words.
		"belumkawin": "BELUM KAWIN",
		"ceraihidup": "CERAI HIDUP",
		"ceraimati":  "CERAI MATI",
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
		value = horizontalWhitespace.ReplaceAllString(value, " ")
	default:
		// Any unrecognized field name: trim and collapse horizontal
		// whitespace, same as free text.
		value = horizontalWhitespace.ReplaceAllString(value, " ")
	}

	return Normalized{Value: value, Raw: raw, Changed: value != raw}
}

// normalizeRtRw canonicalizes the rtRw separator to "/" when the text is
// exactly two digit groups joined by one unambiguous separator. Group widths
// are kept as recognized (no padding); anything else is returned unchanged.
func normalizeRtRw(value string) string {
	m := rtRwFormat.FindStringSubmatch(value)
	if m == nil {
		return value
	}
	return m[1] + "/" + m[2]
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
