// Numeric-field repair orchestration for the layout pipeline path. It
// applies the conservative RepairNIK confusion cleanup to the NIK and a
// structurally-gated confusion cleanup to the numeric-only date fields
// (tanggalLahir, berlakuHingga, after the parser normalizer). Repair never
// inserts a digit, never touches free text, and never fails a document; the
// repaired NIK is reported with status invalid and a NIK_REPAIRED warning
// (structural repair, never verification).

package validation

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"ktp-ocr/pkg/ktp"
)

// RepairNumericFields applies the conservative digit repair to the parsed
// fields and returns the warnings it appended:
//
//   - nik: RepairNIK is applied when the current value is not structurally
//     valid. Exactly one structurally valid candidate replaces the value
//     with status invalid and a NIK_REPAIRED warning (the original text is
//     the Suggestion). Zero or several candidates never change the value: a
//     value that is already exactly 16 digits stays and is reported invalid
//     with the structural ValidateNIK warnings; anything else stays
//     unreadable with the raw text kept.
//   - tanggalLahir / berlakuHingga: a numeric-only value whose OCR
//     confusion characters map to a valid DD-MM-YYYY date is cleaned; free
//     text ("SEUMUR HIDUP") and already-valid dates are untouched. Date
//     cleanup changes no status and emits no warning.
//   - tempatLahir: when the tanggalLahir field is missing and the place
//     value ends with a trailing date token, the token moves to
//     tanggalLahir (a combined label the layout merged into one value;
//     repair only separates, never edits letters). Place status stays ok.
//
// Callers run AddNIKConsistencyWarnings afterwards so the consistency check
// sees the repaired values.
func RepairNumericFields(fields map[ktp.FieldName]ktp.FieldResult) []ktp.Warning {
	var appended []ktp.Warning
	appended = append(appended, repairNIKField(fields)...)
	appended = append(appended, repairDateField(fields, ktp.FieldTanggalLahir)...)
	appended = append(appended, repairDateField(fields, ktp.FieldBerlakuHingga)...)
	repairTempatTglField(fields)
	return appended
}

// repairNIKField repairs one NIK field per the RepairNumericFields contract
// and returns the warnings it appended.
func repairNIKField(fields map[ktp.FieldName]ktp.FieldResult) []ktp.Warning {
	fr, ok := fields[ktp.FieldNIK]
	if !ok {
		return nil
	}
	text := valueOrRaw(fr)
	if text == "" {
		return nil
	}
	if _, warns := ValidateNIK(text); len(warns) == 0 {
		return nil // already structurally valid: untouched
	}

	candidates := RepairNIK(text)
	if len(candidates) == 1 {
		repaired := candidates[0]
		fr.Value = &repaired
		fr.Status = ktp.StatusInvalid
		w := ktp.Warning{
			Code:       ktp.WarningNIKRepaired,
			Message:    "NIK accepted only after OCR digit repair (separators stripped, confusion characters mapped); structural repair, never verification",
			Field:      ktp.FieldNIK,
			Suggestion: text,
		}
		fr.Warnings = append(fr.Warnings, w)
		fields[ktp.FieldNIK] = fr
		return []ktp.Warning{w}
	}

	// No single candidate: no digit is invented. A value that is already
	// exactly 16 digits is kept and reported invalid with the structural
	// warnings; anything else stays unreadable with the raw text kept.
	if isASCIIDigits16(text) {
		_, warns := ValidateNIK(text)
		fr.Status = ktp.StatusInvalid
		fr.Warnings = append(fr.Warnings, warns...)
		fields[ktp.FieldNIK] = fr
		return warns
	}
	fr.Value = nil
	fr.Status = ktp.StatusUnreadable
	fields[ktp.FieldNIK] = fr
	return nil
}

// repairDateField cleans one date field per the RepairNumericFields
// contract. It returns no warnings: date cleanup has no warning code and
// never claims verification.
func repairDateField(fields map[ktp.FieldName]ktp.FieldResult, name ktp.FieldName) []ktp.Warning {
	fr, ok := fields[name]
	if !ok {
		return nil
	}
	text := valueOrRaw(fr)
	if text == "" {
		return nil
	}
	if isValidDateText(text) {
		return nil // already structurally valid: untouched
	}
	repaired, ok := repairDateText(text)
	if !ok {
		return nil // not numeric-only, or no valid date: untouched
	}
	fr.Value = &repaired
	fields[name] = fr
	return nil
}

