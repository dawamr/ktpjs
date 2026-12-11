package validation

import (
	"testing"

	"ktp-ocr/pkg/ktp"
)

// allMissingFields builds a full field map like the parser produces: every
// contract field present and missing.
func allMissingFields() map[ktp.FieldName]ktp.FieldResult {
	fields := make(map[ktp.FieldName]ktp.FieldResult, len(ktp.AllFields))
	for _, name := range ktp.AllFields {
		fields[name] = ktp.FieldResult{Status: ktp.StatusMissing, Warnings: []ktp.Warning{}}
	}
	return fields
}

func strPtr(s string) *string { return &s }

func findWarning(fr ktp.FieldResult, code string) *ktp.Warning {
	for i := range fr.Warnings {
		if fr.Warnings[i].Code == code {
			return &fr.Warnings[i]
		}
	}
	return nil
}

func TestRepairNumericFieldsNIKRepaired(t *testing.T) {
	fields := allMissingFields()
	fields[ktp.FieldNIK] = ktp.FieldResult{
		Value:    strPtr("3ZO1O1O1O1800OO1"),
		Raw:      strPtr("3ZO1O1O1O1800OO1"),
		Status:   ktp.StatusOK,
		Warnings: []ktp.Warning{},
	}

	appended := RepairNumericFields(fields)

	nik := fields[ktp.FieldNIK]
	if nik.Value == nil || *nik.Value != "3201010101800001" {
		t.Errorf("nik value = %v, want repaired 3201010101800001", nik.Value)
	}
	if nik.Status != ktp.StatusInvalid {
		t.Errorf("nik status = %q, want invalid (repaired)", nik.Status)
	}
	if nik.Raw == nil || *nik.Raw != "3ZO1O1O1O1800OO1" {
		t.Errorf("nik raw = %v, want preserved verbatim", nik.Raw)
	}
	w := findWarning(nik, ktp.WarningNIKRepaired)
	if w == nil {
		t.Fatalf("nik warnings = %v, want one %s", nik.Warnings, ktp.WarningNIKRepaired)
	}
	if w.Suggestion != "3ZO1O1O1O1800OO1" {
		t.Errorf("warning suggestion = %q, want the original text", w.Suggestion)
	}
	if len(appended) != 1 || appended[0].Code != ktp.WarningNIKRepaired {
		t.Errorf("appended = %v, want exactly the NIK_REPAIRED warning", appended)
	}
}

func TestRepairNumericFieldsValidNIKUntouched(t *testing.T) {
	fields := allMissingFields()
	fields[ktp.FieldNIK] = ktp.FieldResult{
		Value:    strPtr("3201010101800001"),
		Raw:      strPtr("3201010101800001"),
		Status:   ktp.StatusOK,
		Warnings: []ktp.Warning{},
	}

	appended := RepairNumericFields(fields)

	nik := fields[ktp.FieldNIK]
	if nik.Value == nil || *nik.Value != "3201010101800001" {
		t.Errorf("nik value changed: %v", nik.Value)
	}
	if nik.Status != ktp.StatusOK {
		t.Errorf("nik status = %q, want ok (structurally valid)", nik.Status)
	}
	if len(nik.Warnings) != 0 {
		t.Errorf("nik warnings = %v, want none", nik.Warnings)
	}
	if len(appended) != 0 {
		t.Errorf("appended = %v, want none", appended)
	}
}

func TestRepairNumericFieldsInvalidRegionKept(t *testing.T) {
	fields := allMissingFields()
	fields[ktp.FieldNIK] = ktp.FieldResult{
		Value:    strPtr("9999990101010001"),
		Raw:      strPtr("9999990101010001"),
		Status:   ktp.StatusOK,
		Warnings: []ktp.Warning{},
	}

	appended := RepairNumericFields(fields)

	nik := fields[ktp.FieldNIK]
	if nik.Value == nil || *nik.Value != "9999990101010001" {
		t.Errorf("nik value = %v, want kept (never altered)", nik.Value)
	}
	if nik.Status != ktp.StatusInvalid {
		t.Errorf("nik status = %q, want invalid", nik.Status)
	}
	if w := findWarning(nik, ktp.WarningNIKRegionUnknown); w == nil {
		t.Errorf("nik warnings = %v, want %s", nik.Warnings, ktp.WarningNIKRegionUnknown)
	}
	if len(appended) != 1 || appended[0].Code != ktp.WarningNIKRegionUnknown {
		t.Errorf("appended = %v, want the region warning", appended)
	}
}

