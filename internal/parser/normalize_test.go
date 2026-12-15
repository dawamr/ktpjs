package parser

import (
	"strings"
	"testing"

	"ktp-ocr/pkg/ktp"
)

// All test values in this file are synthetic strings. No real identity data.

func TestNormalizeFieldRawPreservation(t *testing.T) {
	inputs := []string{
		"  Budi Santoso  ",
		"\tBudi\tSantoso\t",
		"\n  Budi Santoso \n",
		"Budi  Santoso",
		"Budi Santoso",
		"",
		"   ",
		"Ni Putu Ari",
		"Jl. Kenanga No. 10, RT 003/RW 004",
		"LAKI-LAKI",
		"laki2",
	}
	for _, field := range ktp.AllFields {
		for _, raw := range inputs {
			got := NormalizeField(field, raw)
			if got.Raw != raw {
				t.Errorf("%s: Raw = %q, want verbatim %q", field, got.Raw, raw)
			}
		}
	}
}

func TestNormalizeFieldTrim(t *testing.T) {
	tests := []struct {
		field ktp.FieldName
		raw   string
		want  string
	}{
		{ktp.FieldNIK, "  3273010101800001  ", "3273010101800001"},
		{ktp.FieldNama, "\tBudi Santoso\n", "BUDI SANTOSO"},
		{ktp.FieldAlamat, "  Jl. Kenanga No. 10  ", "JL. KENANGA NO. 10"},
		{ktp.FieldTempatLahir, " Jakarta ", "JAKARTA"},
	}
	for _, tc := range tests {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.want {
			t.Errorf("%s: Value = %q, want %q", tc.field, got.Value, tc.want)
		}
		if !got.Changed {
			t.Errorf("%s: Changed = false, want true for %q", tc.field, tc.raw)
		}
	}
}

func TestNormalizeFieldIdempotent(t *testing.T) {
	inputs := map[ktp.FieldName][]string{
		ktp.FieldNIK:              {"  3273010101800001 ", "3273010101800001"},
		ktp.FieldNama:             {"  Budi   Santoso ", "Budi Santoso"},
		ktp.FieldTanggalLahir:     {" 12/05/1990 ", "12-05-1990", "1-5-1990"},
		ktp.FieldRtRw:             {" 003 / 004 ", "003/004", "3/4"},
		ktp.FieldJenisKelamin:     {"  LAKI-LAKI  ", "laki laki"},
		ktp.FieldAgama:            {" islam ", "ISLAM"},
		ktp.FieldStatusPerkawinan: {" Belum Kawin ", "BELUM KAWIN"},
		ktp.FieldKewarganegaraan:  {" wni ", "WNI"},
		ktp.FieldBerlakuHingga:    {" Seumur Hidup ", "SEUMUR HIDUP"},
		ktp.FieldAlamat:           {" Jl.   Kenanga  No. 10 ", "Jl. Kenanga No. 10"},
	}
	for field, raws := range inputs {
		for _, raw := range raws {
			first := NormalizeField(field, raw)
			second := NormalizeField(field, first.Value)
			if second.Value != first.Value {
				t.Errorf("%s: not idempotent: %q -> %q -> %q", field, raw, first.Value, second.Value)
			}
		}
	}
}

func TestNormalizeFieldWhitespaceCollapse(t *testing.T) {
	tests := []struct {
		field ktp.FieldName
		raw   string
		want  string
	}{
		{ktp.FieldNama, "Budi   \t Santoso", "BUDI SANTOSO"},
		{ktp.FieldAlamat, "Jl.  Kenanga   No.  10", "JL. KENANGA NO. 10"},
		{ktp.FieldTempatLahir, "Jakarta\t\tSelatan", "JAKARTA SELATAN"}, // spaced multi-word name: fixed point
		{ktp.FieldPekerjaan, "Karyawan   Swasta", "KARYAWAN SWASTA"},
		{ktp.FieldKelurahan, "  Sukamaju   ", "SUKAMAJU"},
		{ktp.FieldKecamatan, "Cibinong\t", "CIBINONG"},
	}
	for _, tc := range tests {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.want {
			t.Errorf("%s: Value = %q, want %q", tc.field, got.Value, tc.want)
		}
	}
}

