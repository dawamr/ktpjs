package validation

import (
	"testing"

	"ktp-ocr/pkg/ktp"
)

func TestRepairTempatTglSplitsMissing(t *testing.T) {
	fields := map[ktp.FieldName]ktp.FieldResult{
		ktp.FieldTempatLahir: {
			Value:    strPtr("KOTA BARU SEBERANG. 05-06-1975"),
			Status:   ktp.StatusOK,
			Raw:      strPtr("KOTA BARU SEBERANG. 05-06-1975"),
			Warnings: []ktp.Warning{},
		},
		ktp.FieldTanggalLahir: {Status: ktp.StatusMissing, Warnings: []ktp.Warning{}},
	}
	RepairNumericFields(fields)
	tl := fields[ktp.FieldTempatLahir]
	if tl.Value == nil || *tl.Value != "KOTA BARU SEBERANG" {
		t.Errorf("tempatLahir = %v, want KOTA BARU SEBERANG", tl.Value)
	}
	if tl.Status != ktp.StatusOK {
		t.Errorf("tempatLahir status = %v, want ok", tl.Status)
	}
	dl := fields[ktp.FieldTanggalLahir]
	if dl.Value == nil || *dl.Value != "05-06-1975" {
		t.Errorf("tanggalLahir = %v, want 05-06-1975", dl.Value)
	}
	if dl.Status != ktp.StatusOK {
		t.Errorf("tanggalLahir status = %v, want ok", dl.Status)
	}
}

func TestRepairTempatTglUnchangedWhenBothPresent(t *testing.T) {
	fields := map[ktp.FieldName]ktp.FieldResult{
		ktp.FieldTempatLahir:  {Value: strPtr("JAKARTA"), Status: ktp.StatusOK, Warnings: []ktp.Warning{}},
		ktp.FieldTanggalLahir: {Value: strPtr("11-12-1999"), Status: ktp.StatusOK, Warnings: []ktp.Warning{}},
	}
	RepairNumericFields(fields)
	if *fields[ktp.FieldTempatLahir].Value != "JAKARTA" {
		t.Errorf("tempatLahir changed: %v", fields[ktp.FieldTempatLahir].Value)
	}
	if *fields[ktp.FieldTanggalLahir].Value != "11-12-1999" {
		t.Errorf("tanggalLahir changed: %v", fields[ktp.FieldTanggalLahir].Value)
	}
}

func TestRepairTempatTglNoDate(t *testing.T) {
	// A trailing date-like token that is not a real calendar date stays part
	// of the place; no repair happens.
	fields := map[ktp.FieldName]ktp.FieldResult{
		ktp.FieldTempatLahir:  {Value: strPtr("KOTA BARU 31-02-1990"), Status: ktp.StatusOK, Warnings: []ktp.Warning{}},
		ktp.FieldTanggalLahir: {Status: ktp.StatusMissing, Warnings: []ktp.Warning{}},
	}
	RepairNumericFields(fields)
	if *fields[ktp.FieldTempatLahir].Value != "KOTA BARU 31-02-1990" {
		t.Errorf("tempatLahir changed: %v", fields[ktp.FieldTempatLahir].Value)
	}
	if fields[ktp.FieldTanggalLahir].Status != ktp.StatusMissing {
		t.Errorf("tanggalLahir status = %v, want missing", fields[ktp.FieldTanggalLahir].Status)
	}
}

func TestRepairTempatTglOkStatusRequired(t *testing.T) {
	// An unreadable or invalid place is never split: repair only trusts an
	// ok field.
	fields := map[ktp.FieldName]ktp.FieldResult{
		ktp.FieldTempatLahir:  {Value: strPtr("KOTA BARU SEBERANG 05-06-1975"), Status: ktp.StatusUnreadable, Warnings: []ktp.Warning{}},
		ktp.FieldTanggalLahir: {Status: ktp.StatusMissing, Warnings: []ktp.Warning{}},
	}
	RepairNumericFields(fields)
	if fields[ktp.FieldTanggalLahir].Status != ktp.StatusMissing {
		t.Errorf("tanggalLahir status = %v, want missing", fields[ktp.FieldTanggalLahir].Status)
	}
}
