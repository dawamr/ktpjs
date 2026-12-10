// End-to-end integration: synthetic recognized text lines through the parser,
// then structural NIK validation. Uses only the fully synthetic fixtures in
// tests/fixtures/phase2 (see that directory's README); no OCR, no images, no
// real identity data. Proves the Phase 2 composition semantics: independent
// field outcomes, raw preservation, warning placement, and no document-level
// failure from an invalid NIK.
package validation_test

import (
	"os"
	"strings"
	"testing"

	"ktp-ocr/internal/parser"
	"ktp-ocr/internal/validation"
	"ktp-ocr/pkg/ktp"
)

// loadFixture reads a synthetic fixture file into parser text lines,
// skipping blank lines and # comment lines (the fixtures' SYNTHETIC
// metadata).
func loadFixture(t *testing.T, name string) []parser.TextLine {
	t.Helper()
	data, err := os.ReadFile("../../tests/fixtures/phase2/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var lines []parser.TextLine
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, parser.TextLine{Text: line})
	}
	return lines
}

// parseFixture runs the parser over one synthetic fixture.
func parseFixture(t *testing.T, name string) ktp.Result {
	t.Helper()
	return parser.ParseLines(loadFixture(t, name))
}

// applyStructuralNIK is the composition the Phase 3 pipeline will own: a
// structurally invalid NIK maps its warnings onto the NIK field with status
// invalid, keeping Value, Raw and every other field untouched. It lives in
// the test because no production orchestration exists in Phase 2.
func applyStructuralNIK(res ktp.Result) (applied []ktp.Warning) {
	nik, ok := res.Fields[ktp.FieldNIK]
	if !ok || nik.Value == nil {
		return nil
	}
	_, warnings := validation.ValidateNIK(*nik.Value)
	if len(warnings) == 0 {
		return nil
	}
	nik.Status = ktp.StatusInvalid
	nik.Warnings = append(nik.Warnings, warnings...)
	res.Fields[ktp.FieldNIK] = nik
	return warnings
}

func TestIntegrationFullValidFixture(t *testing.T) {
	res := parseFixture(t, "full-valid.txt")

	if res.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("meta.status = %q, want partial", res.Meta.Status)
	}
	if res.Meta.ModelVersion != parser.ModelVersionParser {
		t.Errorf("meta.modelVersion = %q, want %q", res.Meta.ModelVersion, parser.ModelVersionParser)
	}
	if res.Meta.Verification != ktp.VerificationUnverified {
		t.Errorf("meta.verification = %q, want unverified", res.Meta.Verification)
	}

	for _, name := range ktp.AllFields {
		fr := res.Fields[name]
		if fr.Status != ktp.StatusOK {
			t.Errorf("%s: status = %q, want ok", name, fr.Status)
			continue
		}
		if fr.Value == nil || *fr.Value == "" {
			t.Errorf("%s: value is empty, want normalized text", name)
		}
		if fr.Raw == nil {
			t.Errorf("%s: raw is nil, want preserved text", name)
		}
		if len(fr.Warnings) != 0 {
			t.Errorf("%s: warnings = %v, want none", name, fr.Warnings)
		}
	}

	// Raw is preserved verbatim even where normalization changed the value.
	if got, want := *res.Fields[ktp.FieldNama].Raw, " BUDI SANTOSO"; got != want {
		t.Errorf("nama raw = %q, want %q", got, want)
	}
	if got, want := *res.Fields[ktp.FieldTanggalLahir].Raw, " 01-01-2001"; got != want {
		t.Errorf("tanggalLahir raw = %q, want %q", got, want)
	}

	nik := *res.Fields[ktp.FieldNIK].Value
	details, warnings := validation.ValidateNIK(nik)
	if len(warnings) != 0 {
		t.Fatalf("ValidateNIK(%q) warnings = %v, want none", nik, warnings)
	}
	if details.Gender != "LAKI-LAKI" {
		t.Errorf("gender = %q, want LAKI-LAKI", details.Gender)
	}
	if appended := validation.AddNIKConsistencyWarnings(res.Fields); len(appended) != 0 {
		t.Errorf("consistency warnings = %v, want none for a coherent document", appended)
	}
}