func TestNormalizeFieldPunctuationPreserved(t *testing.T) {
	// Internal punctuation is never touched for free-text fields.
	inputs := []string{
		"Jl. Kenanga No. 10, RT 003/RW 004",
		"Budi, Santoso.",
		"Sukamaju (RT 003)",
	}
	for _, field := range []ktp.FieldName{ktp.FieldAlamat, ktp.FieldNama, ktp.FieldKelurahan, ktp.FieldPekerjaan} {
		for _, raw := range inputs {
			got := NormalizeField(field, raw)
			want := strings.ToUpper(strings.Join(strings.Fields(raw), " "))
			if got.Value != want {
				t.Errorf("%s: Value = %q, want %q (punctuation must be preserved)", field, got.Value, want)
			}
		}
	}
}

func TestNormalizeFieldUnicodeWhitespace(t *testing.T) {
	// Outer unicode whitespace is trimmed; non-breaking space is whitespace.
	got := NormalizeField(ktp.FieldNama, " Budi Santoso ")
	if got.Value != "BUDI SANTOSO" {
		t.Errorf("Value = %q, want %q (trim unicode whitespace)", got.Value, "BUDI SANTOSO")
	}
	// Interior unicode whitespace is not collapsed to a plain space by the
	// horizontal-whitespace policy; only space/tab runs collapse.
	got2 := NormalizeField(ktp.FieldNama, "Budi Santoso")
	if got2.Value != "BUDI\u00a0SANTOSO" {
		t.Errorf("Value = %q, want interior non-breaking space preserved", got2.Value)
	}
}

func TestNormalizeFieldDate(t *testing.T) {
	tests := []struct {
		field ktp.FieldName
		raw   string
		want  string
	}{
		{ktp.FieldTanggalLahir, "12/05/1990", "12-05-1990"},
		{ktp.FieldTanggalLahir, "12-05-1990", "12-05-1990"},
		{ktp.FieldTanggalLahir, "12.05.1990", "12-05-1990"},
		{ktp.FieldTanggalLahir, "12 05 1990", "12-05-1990"},
		{ktp.FieldTanggalLahir, "1-5-1990", "01-05-1990"},
		{ktp.FieldTanggalLahir, " 29/02/2000 ", "29-02-2000"},
		{ktp.FieldTanggalLahir, "12/05/90", "12/05/90"},               // two-digit year: ambiguous, unchanged
		{ktp.FieldTanggalLahir, "1990-05-12", "1990-05-12"},           // ISO: not an Indonesian printed format, unchanged
		{ktp.FieldTanggalLahir, "12/5/1990 extra", "12/5/1990 extra"}, // extra text: ambiguous, unchanged
		{ktp.FieldTanggalLahir, "12-05/1990", "12-05/1990"},           // mixed separators: unchanged
		{ktp.FieldBerlakuHingga, "21/05/2027", "21-05-2027"},
		{ktp.FieldBerlakuHingga, "SEUMUR HIDUP", "SEUMUR HIDUP"},
		{ktp.FieldBerlakuHingga, "seumur hidup", "SEUMUR HIDUP"},
		{ktp.FieldBerlakuHingga, "  Seumur  Hidup  ", "SEUMUR HIDUP"},
	}
	for _, tc := range tests {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.want {
			t.Errorf("%s: Value = %q, want %q", tc.field, got.Value, tc.want)
		}
	}
}

func TestNormalizeFieldFreeTextUppercase(t *testing.T) {
	// Free-text fields are uppercased to match the printed KTP vocabulary.
	for _, tc := range []struct {
		field ktp.FieldName
		raw   string
		want  string
	}{
		{ktp.FieldNama, "budi santoso", "BUDI SANTOSO"},
		{ktp.FieldNama, "bUdI sAnToSo", "BUDI SANTOSO"},
		{ktp.FieldTempatLahir, "Jakarta Selatan", "JAKARTA SELATAN"},
		{ktp.FieldPekerjaan, "Karyawan Swasta", "KARYAWAN SWASTA"},
		{ktp.FieldKelurahan, "Sukamaju", "SUKAMAJU"},
		{ktp.FieldKecamatan, "Cibinong", "CIBINONG"},
		{ktp.FieldAlamat, "Jl. Kenanga No. 10", "JL. KENANGA NO. 10"}, // punctuation kept
	} {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.want {
			t.Errorf("%s: Value = %q, want %q", tc.field, got.Value, tc.want)
		}
	}
}

