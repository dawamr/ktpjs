// Text-lines-to-fields parser. ParseLines consumes already-recognized text
// lines (no OCR, no image input, no model calls) and produces the public
// result contract. Parser-only output is always processing status "partial":
// a bad or missing field never fails the document. Raw text is preserved
// verbatim; only Value is normalized through the Task 3 normalizer.
package parser

import (
	"math"
	"regexp"
	"sort"
	"strings"

	"ktp-ocr/pkg/ktp"
)

// TextLine is one recognized text line. Confidence is the optional
// recognizer score, copied unchanged into the result when it is a finite
// value in [0,1]; invalid or non-finite scores are not fabricated and the
// field reports no confidence instead.
type TextLine struct {
	Text       string
	Confidence *float64
	// Box is the line's geometry in image coordinates, attached by the
	// decode stage when the detector supplied boxes. Nil when the source
	// stage has no geometry (legacy/fake). The parser itself never reads
	// it; it exists for the layout row-reconstruction stage.
	Box *Box
}

// Box is an axis-aligned text-box rectangle in image coordinates: X0/Y0
// inclusive min, X1/Y1 exclusive max.
type Box struct {
	X0, Y0, X1, Y1 int
}

// fieldLabel maps one recognized Indonesian label to the contract field it
// belongs to. This is a small explicit set: anything else is an unknown line
// and is ignored. Matching is case- and whitespace-insensitive on the label
// side.
var fieldLabel = map[string]ktp.FieldName{
	"nik":                  ktp.FieldNIK,
	"nama":                 ktp.FieldNama,
	"tempat lahir":         ktp.FieldTempatLahir,
	"tempat/tgl lahir":     ktp.FieldTempatLahir,
	"tempat/tanggal lahir": ktp.FieldTempatLahir,
	"tgl lahir":            ktp.FieldTanggalLahir,
	"jenis kelamin":        ktp.FieldJenisKelamin,
	"alamat":               ktp.FieldAlamat,
	"rt/rw":                ktp.FieldRtRw,
	"kel/desa":             ktp.FieldKelurahan,
	"kelurahan":            ktp.FieldKelurahan,
	"kecamatan":            ktp.FieldKecamatan,
	"agama":                ktp.FieldAgama,
	"status perkawinan":    ktp.FieldStatusPerkawinan,
	"pekerjaan":            ktp.FieldPekerjaan,
	"kewarganegaraan":      ktp.FieldKewarganegaraan,
	"berlaku hingga":       ktp.FieldBerlakuHingga,
}

// labelValueSep separates label and value on one line. Only the first
// separator counts; the value may itself contain separators.
const labelValueSep = ":"

// ModelVersionParser is the neutral model version reported by parser-only
// results: no model was involved.
const ModelVersionParser = "none"

// ParseLines extracts KTP fields from recognized text lines. Every field of
// ktp.AllFields is present in the output, initialized as missing:
//
//   - a recognized label with a nonempty value sets the field to ok, with Raw
//     preserved verbatim and Value normalized by NormalizeField;
//   - a recognized label with an empty or whitespace-only value is unreadable;
//   - duplicated labels with the same value are accepted once; duplicated
//     labels with conflicting values leave the field unreadable with no
//     guessed value;
//   - unrecognized lines are ignored;
//   - a bad field never fails other fields or the document.
//
// Multi-line alamat is NOT joined (owner baseline): the alamat value stops
// at the next recognized label. Continuation lines of a multi-line alamat
// carry no label themselves, so they are ignored as unrecognized lines and
// the alamat field stays ok with only the first-line value. A truncated
// alamat is a known limit, not an error.
//
// The returned result always has meta.status "partial": parser-only output
// never reports "complete" (fields may still be missing) and never "failed"
// (the pipeline ran). No document verdict is produced.
func ParseLines(lines []TextLine) ktp.Result {
	fields := make(map[ktp.FieldName]ktp.FieldResult, len(ktp.AllFields))
	for _, name := range ktp.AllFields {
		fields[name] = ktp.FieldResult{Status: ktp.StatusMissing, Warnings: []ktp.Warning{}}
	}

	// seen tracks fields that already accepted a value; duplicate tracks
	// fields that saw a second, conflicting candidate.
	seen := make(map[ktp.FieldName]bool, len(fields))
	conflict := make(map[ktp.FieldName]bool)

	for _, line := range lines {
		label, value, ok := splitLabelValue(line.Text)
		if !ok {
			continue
		}
		name, ok := fieldLabel[label]
		if !ok {
			continue
		}

		// The combined label fills two fields: place of birth before the
		// comma, date of birth after it. Without a comma only the place is
		// filled and the date field is untouched. Value text is passed
		// verbatim (leading whitespace included); Raw is preserved and only
		// Value is trimmed by the normalizer.
		place, date := value, ""
		hasDate := false
		if name == ktp.FieldTempatLahir && label == "tempat/tgl lahir" {
			place, date, hasDate = splitTempatTgl(value)
		}

		applyCandidate(fields, seen, conflict, name, place, line.Confidence)
		if hasDate {
			applyCandidate(fields, seen, conflict, ktp.FieldTanggalLahir, date, line.Confidence)
		}
	}

	for name := range conflict {
		fr := fields[name]
		fr.Status = ktp.StatusUnreadable
		fr.Value = nil
		fields[name] = fr
	}

	return ktp.Result{
		Fields:   fields,
		Warnings: []ktp.Warning{},
		Meta: ktp.Meta{
			Status:       ktp.ProcessingPartial,
			ModelVersion: ModelVersionParser,
			Verification: ktp.VerificationUnverified,
		},
	}
}

