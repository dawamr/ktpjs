package validation

import (
	"testing"
	"time"

	"ktp-ocr/pkg/ktp"
)

// Every NIK in this file is a synthetic test vector. None encodes a real
// person: region codes are structural identifiers from the approved wilayah
// dataset, dates are arbitrary and serials are always 0001.

// validNIKs are structurally valid synthetic NIKs. YY is read under the
// documented two-digit-year policy (20YY, see nik.go).
var validNIKs = []struct {
	name   string
	nik    string
	region string
	day    int // NIK day component after the female +40 adjustment
	month  int
	year   int // the documented 20YY policy year
	gender string
}{
	{"male january", "1101010101010001", "110101", 1, 1, 2001, "LAKI-LAKI"},
	{"female day boundary 41", "1101014101010001", "110101", 1, 1, 2001, "PEREMPUAN"},
	{"female day boundary 71", "1101017101010001", "110101", 31, 1, 2001, "PEREMPUAN"},
	{"male day boundary 31", "1101013101010001", "110101", 31, 1, 2001, "LAKI-LAKI"},
	{"male day boundary 01", "1101010101010001", "110101", 1, 1, 2001, "LAKI-LAKI"},
	{"leap day 2000", "1101012902000001", "110101", 29, 2, 2000, "LAKI-LAKI"},
	{"female leap day 2000", "1101016902000001", "110101", 29, 2, 2000, "PEREMPUAN"},
}

func TestValidateNIKValid(t *testing.T) {
	for _, tc := range validNIKs {
		t.Run(tc.name, func(t *testing.T) {
			details, warnings := ValidateNIK(tc.nik)
			if len(warnings) != 0 {
				t.Fatalf("ValidateNIK(%q) warnings = %v, want none", tc.nik, warnings)
			}
			if details.RegionCode != tc.region {
				t.Errorf("RegionCode = %q, want %q", details.RegionCode, tc.region)
			}
			wantDate := time.Date(tc.year, time.Month(tc.month), tc.day, 0, 0, 0, 0, time.UTC)
			if !details.BirthDate.Equal(wantDate) {
				t.Errorf("BirthDate = %v, want %v", details.BirthDate, wantDate)
			}
			if details.Gender != tc.gender {
				t.Errorf("Gender = %q, want %q", details.Gender, tc.gender)
			}
		})
	}
}

// invalidNIKs are synthetic vectors that must fail exactly one structural
// check and produce the mapped warning code, with zero details.
var invalidNIKs = []struct {
	name     string
	nik      string
	wantCode string
}{
	{"15 digits", "110101010101001", ktp.WarningNIKLength},
	{"17 digits", "11010101010100012", ktp.WarningNIKLength},
	{"empty", "", ktp.WarningNIKLength},
	{"letters", "110101a101010001", ktp.WarningNIKLength},
	{"unicode numerals", "١١٠١٠١٠١٠١٠١٠٠٠١", ktp.WarningNIKLength},
	{"unknown region", "9999990101010001", ktp.WarningNIKRegionUnknown},
	{"unknown region valid date", "9999992902000001", ktp.WarningNIKRegionUnknown},
	{"female day 40 (day 00)", "1101014001010001", ktp.WarningNIKBirthdateInvalid},
	{"female day 72 (day 32)", "1101017201010001", ktp.WarningNIKBirthdateInvalid},
	{"male day 00", "1101010001010001", ktp.WarningNIKBirthdateInvalid},
	{"male day 32", "1101013201010001", ktp.WarningNIKBirthdateInvalid},
	{"month 00", "1101010100010001", ktp.WarningNIKBirthdateInvalid},
	{"month 13", "1101010113010001", ktp.WarningNIKBirthdateInvalid},
	{"february 30", "1101013002010001", ktp.WarningNIKBirthdateInvalid},
	{"february 29 non-leap", "1101012902010001", ktp.WarningNIKBirthdateInvalid},
	{"april 31", "1101013104010001", ktp.WarningNIKBirthdateInvalid},
}

func TestValidateNIKInvalid(t *testing.T) {
	for _, tc := range invalidNIKs {
		t.Run(tc.name, func(t *testing.T) {
			details, warnings := ValidateNIK(tc.nik)
			if len(warnings) != 1 {
				t.Fatalf("ValidateNIK(%q) got %d warnings, want 1: %v", tc.nik, len(warnings), warnings)
			}
			if warnings[0].Code != tc.wantCode {
				t.Errorf("Code = %q, want %q", warnings[0].Code, tc.wantCode)
			}
			if warnings[0].Field != ktp.FieldNIK {
				t.Errorf("Field = %q, want %q", warnings[0].Field, ktp.FieldNIK)
			}
			if details != (NIKDetails{}) {
				t.Errorf("details = %+v, want zero NIKDetails on any structural failure", details)
			}
		})
	}
}

