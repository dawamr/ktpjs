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

// Two-digit-year policy: a NIK encodes only the last two digits of the birth
// year, so the century cannot be inferred structurally. Month and day are
// checked independent of the century; the only place the year matters is the
// February 29 leap-day rule. This package reads YY as 20YY (years 2000-2099)
// because that makes the policy deterministic and keeps every February 29
// with YY divisible by 4 valid. The resulting BirthDate is a structural
// comparison value, not evidence of the person's birth year, and is never
// reported as identity data. Owner review should confirm this policy before
// behavior is frozen (plan self-review, unresolved decision).
const yearBase = 2000

// NIKDetails is the structural content of one structurally valid NIK.
// BirthDate carries the documented 20YY policy year; Gender is the canonical
// vocabulary value ("LAKI-LAKI" or "PEREMPUAN"). All fields are populated
// only when ValidateNIK returns no warnings.
type NIKDetails struct {
	RegionCode string
	BirthDate  time.Time
	Gender     string
}

// ValidateNIK performs structural checks on a synthetic-or-real NIK string:
// exactly 16 ASCII digits; a first-six-digit region prefix known from the
// approved wilayah dataset; a birth-date component with month 01-12 and a day
// of 01-31 for male or 41-71 for female (40 subtracted); and a valid calendar
// date under the documented two-digit-year policy. It returns the structural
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
	fullYear := yearBase + yearNum
	birthDate := time.Date(fullYear, time.Month(monthNum), dayNum, 0, 0, 0, 0, time.UTC)
	if birthDate.Year() != fullYear || birthDate.Month() != time.Month(monthNum) || birthDate.Day() != dayNum {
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
// by day, month and the last two digits of the year only: the NIK cannot
// encode the century (see the two-digit-year policy above). Gender is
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
// by the normalizer are unparseable and never disagree. Only day, month and
// the two-digit year are compared: the century is not encodable in a NIK.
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
	return birthDate.Day() != day ||
		int(birthDate.Month()) != month ||
		birthDate.Year()%100 != year%100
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