// applyCandidate records one recognized value candidate for a field,
// implementing the duplicate rules. Empty values mark unreadable.
func applyCandidate(
	fields map[ktp.FieldName]ktp.FieldResult,
	seen, conflict map[ktp.FieldName]bool,
	name ktp.FieldName, value string, confidence *float64,
) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		if !seen[name] {
			fields[name] = unreadable(confidence)
		}
		return
	}
	if seen[name] {
		normalized := NormalizeField(name, value).Value
		if prev := fields[name]; prev.Value == nil || *prev.Value != normalized {
			conflict[name] = true
		}
		return
	}
	normalized := NormalizeField(name, value)
	seen[name] = true
	fields[name] = ktp.FieldResult{
		Value:      &normalized.Value,
		Raw:        &normalized.Raw,
		Confidence: sanitizeConfidence(confidence),
		Status:     ktp.StatusOK,
		Warnings:   []ktp.Warning{},
	}
}

// Row is one already-split label/value line, produced by the layout row
// reconstruction stage (GroupRows -> SplitRow -> AttachContinuations). The
// parser re-validates the label against the same fieldLabel map: the row
// path never trusts the layout split blindly.
type Row struct {
	Label      string
	Value      string
	Confidence *float64
}

// maxLabelEdits is the OCR-variant fallback budget for label lookup: a
// recognized label whose normalized text differs from a known label by at
// most this many single-character edits (insertion, deletion, substitution)
// still maps to that field. One edit covers the common OCR slips on labels
// (a dropped separator, one misread letter); two or more edits are treated
// as unknown text. Bounded, vocabulary-constrained, and never applied to
// values.
const maxLabelEdits = 1

// maxLabelEditsWide is the extended budget for the two-word combined birth
// label only. The printed "Tempat/Tgl Lahir" merges into "TempaUTgI Lahir"
// when the T and the slash collapse into one glyph: two edits from the
// combined key. The extended budget applies only to that one key, whose
// two-word shape and long first word make a 2-edit coincidence with any
// other label impossible (the nearest other label is 4 edits away). Still
// vocabulary-constrained, still never applied to values.
const maxLabelEditsWide = 2

// wideEditKey is the label vocabulary key eligible for maxLabelEditsWide.
const wideEditKey = "tempat/tgl lahir"