// centuryAmbiguity documents the two-digit-year policy: only the last two
// digits of an extracted year are comparable, and 29-02 is decided by the
// 20YY policy, never presented as identity evidence.
func TestValidateNIKYearPolicyIsDocumented(t *testing.T) {
	details, warnings := ValidateNIK("1101012902000001")
	if len(warnings) != 0 {
		t.Fatalf("YY=00 leap day: warnings = %v, want none", warnings)
	}
	if details.BirthDate.Year() != 2000 {
		t.Errorf("YY=00 must read as year 2000 under the 20YY policy, got %d", details.BirthDate.Year())
	}
}

// TestValidateNIKBothCenturies pins the resolved owner decision
// (docs/OPEN-DECISIONS.md item 9, 2026-12-10): a NIK year YY accepts both
// century readings, 19YY and 20YY. Month/day checks are century-independent;
// 29 Feb is valid when either reading is a leap year. The consistency check
// emits NIK_DOB_MISMATCH only when day, month, or the year matches neither
// 19YY nor 20YY. Field values are never altered.
func TestValidateNIKBothCenturies(t *testing.T) {
	t.Run("year 85 with printed 1985 no warning", func(t *testing.T) {
		fields := fieldsFor("1101010112850001", "01-12-1985", "LAKI-LAKI")
		if warnings := AddNIKConsistencyWarnings(fields); len(warnings) != 0 {
			t.Fatalf("got %v, want none", warnings)
		}
	})
	t.Run("year 05 with printed 2005 no warning", func(t *testing.T) {
		fields := fieldsFor("1101010112050001", "01-12-2005", "LAKI-LAKI")
		if warnings := AddNIKConsistencyWarnings(fields); len(warnings) != 0 {
			t.Fatalf("got %v, want none", warnings)
		}
	})
	t.Run("year 85 with printed 1986 mismatch", func(t *testing.T) {
		fields := fieldsFor("1101010112850001", "01-12-1986", "LAKI-LAKI")
		warnings := AddNIKConsistencyWarnings(fields)
		if len(warnings) != 1 || warnings[0].Code != ktp.WarningNIKDOB {
			t.Fatalf("got %v, want one NIK_DOB_MISMATCH", warnings)
		}
	})
	t.Run("year 85 with printed 1885 mismatch", func(t *testing.T) {
		// Matches neither 19YY (1985) nor 20YY (2085).
		fields := fieldsFor("1101010112850001", "01-12-1885", "LAKI-LAKI")
		warnings := AddNIKConsistencyWarnings(fields)
		if len(warnings) != 1 || warnings[0].Code != ktp.WarningNIKDOB {
			t.Fatalf("got %v, want one NIK_DOB_MISMATCH", warnings)
		}
	})
	t.Run("29-02 YY=00 valid", func(t *testing.T) {
		if _, warnings := ValidateNIK("1101012902000001"); len(warnings) != 0 {
			t.Fatalf("got %v, want none (2000 is a leap year)", warnings)
		}
	})
	t.Run("29-02 YY=99 invalid in both 1999 and 2099", func(t *testing.T) {
		_, warnings := ValidateNIK("1101012902990001")
		if len(warnings) != 1 || warnings[0].Code != ktp.WarningNIKBirthdateInvalid {
			t.Fatalf("got %v, want one NIK_BIRTHDATE_INVALID", warnings)
		}
	})
	t.Run("29-02 YY=04 valid in both 1904 and 2004", func(t *testing.T) {
		if _, warnings := ValidateNIK("1101012902040001"); len(warnings) != 0 {
			t.Fatalf("got %v, want none", warnings)
		}
	})
	t.Run("birth date canonical year stays 20YY", func(t *testing.T) {
		details, warnings := ValidateNIK("1101010112850001")
		if len(warnings) != 0 {
			t.Fatalf("got %v, want none", warnings)
		}
		if details.BirthDate.Year() != 2085 {
			t.Errorf("BirthDate.Year() = %d, want 2085 (canonical structural value)", details.BirthDate.Year())
		}
	})
}

// ptr returns a pointer to s.
func ptr(s string) *string { return &s }

// nikField, dobField and genderField build a fields map in the shape the
// parser produces. Values are the normalized values, raw text preserved.
func fieldsFor(nik, dob, gender string) map[ktp.FieldName]ktp.FieldResult {
	fields := make(map[ktp.FieldName]ktp.FieldResult, 3)
	if nik != "" {
		fields[ktp.FieldNIK] = ktp.FieldResult{Value: ptr(nik), Raw: ptr(nik), Status: ktp.StatusOK}
	}
	if dob != "" {
		fields[ktp.FieldTanggalLahir] = ktp.FieldResult{Value: ptr(dob), Raw: ptr(dob), Status: ktp.StatusOK}
	}
	if gender != "" {
		fields[ktp.FieldJenisKelamin] = ktp.FieldResult{Value: ptr(gender), Raw: ptr(gender), Status: ktp.StatusOK}
	}
	return fields
}