func TestNormalizeFieldRtRw(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"003/004", "003/004"},
		{"003 - 004", "003/004"},
		{"003.004", "003/004"},
		{"3 / 4", "003/004"}, // zero-padded to the printed 3-digit width
		{"05/013", "005/013"},
		{"  007/008  ", "007/008"},
		{"003/004/005", "003/004/005"},     // ambiguous: unchanged
		{"003", "003"},                     // missing group: unchanged
		{"RT 003/RW 004", "RT 003/RW 004"}, // labels: unchanged
		{"003a/004", "003a/004"},           // non-digit: unchanged
	}
	for _, tc := range tests {
		got := NormalizeField(ktp.FieldRtRw, tc.raw)
		if got.Value != tc.want {
			t.Errorf("rtRw: Value = %q, want %q", got.Value, tc.want)
		}
	}
}

func TestNormalizeFieldVocabularyAliases(t *testing.T) {
	tests := []struct {
		field ktp.FieldName
		raw   string
		want  string
	}{
		{ktp.FieldJenisKelamin, "LAKI-LAKI", "LAKI-LAKI"},
		{ktp.FieldJenisKelamin, "laki-laki", "LAKI-LAKI"},
		{ktp.FieldJenisKelamin, "laki laki", "LAKI-LAKI"},
		{ktp.FieldJenisKelamin, "LAKILAKI", "LAKI-LAKI"}, // space dropped by OCR
		{ktp.FieldJenisKelamin, "  Perempuan  ", "PEREMPUAN"},
		{ktp.FieldJenisKelamin, "PEREMPUAN", "PEREMPUAN"},
		{ktp.FieldJenisKelamin, "laki2", "laki2"}, // OCR-confusion form: never converted
		{ktp.FieldJenisKelamin, "pria", "pria"},   // not a KTP alias: unchanged
		{ktp.FieldAgama, "islam", "ISLAM"},
		{ktp.FieldAgama, "ISLAM", "ISLAM"},
		{ktp.FieldAgama, "kristen", "KRISTEN"},
		{ktp.FieldAgama, "katolik", "KATOLIK"},
		{ktp.FieldAgama, "hindu", "HINDU"},
		{ktp.FieldAgama, "budha", "BUDHA"},
		{ktp.FieldAgama, "konghucu", "KONGHUCU"},
		{ktp.FieldAgama, "kristen katolik", "kristen katolik"}, // ambiguous: unchanged
		{ktp.FieldAgama, "budhis", "budhis"},                   // typo: never converted
		{ktp.FieldStatusPerkawinan, "BELUM KAWIN", "BELUM KAWIN"},
		{ktp.FieldStatusPerkawinan, "belum kawin", "BELUM KAWIN"},
		{ktp.FieldStatusPerkawinan, "Kawin", "KAWIN"},
		{ktp.FieldStatusPerkawinan, "BELUMKAWIN", "BELUM KAWIN"}, // space dropped by OCR
		{ktp.FieldStatusPerkawinan, "ceraihidup", "CERAI HIDUP"},
		{ktp.FieldStatusPerkawinan, "ceraimati", "CERAI MATI"},
		{ktp.FieldStatusPerkawinan, "CERAI HIDUP", "CERAI HIDUP"},
		{ktp.FieldStatusPerkawinan, "cerai mati", "CERAI MATI"},
		{ktp.FieldStatusPerkawinan, "belum menikah", "BELUM KAWIN"}, // printed variant, snapped to the KTP vocabulary
		{ktp.FieldBerlakuHingga, "SEUMURHIDUP", "SEUMUR HIDUP"},     // space dropped by OCR
		{ktp.FieldKewarganegaraan, "wni", "WNI"},
		{ktp.FieldKewarganegaraan, "WNA", "WNA"},
		{ktp.FieldKewarganegaraan, "Indonesia", "Indonesia"}, // not an alias: unchanged
	}
	for _, tc := range tests {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.want {
			t.Errorf("%s: Value = %q, want %q", tc.field, got.Value, tc.want)
		}
	}
}