// lookupLabel maps a normalized label to its field: exact match first, then
// the closest known label within maxLabelEdits edits. Ties keep the first
// key in sorted order for determinism. It returns the matched vocabulary
// key (which may differ from the input on the fuzzy path) so callers can
// apply key-specific semantics. Returns ok=false for unknown text.
func lookupLabel(label string) (name ktp.FieldName, key string, ok bool) {
	if name, ok := fieldLabel[label]; ok {
		return name, label, true
	}
	keys := make([]string, 0, len(fieldLabel))
	for k := range fieldLabel {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	bestKey, bestDist := "", maxLabelEdits+1
	for _, k := range keys {
		d := editDistance(label, k)
		if d < bestDist {
			bestKey, bestDist = k, d
		}
	}
	if bestDist <= maxLabelEdits {
		return fieldLabel[bestKey], bestKey, true
	}
	// Extended budget for the combined birth label only: its merged OCR
	// form sits two edits away, and no other label is within 4 edits of
	// anything that close to this key.
	if wideKey := fieldLabel[wideEditKey]; wideKey != "" {
		d := editDistance(label, wideEditKey)
		if d <= maxLabelEditsWide && d < bestDist {
			return wideKey, wideEditKey, true
		}
	}
	return "", "", false
}

// editDistance is the Levenshtein distance between two ASCII strings.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min3(curr[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}

// ParseRows extracts KTP fields from structured rows whose label and value
// have already been separated by the layout stage. Semantics mirror
// ParseLines: unknown or empty labels are ignored; a recognized label with
// an empty value is unreadable; duplicated labels with the same value are
// accepted once and conflicting values leave the field unreadable with no
// guessed value; the combined "tempat/tgl lahir" label splits its value at
// the comma into tempatLahir and tanggalLahir. The label is trimmed of a
// trailing ":" before lookup. Raw is the value text verbatim.
//
// The row path bypasses splitLabelValue (layout already split label from
// value) but never merges geometry into the parser: ParseRows is pure text.
// meta stays "partial" and "unverified" exactly like ParseLines.
func ParseRows(rows []Row) ktp.Result {
	fields := make(map[ktp.FieldName]ktp.FieldResult, len(ktp.AllFields))
	for _, name := range ktp.AllFields {
		fields[name] = ktp.FieldResult{Status: ktp.StatusMissing, Warnings: []ktp.Warning{}}
	}

	seen := make(map[ktp.FieldName]bool, len(fields))
	conflict := make(map[ktp.FieldName]bool)

	for _, row := range rows {
		label := strings.ToLower(strings.TrimSpace(row.Label))
		label = horizontalWhitespace.ReplaceAllString(label, " ")
		label = strings.TrimRight(label, ": ")
		name, matchedKey, ok := lookupLabel(label)
		if !ok {
			name, matchedKey, ok = lookupLabelPrefix(label)
		}
		if !ok {
			name, matchedKey, ok = lookupLabelSepRemoved(label)
		}
		if !ok {
			// The label column can carry noise next to the real label
			// (a misread fragment of the neighboring text). Try each
			// whitespace-separated part: the column holds at most one
			// known label, so the first matching part is the field.
			for _, part := range strings.Fields(label) {
				if n, k, pok := lookupLabel(part); pok {
					name, matchedKey, ok = n, k, true
					break
				}
			}
		}
		if !ok {
			continue
		}
		value := stripSideLabels(row.Value)
		place, date := value, ""
		hasDate := false
		if name == ktp.FieldTempatLahir && isCombinedTempatKey(matchedKey) {
			place, date, hasDate = splitTempatTgl(value)
		}

		applyCandidate(fields, seen, conflict, name, place, row.Confidence)
		if hasDate {
			applyCandidate(fields, seen, conflict, ktp.FieldTanggalLahir, date, row.Confidence)
		}
	}

	for name := range conflict {
		fr := fields[name]
		fr.Status = ktp.StatusUnreadable
		fr.Value = nil
		fields[name] = fr
	}

	return ktp.Result{
		Fields:   fields,
		Warnings: []ktp.Warning{},
		Meta: ktp.Meta{
			Status:       ktp.ProcessingPartial,
			ModelVersion: ModelVersionParser,
			Verification: ktp.VerificationUnverified,
		},
	}
}

// unreadable builds the result for a field that was found but produced no
// usable text.
func unreadable(confidence *float64) ktp.FieldResult {
	return ktp.FieldResult{
		Confidence: sanitizeConfidence(confidence),
		Status:     ktp.StatusUnreadable,
		Warnings:   []ktp.Warning{},
	}
}

// sanitizeConfidence copies a recognizer score unchanged when it is a finite
// value in [0,1]; anything else reports no confidence rather than a
// fabricated one.
func sanitizeConfidence(c *float64) *float64 {
	if c == nil {
		return nil
	}
	if math.IsNaN(*c) || math.IsInf(*c, 0) || *c < 0 || *c > 1 {
		return nil
	}
	return c
}

// splitLabelValue splits "Label : value". The label must match a known label
// prefix before the first separator; lines without a separator, or whose text
// before the separator is not a known label, are not label/value lines.
func splitLabelValue(text string) (label, value string, ok bool) {
	idx := strings.Index(text, labelValueSep)
	if idx < 0 {
		return "", "", false
	}
	rawLabel := strings.ToLower(strings.TrimSpace(text[:idx]))
	rawLabel = horizontalWhitespace.ReplaceAllString(rawLabel, " ")
	name, known := fieldLabel[rawLabel]
	if !known {
		return "", "", false
	}
	return rawLabel, text[idx+len(labelValueSep):], name != ""
}

// splitTempatTgl splits the value of the combined "Tempat/Tgl Lahir" label:
// the place is the text before the first comma, the date the text after it.
// Without a comma the whole value is the place and the date is empty. Both
// parts are returned verbatim, leading whitespace included; trimming happens
// only on the normalized Value side.
// dateToken matches a full KTP date (DD-MM-YYYY) inside a value.
var dateToken = regexp.MustCompile(`\d{2}-\d{2}-\d{4}`)

// splitTempatTgl separates the combined birth place/date value into the two
// contract fields. The card uses either a comma or a slash after the place;
// the date itself is always DD-MM-YYYY, so a date token is a safe split
// point when no comma is present. Without a date the whole value is the
// place.
func splitTempatTgl(value string) (place, date string, hasDate bool) {
	if idx := strings.Index(value, ","); idx >= 0 {
		return value[:idx], value[idx+1:], true
	}
	if loc := dateToken.FindStringIndex(value); loc != nil {
		place := strings.TrimRight(strings.TrimSpace(value[:loc[0]]), "/ ")
		return place, value[loc[0]:loc[1]], true
	}
	return value, "", false
}

// isCombinedTempatKey reports whether a matched label vocabulary key is a
// combined birth place and date label. Both printed spellings on KTPs (the
// abbreviated "tgl" and the full "tanggal") are combined labels.
func isCombinedTempatKey(key string) bool {
	return key == "tempat/tgl lahir" || key == "tempat/tanggal lahir"
}

// labelEditsInsensitive maps the label with the printed "/" separator read
// as a letter or dropped: the T-and-slash merge ("TempaUTgI") is the one
// OCR failure that turns the combined birth label into unknown text, so the
// separator is removed from both sides and all spaces are dropped before
// the bounded edit distance. Returns ok=false unless the joined text is
// within maxLabelEdits of the joined combined key ("tempattgllahir": the
// space and slash disappear in the join). The nearest other label is 3
// edits away, so the match stays unambiguous. Never applied to values.
var sepRemoved = regexp.MustCompile(`[^a-z0-9]`)

const sepRemovedCombinedKey = "tempattgllahir"

func lookupLabelSepRemoved(label string) (ktp.FieldName, string, bool) {
	stripped := sepRemoved.ReplaceAllString(label, "")
	if stripped == sepRemoved.ReplaceAllString(wideEditKey, "") {
		return fieldLabel[wideEditKey], wideEditKey, true
	}
	if d := editDistance(stripped, sepRemovedCombinedKey); d <= maxLabelEditsWide {
		return fieldLabel[wideEditKey], wideEditKey, true
	}
	return "", "", false
}

// labelPrefixWords caps how many leading label words the prefix lookup
// joins: the label column can carry a stray next-word fragment (e.g. the
// first word of the value) after the label, but not more than a few words.
const labelPrefixWords = 4

// lookupLabelPrefix maps a label to its field when the label text starts
// with a known vocabulary phrase: the label column can carry the first word
// of the value (or other stray text) after the label, and the field is then
// still the leading phrase. The longest leading phrase wins; phrases match
// exactly after normalization. Returns ok=false when no leading phrase is a
// known label.
func lookupLabelPrefix(label string) (ktp.FieldName, string, bool) {
	words := strings.Fields(label)
	for k := len(words); k >= 1 && k <= labelPrefixWords; k-- {
		phrase := strings.Join(words[:k], " ")
		if name, ok := fieldLabel[phrase]; ok {
			return name, phrase, true
		}
	}
	return "", "", false
}

// sideLabelPattern matches printed labels of card columns that are not
// contract fields (Gol. Darah) with their optional trailing separator.
// When the row merge pulls such a box into a neighboring row's value, the
// printed label text is stripped: it is fixed card text, not value content.
var sideLabelPattern = regexp.MustCompile(`(?i)\s*gol[. ]+darah\s*:?\s*$`)

// stripSideLabels removes a trailing non-contract label (Gol. Darah) from a
// row value. The rest of the value, including whitespace, is verbatim.
func stripSideLabels(value string) string {
	return sideLabelPattern.ReplaceAllString(value, "")
}