func TestAddNIKConsistencyWarningsNoMismatch(t *testing.T) {
	fields := fieldsFor("1101010101010001", "01-01-2001", "LAKI-LAKI")
	warnings := AddNIKConsistencyWarnings(fields)
	if len(warnings) != 0 {
		t.Fatalf("got %d warnings, want none: %v", len(warnings), warnings)
	}
	if got := len(fields[ktp.FieldNIK].Warnings); got != 0 {
		t.Errorf("nik warnings = %d, want 0", got)
	}
}

func TestAddNIKConsistencyWarningsMatch(t *testing.T) {
	cases := []struct{ name, dob, gender string }{
		{"female", "01-01-2001", "PEREMPUAN"},
		{"female lowercase", "01-01-2001", "perempuan"},
		{"male", "31-12-1999", "LAKI-LAKI"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nik := "1101010101010001"
			if tc.dob == "31-12-1999" {
				nik = "1101013112990001"
			}
			if tc.gender == "PEREMPUAN" || tc.gender == "perempuan" {
				nik = "1101014101010001"
			}
			warnings := AddNIKConsistencyWarnings(fieldsFor(nik, tc.dob, tc.gender))
			if len(warnings) != 0 {
				t.Fatalf("got %d warnings, want none: %v", len(warnings), warnings)
			}
		})
	}
}

func TestAddNIKConsistencyWarningsMismatch(t *testing.T) {
	t.Run("dob mismatch", func(t *testing.T) {
		fields := fieldsFor("1101010101010001", "02-01-2001", "LAKI-LAKI")
		warnings := AddNIKConsistencyWarnings(fields)
		if len(warnings) != 1 {
			t.Fatalf("got %d warnings, want 1: %v", len(warnings), warnings)
		}
		if warnings[0].Code != ktp.WarningNIKDOB {
			t.Errorf("Code = %q, want %q", warnings[0].Code, ktp.WarningNIKDOB)
		}
		if warnings[0].Field != ktp.FieldTanggalLahir {
			t.Errorf("Field = %q, want %q", warnings[0].Field, ktp.FieldTanggalLahir)
		}
		if got := len(fields[ktp.FieldTanggalLahir].Warnings); got != 1 {
			t.Errorf("tanggalLahir warnings = %d, want 1 (appended)", got)
		}
	})
	t.Run("gender mismatch", func(t *testing.T) {
		fields := fieldsFor("1101014101010001", "01-01-2001", "LAKI-LAKI")
		warnings := AddNIKConsistencyWarnings(fields)
		if len(warnings) != 1 {
			t.Fatalf("got %d warnings, want 1: %v", len(warnings), warnings)
		}
		if warnings[0].Code != ktp.WarningNIKGender {
			t.Errorf("Code = %q, want %q", warnings[0].Code, ktp.WarningNIKGender)
		}
		if warnings[0].Field != ktp.FieldJenisKelamin {
			t.Errorf("Field = %q, want %q", warnings[0].Field, ktp.FieldJenisKelamin)
		}
		if got := len(fields[ktp.FieldJenisKelamin].Warnings); got != 1 {
			t.Errorf("jenisKelamin warnings = %d, want 1 (appended)", got)
		}
	})
	t.Run("both", func(t *testing.T) {
		fields := fieldsFor("1101014101010001", "02-01-2001", "LAKI-LAKI")
		warnings := AddNIKConsistencyWarnings(fields)
		if len(warnings) != 2 {
			t.Fatalf("got %d warnings, want 2: %v", len(warnings), warnings)
		}
	})
}

func TestAddNIKConsistencyWarningsNoWarning(t *testing.T) {
	cases := []struct{ name, nik, dob, gender string }{
		{"missing nik", "", "01-01-2001", "LAKI-LAKI"},
		{"invalid nik", "110101010101001", "01-01-2001", "LAKI-LAKI"},
		{"unknown region nik", "9999990101010001", "01-01-2001", "LAKI-LAKI"},
		{"no dob", "1101010101010001", "", "LAKI-LAKI"},
		{"no gender", "1101010101010001", "01-01-2001", ""},
		{"unparseable dob", "1101010101010001", "1 Januari 2001", "LAKI-LAKI"},
		{"unparseable dob format", "1101010101010001", "2001-01-01", "LAKI-LAKI"},
		{"unknown gender value", "1101010101010001", "01-01-2001", "WANITA"},
		{"space gender male nik", "1101010101010001", "01-01-2001", "LAKI LAKI"},
		{"century-ambiguous year match", "1101010101010001", "01-01-1901", "LAKI-LAKI"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			warnings := AddNIKConsistencyWarnings(fieldsFor(tc.nik, tc.dob, tc.gender))
			if len(warnings) != 0 {
				t.Fatalf("got %d warnings, want none: %v", len(warnings), warnings)
			}
		})
	}
}

