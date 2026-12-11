// Text-lines-to-fields parser. ParseLines consumes already-recognized text
// lines (no OCR, no image input, no model calls) and produces the public
// result contract. Parser-only output is always processing status "partial":
// a bad or missing field never fails the document. Raw text is preserved
// verbatim; only Value is normalized through the Task 3 normalizer.
package parser

import (
	"math"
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
	"nik":               ktp.FieldNIK,
	"nama":              ktp.FieldNama,
	"tempat lahir":      ktp.FieldTempatLahir,
	"tempat/tgl lahir":  ktp.FieldTempatLahir,
	"tgl lahir":         ktp.FieldTanggalLahir,
	"jenis kelamin":     ktp.FieldJenisKelamin,
	"alamat":            ktp.FieldAlamat,
	"rt/rw":             ktp.FieldRtRw,
	"kel/desa":          ktp.FieldKelurahan,
	"kelurahan":         ktp.FieldKelurahan,
	"kecamatan":         ktp.FieldKecamatan,
	"agama":             ktp.FieldAgama,
	"status perkawinan": ktp.FieldStatusPerkawinan,
	"pekerjaan":         ktp.FieldPekerjaan,
	"kewarganegaraan":   ktp.FieldKewarganegaraan,
	"berlaku hingga":    ktp.FieldBerlakuHingga,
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
		name, ok := fieldLabel[label]
		if !ok {
			continue
		}

		place, date := row.Value, ""
		hasDate := false
		if name == ktp.FieldTempatLahir && label == "tempat/tgl lahir" {
			place, date, hasDate = splitTempatTgl(row.Value)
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
func splitTempatTgl(value string) (place, date string, hasDate bool) {
	idx := strings.Index(value, ",")
	if idx < 0 {
		return value, "", false
	}
	return value[:idx], value[idx+1:], true
}