func TestRepairNumericFieldsNoCandidateUnreadable(t *testing.T) {
	fields := allMissingFields()
	fields[ktp.FieldNIK] = ktp.FieldResult{
		Value:    strPtr("ABCD"),
		Raw:      strPtr("ABCD"),
		Status:   ktp.StatusOK,
		Warnings: []ktp.Warning{},
	}

	appended := RepairNumericFields(fields)

	nik := fields[ktp.FieldNIK]
	if nik.Value != nil {
		t.Errorf("nik value = %v, want nil (no guessed value)", nik.Value)
	}
	if nik.Status != ktp.StatusUnreadable {
		t.Errorf("nik status = %q, want unreadable (text present, no candidate)", nik.Status)
	}
	if nik.Raw == nil || *nik.Raw != "ABCD" {
		t.Errorf("nik raw = %v, want preserved", nik.Raw)
	}
	if len(appended) != 0 {
		t.Errorf("appended = %v, want none", appended)
	}
}

func TestRepairNumericFieldsDateRepaired(t *testing.T) {
	fields := allMissingFields()
	fields[ktp.FieldTanggalLahir] = ktp.FieldResult{
		Value:    strPtr("01-0I-199O"),
		Raw:      strPtr("01-0I-199O"),
		Status:   ktp.StatusOK,
		Warnings: []ktp.Warning{},
	}
	fields[ktp.FieldBerlakuHingga] = ktp.FieldResult{
		Value:    strPtr("SEUMUR HIDUP"),
		Raw:      strPtr("SEUMUR HIDUP"),
		Status:   ktp.StatusOK,
		Warnings: []ktp.Warning{},
	}

	appended := RepairNumericFields(fields)

	dob := fields[ktp.FieldTanggalLahir]
	if dob.Value == nil || *dob.Value != "01-01-1990" {
		t.Errorf("tanggalLahir value = %v, want cleaned 01-01-1990", dob.Value)
	}
	if dob.Status != ktp.StatusOK {
		t.Errorf("tanggalLahir status = %q, want ok", dob.Status)
	}
	if dob.Raw == nil || *dob.Raw != "01-0I-199O" {
		t.Errorf("tanggalLahir raw = %v, want preserved", dob.Raw)
	}
	bh := fields[ktp.FieldBerlakuHingga]
	if bh.Value == nil || *bh.Value != "SEUMUR HIDUP" {
		t.Errorf("berlakuHingga value = %v, want untouched free text", bh.Value)
	}
	if len(appended) != 0 {
		t.Errorf("appended = %v, want none for dates", appended)
	}
}

func TestRepairNumericFieldsValidDateUntouched(t *testing.T) {
	fields := allMissingFields()
	fields[ktp.FieldTanggalLahir] = ktp.FieldResult{
		Value:    strPtr("01-01-1990"),
		Raw:      strPtr("01-01-1990"),
		Status:   ktp.StatusOK,
		Warnings: []ktp.Warning{},
	}

	RepairNumericFields(fields)

	dob := fields[ktp.FieldTanggalLahir]
	if dob.Value == nil || *dob.Value != "01-01-1990" {
		t.Errorf("tanggalLahir value changed: %v", dob.Value)
	}
	if len(dob.Warnings) != 0 {
		t.Errorf("tanggalLahir warnings = %v, want none", dob.Warnings)
	}
}

func TestRepairNumericFieldsMissingAndUnreadableUntouched(t *testing.T) {
	fields := allMissingFields()

	appended := RepairNumericFields(fields)
	if len(appended) != 0 {
		t.Errorf("appended = %v, want none", appended)
	}
	if fields[ktp.FieldNIK].Status != ktp.StatusMissing {
		t.Errorf("nik status = %q, want missing", fields[ktp.FieldNIK].Status)
	}

	// Conflicting duplicates: unreadable, no value, no raw.
	fields[ktp.FieldNIK] = ktp.FieldResult{
		Status:   ktp.StatusUnreadable,
		Warnings: []ktp.Warning{},
	}
	appended = RepairNumericFields(fields)
	if len(appended) != 0 {
		t.Errorf("appended = %v, want none", appended)
	}
	if fields[ktp.FieldNIK].Status != ktp.StatusUnreadable {
		t.Errorf("nik status = %q, want unchanged unreadable", fields[ktp.FieldNIK].Status)
	}
}