func TestAddNIKConsistencyWarningsSpaceGender(t *testing.T) {
	t.Run("male NIK no warning", func(t *testing.T) {
		warnings := AddNIKConsistencyWarnings(fieldsFor("1101010101010001", "01-01-2001", "LAKI LAKI"))
		if len(warnings) != 0 {
			t.Fatalf("got %d warnings, want none: %v", len(warnings), warnings)
		}
	})
	t.Run("female NIK mismatch", func(t *testing.T) {
		fields := fieldsFor("1101014101010001", "01-01-2001", "LAKI LAKI")
		warnings := AddNIKConsistencyWarnings(fields)
		if len(warnings) != 1 || warnings[0].Code != ktp.WarningNIKGender {
			t.Fatalf("got %v, want one NIK_GENDER_MISMATCH", warnings)
		}
	})
}

func TestAddNIKConsistencyWarningsPreservesFields(t *testing.T) {
	nikValue, nikRaw := "1101010101010001", " 1101010101010001"
	dobValue, dobRaw := "02-01-2001", "02-01-2001"
	genderValue, genderRaw := "LAKI-LAKI", "LAKI-LAKI"
	alamatValue := "JL. SYNTHETIC NO. 1"
	fields := map[ktp.FieldName]ktp.FieldResult{
		ktp.FieldNIK:          {Value: &nikValue, Raw: &nikRaw, Status: ktp.StatusOK},
		ktp.FieldTanggalLahir: {Value: &dobValue, Raw: &dobRaw, Status: ktp.StatusOK},
		ktp.FieldJenisKelamin: {Value: &genderValue, Raw: &genderRaw, Status: ktp.StatusOK},
		ktp.FieldAlamat:       {Value: &alamatValue, Raw: &alamatValue, Status: ktp.StatusOK},
	}
	warnings := AddNIKConsistencyWarnings(fields)
	if len(warnings) != 1 || warnings[0].Code != ktp.WarningNIKDOB {
		t.Fatalf("got %v, want one NIK_DOB_MISMATCH", warnings)
	}

	dob := fields[ktp.FieldTanggalLahir]
	if dob.Value != &dobValue || *dob.Value != "02-01-2001" || *dob.Raw != "02-01-2001" {
		t.Errorf("tanggalLahir value/raw changed: %+v", dob)
	}
	if dob.Status != ktp.StatusOK {
		t.Errorf("tanggalLahir status = %q, want ok", dob.Status)
	}
	nik := fields[ktp.FieldNIK]
	if *nik.Value != "1101010101010001" || *nik.Raw != " 1101010101010001" || nik.Status != ktp.StatusOK {
		t.Errorf("nik changed: %+v", nik)
	}
	if len(nik.Warnings) != 0 {
		t.Errorf("nik got %d warnings, want 0", len(nik.Warnings))
	}
	if got := *fields[ktp.FieldJenisKelamin].Value; got != "LAKI-LAKI" {
		t.Errorf("jenisKelamin value = %q, want unchanged", got)
	}
	if got := *fields[ktp.FieldAlamat].Value; got != alamatValue || len(fields[ktp.FieldAlamat].Warnings) != 0 {
		t.Errorf("unrelated field alamat changed: %+v", fields[ktp.FieldAlamat])
	}
}

func TestAddNIKConsistencyWarningsAppendsToExistingWarnings(t *testing.T) {
	fields := fieldsFor("1101010101010001", "02-01-2001", "LAKI-LAKI")
	existing := ktp.Warning{Code: ktp.WarningFieldLowConfidence, Message: "synthetic"}
	fr := fields[ktp.FieldTanggalLahir]
	fr.Warnings = []ktp.Warning{existing}
	fields[ktp.FieldTanggalLahir] = fr

	warnings := AddNIKConsistencyWarnings(fields)
	if len(warnings) != 1 || warnings[0].Code != ktp.WarningNIKDOB {
		t.Fatalf("got %v, want one NIK_DOB_MISMATCH", warnings)
	}
	got := fields[ktp.FieldTanggalLahir].Warnings
	if len(got) != 2 || got[0] != existing || got[1].Code != ktp.WarningNIKDOB {
		t.Errorf("warnings = %+v, want existing warning kept and NIK_DOB_MISMATCH appended", got)
	}
}

func TestAddNIKConsistencyWarningsEmptyMap(t *testing.T) {
	warnings := AddNIKConsistencyWarnings(map[ktp.FieldName]ktp.FieldResult{})
	if len(warnings) != 0 {
		t.Fatalf("got %d warnings, want none", len(warnings))
	}
}