// repairDateText maps OCR confusion characters in a numeric-only date text
// to digits, unifies the separators, and returns the canonical DD-MM-YYYY
// form when the result is a real calendar date. Anything else (free text,
// unmapped characters, a non-date) returns false: no digit is invented.
func repairDateText(text string) (string, bool) {
	var b strings.Builder
	digits := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c >= '0' && c <= '9':
			b.WriteByte(c)
			digits++
		case c == '-' || c == ' ' || c == '.' || c == '/':
			b.WriteByte('-')
		default:
			d, ok := ocrToDigit[c]
			if !ok {
				return "", false
			}
			b.WriteByte(d)
			digits++
		}
	}
	if digits != 8 {
		return "", false
	}
	parts := strings.Split(b.String(), "-")
	if len(parts) != 3 || len(parts[0]) == 0 || len(parts[0]) > 2 ||
		len(parts[1]) == 0 || len(parts[1]) > 2 || len(parts[2]) != 4 {
		return "", false
	}
	day, err1 := strconv.Atoi(parts[0])
	month, err2 := strconv.Atoi(parts[1])
	year, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return "", false
	}
	if !isRealDate(year, month, day) {
		return "", false
	}
	return fmt.Sprintf("%02d-%02d-%04d", day, month, year), true
}

// isValidDateText reports whether s is exactly a valid DD-MM-YYYY calendar
// date with ASCII digits.
func isValidDateText(s string) bool {
	parts := strings.Split(s, "-")
	if len(parts) != 3 || len(parts[0]) != 2 || len(parts[1]) != 2 || len(parts[2]) != 4 {
		return false
	}
	day, err1 := strconv.Atoi(parts[0])
	month, err2 := strconv.Atoi(parts[1])
	year, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	return isRealDate(year, month, day)
}

// trailingDateToken matches a DD-MM-YYYY (or a single-digit day/month form)
// date at the end of a value, after any separator.
var trailingDateToken = regexp.MustCompile(`[\s./]*\b(\d{1,2})[-./ ](\d{1,2})[-./ ](\d{4})\s*$`)

// repairTempatTglField splits a place value that swallowed the birth date
// (the layout merged the combined Tempat/Tgl Lahir label into one value):
// when the place field is ok, the tanggalLahir field is missing, and the
// place value ends with a trailing valid date, the date moves to
// tanggalLahir with status ok. The place keeps its remaining text and ok
// status. Letters are never edited: repair only separates.
func repairTempatTglField(fields map[ktp.FieldName]ktp.FieldResult) {
	dl, ok := fields[ktp.FieldTanggalLahir]
	if ok && dl.Status != ktp.StatusMissing {
		return
	}
	tl, ok := fields[ktp.FieldTempatLahir]
	if !ok || tl.Status != ktp.StatusOK {
		return
	}
	text := valueOrRaw(tl)
	if text == "" {
		return
	}
	m := trailingDateToken.FindStringSubmatch(text)
	if m == nil {
		return
	}
	day, err1 := strconv.Atoi(m[1])
	month, err2 := strconv.Atoi(m[2])
	year, err3 := strconv.Atoi(m[3])
	if err1 != nil || err2 != nil || err3 != nil || !isRealDate(year, month, day) {
		return
	}
	place := strings.TrimRight(text[:len(text)-len(m[0])], " .,:;/-")
	if place == "" {
		return
	}
	date := fmt.Sprintf("%02d-%02d-%04d", day, month, year)
	tl.Value = &place
	tl.Raw = strPtr2(place)
	fields[ktp.FieldTempatLahir] = tl
	dl.Value = &date
	dl.Raw = strPtr2(date)
	dl.Status = ktp.StatusOK
	if dl.Warnings == nil {
		dl.Warnings = []ktp.Warning{}
	}
	fields[ktp.FieldTanggalLahir] = dl
}

func strPtr2(s string) *string { return &s }