func TestNormalizeFieldUnknownValuePreserved(t *testing.T) {
	// Ambiguous or unknown text keeps its (trimmed) value and reports Changed
	// only for the whitespace change, never a silent rewrite.
	for _, tc := range []struct {
		field   ktp.FieldName
		raw     string
		want    string
		changed bool
	}{
		{ktp.FieldJenisKelamin, "  laki2  ", "laki2", true}, // only trim changed
		{ktp.FieldAgama, "  Kristen?  ", "Kristen?", true},
		{ktp.FieldStatusPerkawinan, "janda", "janda", false},
		{ktp.FieldTanggalLahir, "12/05/90", "12/05/90", false},
	} {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.want {
			t.Errorf("%s: Value = %q, want %q", tc.field, got.Value, tc.want)
		}
		if got.Changed != tc.changed {
			t.Errorf("%s: Changed = %v, want %v for %q", tc.field, got.Changed, tc.changed, tc.raw)
		}
	}
}

func TestNormalizeFieldNoChange(t *testing.T) {
	// Clean input: value unchanged, Changed false, Raw untouched.
	for _, tc := range []struct {
		field ktp.FieldName
		raw   string
	}{
		{ktp.FieldNIK, "3273010101800001"},
		{ktp.FieldNama, "BUDI SANTOSO"},
		{ktp.FieldTanggalLahir, "12-05-1990"},
		{ktp.FieldRtRw, "003/004"},
		{ktp.FieldJenisKelamin, "LAKI-LAKI"},
		{ktp.FieldAgama, "ISLAM"},
		{ktp.FieldAlamat, "JL. KENANGA NO. 10"},
		{ktp.FieldKewarganegaraan, "WNI"},
	} {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.raw {
			t.Errorf("%s: Value = %q, want %q", tc.field, got.Value, tc.raw)
		}
		if got.Changed {
			t.Errorf("%s: Changed = true, want false for clean input", tc.field)
		}
	}
}

func TestNormalizeFieldEmpty(t *testing.T) {
	for _, field := range ktp.AllFields {
		got := NormalizeField(field, "")
		if got.Value != "" || got.Raw != "" {
			t.Errorf("%s: empty input changed: %+v", field, got)
		}
		if got.Changed {
			t.Errorf("%s: Changed = true for empty input", field)
		}
	}
}

func TestNormalizeFieldAliasMatchIsCaseAndSpacingInsensitive(t *testing.T) {
	tests := []struct {
		field ktp.FieldName
		raw   string
		want  string
	}{
		{ktp.FieldJenisKelamin, "LaKi-LaKi", "LAKI-LAKI"},
		{ktp.FieldJenisKelamin, "laki   laki", "LAKI-LAKI"},
		{ktp.FieldStatusPerkawinan, "  cErAi  hIdUp ", "CERAI HIDUP"},
		{ktp.FieldAgama, "KONG HUCU", "KONGHUCU"},
	}
	for _, tc := range tests {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.want {
			t.Errorf("%s: Value = %q, want %q", tc.field, got.Value, tc.want)
		}
	}
}

func TestNormalizeFieldUnknownField(t *testing.T) {
	// A field name outside AllFields falls back to the generic policy:
	// trim and collapse horizontal whitespace.
	got := NormalizeField(ktp.FieldName("tidakAda"), "  Budi   Santoso  ")
	if got.Value != "Budi Santoso" {
		t.Errorf("Value = %q, want %q", got.Value, "Budi Santoso")
	}

	if got.Raw != "  Budi   Santoso  " {
		t.Errorf("Raw = %q, want verbatim", got.Raw)
	}
}

func TestNormalizeFieldNoTitleCasing(t *testing.T) {
	// Free-text values are uppercased (the printed KTP style), not title-cased.
	for _, raw := range []string{"budi santoso", "BUDI SANTOSO", "bUdI sAnToSo"} {
		got := NormalizeField(ktp.FieldNama, raw)
		if got.Value != "BUDI SANTOSO" {
			t.Errorf("Value = %q, want uppercase \"BUDI SANTOSO\"", got.Value)
		}
	}
}
