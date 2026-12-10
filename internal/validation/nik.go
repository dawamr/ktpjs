// Structural NIK validation and consistency warnings. These checks inspect
// the structure of the NIK digits and the approved region dataset only. They
// are not identity verification and never imply a verdict; every finding is
// a warning and a bad field never fails the document.
package validation

import (
	"strconv"
	"strings"
	"time"

	"ktp-ocr/pkg/ktp"
)

// Two-digit-year policy (owner decision, resolved 2026-12-10, see
// docs/OPEN-DECISIONS.md item 9): a NIK encodes only the last two digits of
// the birth year, so both century readings, 19YY and 20YY, are accepted.
// Month and day checks are independent of the century; February 29 is valid
// when either reading is a leap year. The consistency check against
// tanggalLahir emits NIK_DOB_MISMATCH only when the day, month, or year
// matches neither 19YY nor 20YY. BirthDate keeps the canonical 20YY reading
// as a deterministic structural comparison value; it is never evidence of
// the person's birth year and is never reported as identity data. No field
// value is ever altered.
const yearBase = 2000

// NIKDetails is the structural content of one structurally valid NIK.
// BirthDate carries the canonical 20YY policy year under the both-centuries
// owner decision; Gender is the canonical vocabulary value ("LAKI-LAKI" or
// "PEREMPUAN"). All fields are populated only when ValidateNIK returns no
// warnings.
type NIKDetails struct {
	RegionCode string
	BirthDate  time.Time
	Gender     string
}

// ValidateNIK performs structural checks on a synthetic-or-real NIK string:
// exactly 16 ASCII digits; a first-six-digit region prefix known from the
// approved wilayah dataset; a birth-date component with month 01-12 and a day
// of 01-31 for male or 41-71 for female (40 subtracted); and a calendar date
// valid under the both-centuries two-digit-year policy (19YY or 20YY; 29 Feb
// valid when either reading is a leap year). It returns the structural
// details for a fully valid NIK, and one warning per failed check mapped to
// the stable existing codes. It never mutates values and never fails a
// document; the caller decides field status from the warnings.
func ValidateNIK(raw string) (NIKDetails, []ktp.Warning) {
	if !isASCIIDigits16(raw) {
		return NIKDetails{}, []ktp.Warning{{
			Code:    ktp.WarningNIKLength,
			Message: "NIK must be exactly 16 ASCII digits",
			Field:   ktp.FieldNIK,
		}}
	}

	var warnings []ktp.Warning
	if !knownRegionCode(raw[:6]) {
		warnings = append(warnings, ktp.Warning{
			Code:    ktp.WarningNIKRegionUnknown,
			Message: "NIK region-code prefix is not in the approved region dataset",
			Field:   ktp.FieldNIK,
		})
	}

	day, month, year := raw[6:8], raw[8:10], raw[10:12]

	dayNum, err := strconv.Atoi(day)
	if err != nil {
		warnings = append(warnings, birthdateWarning())
		return NIKDetails{}, warnings
	}
	gender := "LAKI-LAKI"
	if dayNum >= 41 && dayNum <= 71 {
		dayNum -= 40
		gender = "PEREMPUAN"
	} else if dayNum < 1 || dayNum > 31 {
		warnings = append(warnings, birthdateWarning())
		return NIKDetails{}, warnings
	}

	monthNum, err := strconv.Atoi(month)
	if err != nil || monthNum < 1 || monthNum > 12 {
		warnings = append(warnings, birthdateWarning())
		return NIKDetails{}, warnings
	}

	yearNum, err := strconv.Atoi(year)
	if err != nil {
		warnings = append(warnings, birthdateWarning())
		return NIKDetails{}, warnings
	}
	// Both-centuries decision: the day/month must be a real calendar date in
	// the 19YY or the 20YY reading; 29 Feb is valid when either is a leap
	// year. BirthDate keeps the canonical 20YY reading (always a real date
	// whenever either reading is).
	fullYear := yearBase + yearNum
	birthDate := time.Date(fullYear, time.Month(monthNum), dayNum, 0, 0, 0, 0, time.UTC)
	if !isRealDate(fullYear, monthNum, dayNum) && !isRealDate(1900+yearNum, monthNum, dayNum) {
		warnings = append(warnings, birthdateWarning())
		return NIKDetails{}, warnings
	}

	if len(warnings) != 0 {
		return NIKDetails{}, warnings
	}
	return NIKDetails{
		RegionCode: raw[:6],
		BirthDate:  birthDate,
		Gender:     gender,
	}, nil
}

func birthdateWarning() ktp.Warning {
	return ktp.Warning{
		Code:    ktp.WarningNIKBirthdateInvalid,
		Message: "NIK birth-date component is not a valid calendar date",
		Field:   ktp.FieldNIK,
	}
}