func TestIntegrationInvalidNIKRegionFixture(t *testing.T) {
	res := parseFixture(t, "invalid-nik-region.txt")

	applied := applyStructuralNIK(res)
	if len(applied) != 1 || applied[0].Code != ktp.WarningNIKRegionUnknown {
		t.Fatalf("applied warnings = %v, want exactly one %s", applied, ktp.WarningNIKRegionUnknown)
	}

	nik := res.Fields[ktp.FieldNIK]
	if nik.Status != ktp.StatusInvalid {
		t.Errorf("nik status = %q, want invalid", nik.Status)
	}
	if nik.Value == nil || *nik.Value != "9999990101010001" {
		t.Errorf("nik value = %v, want the invalid value kept, never altered", nik.Value)
	}
	if nik.Raw == nil || *nik.Raw != " 9999990101010001" {
		t.Errorf("nik raw = %v, want preserved verbatim", nik.Raw)
	}

	// A bad NIK never fails other fields or the document.
	for _, name := range []ktp.FieldName{
		ktp.FieldNama, ktp.FieldJenisKelamin, ktp.FieldAlamat, ktp.FieldKewarganegaraan,
	} {
		if res.Fields[name].Status != ktp.StatusOK {
			t.Errorf("%s: status = %q, want ok (field independence)", name, res.Fields[name].Status)
		}
	}
	if res.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("meta.status = %q, want partial (never failed)", res.Meta.Status)
	}
}

func TestIntegrationConflictingDOBFGenderFixture(t *testing.T) {
	res := parseFixture(t, "conflicting-dob-gender.txt")

	dobBefore := *res.Fields[ktp.FieldTanggalLahir].Value
	genderBefore := *res.Fields[ktp.FieldJenisKelamin].Value
	dobRawBefore := *res.Fields[ktp.FieldTanggalLahir].Raw

	appended := validation.AddNIKConsistencyWarnings(res.Fields)
	if len(appended) != 2 {
		t.Fatalf("appended warnings = %v, want exactly two", appended)
	}
	codes := map[string]bool{appended[0].Code: true, appended[1].Code: true}
	if !codes[ktp.WarningNIKDOB] || !codes[ktp.WarningNIKGender] {
		t.Errorf("codes = %v, want %s and %s", codes, ktp.WarningNIKDOB, ktp.WarningNIKGender)
	}
	if got := res.Fields[ktp.FieldTanggalLahir].Warnings; len(got) != 1 || got[0].Code != ktp.WarningNIKDOB {
		t.Errorf("tanggalLahir warnings = %v, want one %s", got, ktp.WarningNIKDOB)
	}
	if got := res.Fields[ktp.FieldJenisKelamin].Warnings; len(got) != 1 || got[0].Code != ktp.WarningNIKGender {
		t.Errorf("jenisKelamin warnings = %v, want one %s", got, ktp.WarningNIKGender)
	}

	// Warnings only: values, raw text and statuses are unchanged.
	if got := *res.Fields[ktp.FieldTanggalLahir].Value; got != dobBefore {
		t.Errorf("tanggalLahir value changed: %q -> %q", dobBefore, got)
	}
	if got := *res.Fields[ktp.FieldJenisKelamin].Value; got != genderBefore {
		t.Errorf("jenisKelamin value changed: %q -> %q", genderBefore, got)
	}
	if got := *res.Fields[ktp.FieldTanggalLahir].Raw; got != dobRawBefore {
		t.Errorf("tanggalLahir raw changed: %q -> %q", dobRawBefore, got)
	}
	if res.Fields[ktp.FieldTanggalLahir].Status != ktp.StatusOK ||
		res.Fields[ktp.FieldJenisKelamin].Status != ktp.StatusOK {
		t.Error("consistency warnings must not change field status")
	}

	// Unrelated fields stay untouched and the document does not fail.
	if res.Fields[ktp.FieldNama].Status != ktp.StatusOK {
		t.Errorf("nama status = %q, want ok", res.Fields[ktp.FieldNama].Status)
	}
	if res.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("meta.status = %q, want partial", res.Meta.Status)
	}
}

func TestIntegrationDuplicateNIKFixture(t *testing.T) {
	res := parseFixture(t, "duplicate-nik.txt")

	nik := res.Fields[ktp.FieldNIK]
	if nik.Status != ktp.StatusUnreadable {
		t.Errorf("nik status = %q, want unreadable for conflicting duplicates", nik.Status)
	}
	if nik.Value != nil {
		t.Errorf("nik value = %q, want nil (no guessed value)", *nik.Value)
	}
	if appended := validation.AddNIKConsistencyWarnings(res.Fields); len(appended) != 0 {
		t.Errorf("consistency warnings = %v, want none when the NIK is unreadable", appended)
	}
	if res.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("meta.status = %q, want partial", res.Meta.Status)
	}
}