// isRealDate reports whether y-m-d is a real Gregorian calendar date (no
// time.Date normalization of out-of-range components).
func isRealDate(y, m, d int) bool {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return t.Year() == y && t.Month() == time.Month(m) && t.Day() == d
}

// isASCIIDigits16 reports whether s is exactly 16 ASCII digit characters.
func isASCIIDigits16(s string) bool {
	if len(s) != 16 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// AddNIKConsistencyWarnings compares a structurally valid NIK birth date and
// gender with the nonempty extracted tanggalLahir and jenisKelamin values and
// appends NIK_DOB_MISMATCH / NIK_GENDER_MISMATCH to the relevant field's
// warnings, returning the appended warnings. Raw, Value, Confidence and
// Status are never changed; unparseable or unknown comparison values and a
// structurally invalid or absent NIK produce no warning. Dates are compared
// by day, month, and year against both century readings: the year matches
// when it equals 19YY or 20YY (see the two-digit-year policy above). Gender is
// compared case-insensitively against the exact known vocabulary.
func AddNIKConsistencyWarnings(fields map[ktp.FieldName]ktp.FieldResult) []ktp.Warning {
	var appended []ktp.Warning

	nikField, ok := fields[ktp.FieldNIK]
	if !ok {
		return nil
	}
	nikText := valueOrRaw(nikField)
	if nikText == "" {
		return nil
	}
	details, warnings := ValidateNIK(nikText)
	if len(warnings) != 0 {
		return nil
	}

	if dobText := valueOrRaw(fields[ktp.FieldTanggalLahir]); dobText != "" {
		if dobMismatch(details.BirthDate, dobText) {
			w := ktp.Warning{
				Code:    ktp.WarningNIKDOB,
				Message: "NIK birth date disagrees with tanggalLahir",
				Field:   ktp.FieldTanggalLahir,
			}
			appended = appendFieldWarning(fields, ktp.FieldTanggalLahir, w, appended)
		}
	}

	if genderText := valueOrRaw(fields[ktp.FieldJenisKelamin]); genderText != "" {
		if genderMismatch(details.Gender, genderText) {
			w := ktp.Warning{
				Code:    ktp.WarningNIKGender,
				Message: "NIK gender digit disagrees with jenisKelamin",
				Field:   ktp.FieldJenisKelamin,
			}
			appended = appendFieldWarning(fields, ktp.FieldJenisKelamin, w, appended)
		}
	}

	return appended
}

// valueOrRaw returns the normalized value when present and nonempty,
// otherwise the raw text. It never trims or alters either.
func valueOrRaw(fr ktp.FieldResult) string {
	if fr.Value != nil && *fr.Value != "" {
		return *fr.Value
	}
	if fr.Raw != nil {
		return *fr.Raw
	}
	return ""
}

// dobMismatch reports whether a tanggalLahir value disagrees with a
// structural birth date. Values not in the canonical DD-MM-YYYY form produced
// by the normalizer are unparseable and never disagree. Under the
// both-centuries owner decision, the year matches when it equals 19YY or
// 20YY; a mismatch is emitted only when the day, month, or year matches
// neither reading. No value is altered.
func dobMismatch(birthDate time.Time, value string) bool {
	parts := strings.Split(value, "-")
	if len(parts) != 3 {
		return false
	}
	day, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	month, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	year, err := strconv.Atoi(parts[2])
	if err != nil || len(parts[2]) != 4 {
		return false
	}
	yy := birthDate.Year() % 100
	yearMatches := year == 1900+yy || year == 2000+yy
	return birthDate.Day() != day ||
		int(birthDate.Month()) != month ||
		!yearMatches
}

// knownGenderValues is the canonical gender vocabulary, compared
// case-insensitively with collapsed internal whitespace. Values outside it
// are unknown and never disagree.
var knownGenderValues = map[string]bool{
	"laki-laki": true,
	"laki laki": true,
	"perempuan": true,
}

// genderKey canonicalizes a gender string to a single comparison key so
// hyphen and space variants ("laki-laki", "laki laki") compare equal.
func genderKey(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(s), " ")), " ", "-")
}

// genderMismatch reports whether an extracted jenisKelamin value disagrees
// with the NIK gender. Unknown values never disagree.
func genderMismatch(nikGender, value string) bool {
	normalized := strings.ToLower(strings.Join(strings.Fields(value), " "))
	if !knownGenderValues[normalized] {
		return false
	}
	return genderKey(normalized) != genderKey(nikGender)
}

// appendFieldWarning appends w to the field's warnings in the map, keeps
// every other field attribute untouched, and returns the updated slice.
func appendFieldWarning(
	fields map[ktp.FieldName]ktp.FieldResult,
	name ktp.FieldName,
	w ktp.Warning,
	appended []ktp.Warning,
) []ktp.Warning {
	fr, ok := fields[name]
	if !ok {
		return append(appended, w)
	}
	fr.Warnings = append(fr.Warnings, w)
	fields[name] = fr
	return append(appended, w)
}
