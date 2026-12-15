// Tests for the text-lines-to-fields parser. All fixtures and NIK strings in
// this file are fully SYNTHETIC: they encode no real person and no real
// document. NIKs are fabricated structural test vectors marked SYNTHETIC.
package parser

import (
	"math"
	"os"
	"strings"
	"testing"

	"ktp-ocr/pkg/ktp"
)

func f64(v float64) *float64 { return &v }
func str(v string) *string   { return &v }

// syntheticLines is a fully synthetic recognized-line sample.
func syntheticLines() []TextLine {
	return []TextLine{
		{Text: "PROVINSI JAWA BARAT"},                                 // unknown line, ignored
		{Text: "NIK : 3273010105900001"},                              // SYNTHETIC NIK, structural test vector
		{Text: "Nama : SINTIA sintia"},                                // SYNTHETIC name
		{Text: "Tempat/Tgl Lahir : Bandung, 01-01-1990"},              // SYNTHETIC
		{Text: "Jenis Kelamin : Perempuan"},                           // SYNTHETIC
		{Text: "Alamat : JL. CITRA INDAH NO. 12"},                     // SYNTHETIC
		{Text: "RT/RW : 003/004"},                                     // SYNTHETIC
		{Text: "Kel/Desa : Cipacing"},                                 // SYNTHETIC
		{Text: "Kecamatan : Cimahi"},                                  // SYNTHETIC
		{Text: "Agama : Islam"},                                       // SYNTHETIC
		{Text: "Status Perkawinan : Belum Kawin"},                     // SYNTHETIC
		{Text: "Pekerjaan : Pelajar"},                                 // SYNTHETIC
		{Text: "Kewarganegaraan : WNI"},                               // SYNTHETIC
		{Text: "Berlaku Hingga : Seumur Hidup", Confidence: f64(0.9)}, // SYNTHETIC
	}
}

func TestParseLinesAllFields(t *testing.T) {
	r := ParseLines(syntheticLines())

	if len(r.Fields) != len(ktp.AllFields) {
		t.Fatalf("got %d fields, want %d", len(r.Fields), len(ktp.AllFields))
	}
	for _, name := range ktp.AllFields {
		if _, ok := r.Fields[name]; !ok {
			t.Fatalf("field %s missing from result", name)
		}
	}

	want := map[ktp.FieldName]string{
		ktp.FieldNIK:              "3273010105900001",
		ktp.FieldNama:             "SINTIA SINTIA",
		ktp.FieldTempatLahir:      "BANDUNG",
		ktp.FieldTanggalLahir:     "01-01-1990",
		ktp.FieldJenisKelamin:     "PEREMPUAN",
		ktp.FieldAlamat:           "JL. CITRA INDAH NO. 12",
		ktp.FieldRtRw:             "003/004",
		ktp.FieldKelurahan:        "CIPACING",
		ktp.FieldKecamatan:        "CIMAHI",
		ktp.FieldAgama:            "ISLAM",
		ktp.FieldStatusPerkawinan: "BELUM KAWIN",
		ktp.FieldPekerjaan:        "PELAJAR",
		ktp.FieldKewarganegaraan:  "WNI",
		ktp.FieldBerlakuHingga:    "SEUMUR HIDUP",
	}
	for name, wantValue := range want {
		fr := r.Fields[name]
		if fr.Status != ktp.StatusOK {
			t.Errorf("%s: status %q, want ok", name, fr.Status)
		}
		if fr.Value == nil || *fr.Value != wantValue {
			t.Errorf("%s: value %v, want %q", name, fr.Value, wantValue)
		}
	}
}

func TestParseLinesStatusAndMeta(t *testing.T) {
	r := ParseLines(syntheticLines())

	if r.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("meta.status %q, want partial", r.Meta.Status)
	}
	if r.Meta.ModelVersion != "none" {
		t.Errorf("meta.modelVersion %q, want none", r.Meta.ModelVersion)
	}
	if r.Meta.Verification != ktp.VerificationUnverified {
		t.Errorf("meta.verification %q, want unverified", r.Meta.Verification)
	}
	if len(r.Warnings) != 0 {
		t.Errorf("document warnings %v, want none", r.Warnings)
	}
}

func TestParseLinesUnknownLinesIgnored(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "PROVINSI JAWA BARAT"},
		{Text: "GOLONGAN DARAH : O"},
		{Text: "random noise without separator"},
		{Text: ""},
	})
	for _, name := range ktp.AllFields {
		if r.Fields[name].Status != ktp.StatusMissing {
			t.Errorf("%s: status %q, want missing", name, r.Fields[name].Status)
		}
		if r.Fields[name].Value != nil {
			t.Errorf("%s: value %v, want nil", name, r.Fields[name].Value)
		}
	}
}

func TestParseLinesEmptyLinesInput(t *testing.T) {
	r := ParseLines(nil)
	if r.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("meta.status %q, want partial", r.Meta.Status)
	}
	if len(r.Fields) != len(ktp.AllFields) {
		t.Errorf("fields %d, want %d", len(r.Fields), len(ktp.AllFields))
	}
}

func TestParseLinesEmptyLabeledValueUnreadable(t *testing.T) {
	r := ParseLines([]TextLine{{Text: "Nama :"}, {Text: "NIK :"}})
	for _, name := range []ktp.FieldName{ktp.FieldNama, ktp.FieldNIK} {
		fr := r.Fields[name]
		if fr.Status != ktp.StatusUnreadable {
			t.Errorf("%s: status %q, want unreadable", name, fr.Status)
		}
		if fr.Value != nil {
			t.Errorf("%s: value %v, want nil", name, fr.Value)
		}
	}
	// Other fields stay missing, not unreadable.
	if r.Fields[ktp.FieldAgama].Status != ktp.StatusMissing {
		t.Errorf("agama: status %q, want missing", r.Fields[ktp.FieldAgama].Status)
	}
}

func TestParseLinesWhitespaceOnlyValueUnreadable(t *testing.T) {
	r := ParseLines([]TextLine{{Text: "Nama :    "}})
	fr := r.Fields[ktp.FieldNama]
	if fr.Status != ktp.StatusUnreadable {
		t.Errorf("status %q, want unreadable", fr.Status)
	}
}

func TestParseLinesDuplicateSameValue(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "Nama : SINTIA"},
		{Text: "Nama : SINTIA"},
	})
	fr := r.Fields[ktp.FieldNama]
	if fr.Status != ktp.StatusOK {
		t.Errorf("status %q, want ok", fr.Status)
	}
	if fr.Value == nil || *fr.Value != "SINTIA" {
		t.Errorf("value %v, want SINTIA", fr.Value)
	}
}

func TestParseLinesDuplicateConflictingValueUnreadable(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "Nama : SINTIA"},
		{Text: "Nama : BUDI"},
	})
	fr := r.Fields[ktp.FieldNama]
	if fr.Status != ktp.StatusUnreadable {
		t.Errorf("status %q, want unreadable", fr.Status)
	}
	if fr.Value != nil {
		t.Errorf("value %v, want nil", fr.Value)
	}
	// Field independence: NIK untouched.
	if r.Fields[ktp.FieldNIK].Status != ktp.StatusMissing {
		t.Errorf("nik: status %q, want missing", r.Fields[ktp.FieldNIK].Status)
	}
}

func TestParseLinesDuplicateConflictAfterAccepted(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "NIK : 3273010105900001"},
		{Text: "NIK : 3273010105900002"},
		{Text: "Nama : SINTIA"}, // SYNTHETIC
	})
	if r.Fields[ktp.FieldNIK].Status != ktp.StatusUnreadable {
		t.Errorf("nik: status %q, want unreadable", r.Fields[ktp.FieldNIK].Status)
	}
	if r.Fields[ktp.FieldNama].Status != ktp.StatusOK {
		t.Errorf("nama: status %q, want ok", r.Fields[ktp.FieldNama].Status)
	}
}

func TestParseLinesConfidenceCopied(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "Nama : SINTIA", Confidence: f64(0)},
		{Text: "NIK : 3273010105900001", Confidence: f64(0.5)},
	})
	if c := r.Fields[ktp.FieldNama].Confidence; c == nil || *c != 0 {
		t.Errorf("nama confidence %v, want 0", c)
	}
	if c := r.Fields[ktp.FieldNIK].Confidence; c == nil || *c != 0.5 {
		t.Errorf("nik confidence %v, want 0.5", c)
	}
	if c := r.Fields[ktp.FieldNama].Confidence; c != nil && (math.IsNaN(*c) || math.IsInf(*c, 0)) {
		t.Errorf("non-finite confidence leaked: %v", *c)
	}
}

func TestParseLinesConfidenceOutOfRangeDropped(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "Nama : SINTIA", Confidence: f64(1.5)},
		{Text: "NIK : 3273010105900001", Confidence: f64(math.NaN())},
		{Text: "Agama : Islam", Confidence: f64(math.Inf(1))},
	})
	for _, name := range []ktp.FieldName{ktp.FieldNama, ktp.FieldNIK, ktp.FieldAgama} {
		if c := r.Fields[name].Confidence; c != nil {
			t.Errorf("%s: confidence %v, want nil for out-of-range score", name, *c)
		}
	}
}

func TestParseLinesRawPreserved(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "NIK : 3273010105900001"},
		{Text: "Jenis Kelamin : Perempuan  "},
		{Text: "Tempat/Tgl Lahir : Bandung, 1/1/90"},
	})
	if raw := r.Fields[ktp.FieldNIK].Raw; raw == nil || *raw != " 3273010105900001" {
		t.Errorf("nik raw %v", raw)
	}
	if raw := r.Fields[ktp.FieldJenisKelamin].Raw; raw == nil || *raw != " Perempuan  " {
		t.Errorf("jenisKelamin raw %v, want verbatim with leading and trailing spaces", raw)
	}
	if raw := r.Fields[ktp.FieldTanggalLahir].Raw; raw == nil || *raw != " 1/1/90" {
		t.Errorf("tanggalLahir raw %v, want verbatim", raw)
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "1/1/90" {
		t.Errorf("tanggalLahir value %v, want unchanged ambiguous input", v)
	}
}

func TestParseLinesLabelCaseAndSpacingInsensitive(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "nama  :  SINTIA"},
		{Text: "NAMA : SINTIA"},
		{Text: "  agama: islam"},
	})
	if r.Fields[ktp.FieldNama].Status != ktp.StatusOK {
		t.Errorf("nama: status %q, want ok", r.Fields[ktp.FieldNama].Status)
	}
	if v := r.Fields[ktp.FieldAgama].Value; v == nil || *v != "ISLAM" {
		t.Errorf("agama value %v, want ISLAM", v)
	}
}

func TestParseLinesNoSeparatorIsUnknown(t *testing.T) {
	r := ParseLines([]TextLine{{Text: "NIK 3273010105900001"}})
	if r.Fields[ktp.FieldNIK].Status != ktp.StatusMissing {
		t.Errorf("nik: status %q, want missing (no separator)", r.Fields[ktp.FieldNIK].Status)
	}
}

func TestParseLinesNeverFailed(t *testing.T) {
	inputs := [][]TextLine{
		nil,
		{{Text: ""}},
		{{Text: "Nama :"}, {Text: "NIK : xxx"}, {Text: "@@@@"}},
		syntheticLines(),
	}
	for i, in := range inputs {
		r := ParseLines(in)
		if r.Meta.Status == ktp.ProcessingFailed {
			t.Errorf("input %d: status failed", i)
		}
	}
}

func TestParseLinesFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/synthetic-ktp-lines.txt")
	if err != nil {
		t.Skipf("fixture absent: %v", err)
	}
	if !strings.Contains(string(data), "SYNTHETIC") {
		t.Fatalf("fixture must be marked SYNTHETIC")
	}
	var lines []TextLine
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimRight(l, "\r")
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		lines = append(lines, TextLine{Text: l})
	}
	r := ParseLines(lines)
	if r.Fields[ktp.FieldNIK].Status != ktp.StatusOK {
		t.Errorf("nik: status %q, want ok", r.Fields[ktp.FieldNIK].Status)
	}
	if v := r.Fields[ktp.FieldNIK].Value; v == nil || *v != "3273010105900001" {
		t.Errorf("nik value %v, want synthetic vector", v)
	}
	if v := r.Fields[ktp.FieldKewarganegaraan].Value; v == nil || *v != "WNI" {
		t.Errorf("kewarganegaraan value %v, want WNI", v)
	}
}

func TestParseLinesCombinedTempatTglSplit(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "Tempat/Tgl Lahir : Sukabumi, 17-08-1945"},
	})
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "SUKABUMI" {
		t.Errorf("tempatLahir %v, want Sukabumi", v)
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "17-08-1945" {
		t.Errorf("tanggalLahir %v, want 17-08-1945", v)
	}
}

func TestParseLinesCombinedTempatTglNoComma(t *testing.T) {
	r := ParseLines([]TextLine{{Text: "Tempat/Tgl Lahir : Sukabumi"}})
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "SUKABUMI" {
		t.Errorf("tempatLahir %v, want Sukabumi", v)
	}
	if r.Fields[ktp.FieldTanggalLahir].Status != ktp.StatusMissing {
		t.Errorf("tanggalLahir: status %q, want missing", r.Fields[ktp.FieldTanggalLahir].Status)
	}
}

func TestParseLinesRawVerbatimLeadingWhitespace(t *testing.T) {
	r := ParseLines([]TextLine{
		{Text: "NIK :  3273010105900001"},
		{Text: "Tempat/Tgl Lahir :  Bandung,  01-01-1990"},
	})
	// Raw is the value text exactly as it appears after the label
	// separator, leading whitespace included; only Value is trimmed.
	if raw := r.Fields[ktp.FieldNIK].Raw; raw == nil || *raw != "  3273010105900001" {
		t.Errorf("nik raw %v, want %q", raw, "  3273010105900001")
	}
	if v := r.Fields[ktp.FieldNIK].Value; v == nil || *v != "3273010105900001" {
		t.Errorf("nik value %v, want trimmed", v)
	}
	// splitTempatTgl cuts at the comma: raw keeps the place part verbatim.
	if raw := r.Fields[ktp.FieldTempatLahir].Raw; raw == nil || *raw != "  Bandung" {
		t.Errorf("tempatLahir raw %v, want %q", raw, "  Bandung")
	}
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "BANDUNG" {
		t.Errorf("tempatLahir value %v, want Bandung", v)
	}
	if raw := r.Fields[ktp.FieldTanggalLahir].Raw; raw == nil || *raw != "  01-01-1990" {
		t.Errorf("tanggalLahir raw %v, want %q", raw, "  01-01-1990")
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "01-01-1990" {
		t.Errorf("tanggalLahir value %v, want 01-01-1990", v)
	}
	// No-comma variant: the whole value is the place, verbatim.
	r2 := ParseLines([]TextLine{{Text: "Tempat/Tgl Lahir :  Sukabumi"}})
	if raw := r2.Fields[ktp.FieldTempatLahir].Raw; raw == nil || *raw != "  Sukabumi" {
		t.Errorf("no-comma tempatLahir raw %v, want %q", raw, "  Sukabumi")
	}
	if v := r2.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "SUKABUMI" {
		t.Errorf("no-comma tempatLahir value %v, want Sukabumi", v)
	}
}

func TestParseLinesAlamatContinuationNotJoined(t *testing.T) {
	// Owner baseline: a multi-line alamat is NOT joined. The alamat stops
	// at the next label; continuation lines (no known label) are ignored and
	// the field stays ok with only the first-line value. A truncated alamat
	// is a known limit.
	r := ParseLines([]TextLine{
		{Text: "Alamat : JL. CITRA INDAH NO. 12"},
		{Text: "RT 004 RW 005 Cipacing"},
		{Text: "RT/RW : 003/004"},
	})
	fr := r.Fields[ktp.FieldAlamat]
	if fr.Status != ktp.StatusOK {
		t.Errorf("alamat: status %q, want ok", fr.Status)
	}
	if v := fr.Value; v == nil || *v != "JL. CITRA INDAH NO. 12" {
		t.Errorf("alamat value %v, want first line only", v)
	}
	if raw := fr.Raw; raw == nil || *raw != " JL. CITRA INDAH NO. 12" {
		t.Errorf("alamat raw %v, want verbatim", raw)
	}
}

func TestParseLinesNoPanicOnWeirdInput(t *testing.T) {
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("panic: %v", rec)
		}
	}()
	ParseLines([]TextLine{
		{Text: " : "},
		{Text: "::::"},
		{Text: "NIK :"},
		{Text: "NIK"},
		{Text: "\x00\x01"},
		{Text: strings.Repeat("Nama : x", 1000)},
	})
}

// --- ParseRows: structured-row parser (layout already split label/value) ---

func TestParseRowsAllFields(t *testing.T) {
	rows := []Row{
		{Label: "nik", Value: "3273010105900001"},
		{Label: "nama", Value: "SINTIA SINTIA"},
		{Label: "tempat/tgl lahir", Value: "Bandung, 01-01-1990"},
		{Label: "jenis kelamin", Value: "Perempuan"},
		{Label: "alamat", Value: "JL. CITRA INDAH NO. 12"},
		{Label: "rt/rw", Value: "003/004"},
		{Label: "kel/desa", Value: "CIPACING"},
		{Label: "kecamatan", Value: "CIMAHI"},
		{Label: "agama", Value: "Islam"},
		{Label: "status perkawinan", Value: "Belum Kawin"},
		{Label: "pekerjaan", Value: "PELAJAR"},
		{Label: "kewarganegaraan", Value: "WNI"},
		{Label: "berlaku hingga", Value: "Seumur Hidup", Confidence: f64(0.9)},
	}
	r := ParseRows(rows)
	for _, name := range ktp.AllFields {
		if _, ok := r.Fields[name]; !ok {
			t.Fatalf("field %s missing from result", name)
		}
	}
	want := map[ktp.FieldName]string{
		ktp.FieldNIK:              "3273010105900001",
		ktp.FieldNama:             "SINTIA SINTIA",
		ktp.FieldTempatLahir:      "BANDUNG",
		ktp.FieldTanggalLahir:     "01-01-1990",
		ktp.FieldJenisKelamin:     "PEREMPUAN",
		ktp.FieldAlamat:           "JL. CITRA INDAH NO. 12",
		ktp.FieldRtRw:             "003/004",
		ktp.FieldKelurahan:        "CIPACING",
		ktp.FieldKecamatan:        "CIMAHI",
		ktp.FieldAgama:            "ISLAM",
		ktp.FieldStatusPerkawinan: "BELUM KAWIN",
		ktp.FieldPekerjaan:        "PELAJAR",
		ktp.FieldKewarganegaraan:  "WNI",
		ktp.FieldBerlakuHingga:    "SEUMUR HIDUP",
	}
	for name, wantValue := range want {
		fr := r.Fields[name]
		if fr.Status != ktp.StatusOK {
			t.Errorf("%s: status %q, want ok", name, fr.Status)
		}
		if fr.Value == nil || *fr.Value != wantValue {
			t.Errorf("%s: value %v, want %q", name, fr.Value, wantValue)
		}
	}
	if c := r.Fields[ktp.FieldBerlakuHingga].Confidence; c == nil || *c != 0.9 {
		t.Errorf("berlakuHingga confidence %v, want 0.9", c)
	}
}

func TestParseRowsMetaPartialUnverified(t *testing.T) {
	r := ParseRows(nil)
	if r.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("meta.status %q, want partial", r.Meta.Status)
	}
	if r.Meta.ModelVersion != ModelVersionParser {
		t.Errorf("meta.modelVersion %q, want none", r.Meta.ModelVersion)
	}
	if r.Meta.Verification != ktp.VerificationUnverified {
		t.Errorf("meta.verification %q, want unverified", r.Meta.Verification)
	}
	if len(r.Warnings) != 0 {
		t.Errorf("document warnings %v, want none", r.Warnings)
	}
	if len(r.Fields) != len(ktp.AllFields) {
		t.Errorf("fields %d, want %d", len(r.Fields), len(ktp.AllFields))
	}
}

func TestParseRowsEmptyLabelIgnored(t *testing.T) {
	r := ParseRows([]Row{{Label: "", Value: "BUDI"}})
	for _, name := range ktp.AllFields {
		if r.Fields[name].Status != ktp.StatusMissing {
			t.Errorf("%s: status %q, want missing", name, r.Fields[name].Status)
		}
	}
}

func TestParseRowsUnknownLabelIgnored(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "golongan darah", Value: "O"},
		{Label: "PROVINSI", Value: "JAWA BARAT"},
	})
	for _, name := range ktp.AllFields {
		if r.Fields[name].Status != ktp.StatusMissing {
			t.Errorf("%s: status %q, want missing", name, r.Fields[name].Status)
		}
	}
}

func TestParseRowsEmptyValueUnreadable(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "nama", Value: ""},
		{Label: "nik", Value: "   "},
	})
	for _, name := range []ktp.FieldName{ktp.FieldNama, ktp.FieldNIK} {
		fr := r.Fields[name]
		if fr.Status != ktp.StatusUnreadable {
			t.Errorf("%s: status %q, want unreadable", name, fr.Status)
		}
		if fr.Value != nil {
			t.Errorf("%s: value %v, want nil", name, fr.Value)
		}
	}
	if r.Fields[ktp.FieldAgama].Status != ktp.StatusMissing {
		t.Errorf("agama: status %q, want missing", r.Fields[ktp.FieldAgama].Status)
	}
}

func TestParseRowsLabelTrailingColonTrimmed(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "Nama:", Value: "SINTIA"},
		{Label: "NIK :", Value: "3273010105900001"},
		{Label: "Tempat/Tgl Lahir:", Value: "Bandung, 01-01-1990"},
	})
	if r.Fields[ktp.FieldNama].Status != ktp.StatusOK {
		t.Errorf("nama: status %q, want ok", r.Fields[ktp.FieldNama].Status)
	}
	if v := r.Fields[ktp.FieldNIK].Value; v == nil || *v != "3273010105900001" {
		t.Errorf("nik value %v, want synthetic vector", v)
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "01-01-1990" {
		t.Errorf("tanggalLahir value %v, want 01-01-1990", v)
	}
}

func TestParseRowsTempatTglSplit(t *testing.T) {
	r := ParseRows([]Row{{Label: "tempat/tgl lahir", Value: "BANDUNG, 01-01-1990"}})
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "BANDUNG" {
		t.Errorf("tempatLahir %v, want BANDUNG", v)
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "01-01-1990" {
		t.Errorf("tanggalLahir %v, want 01-01-1990", v)
	}
}

func TestParseRowsTempatTglOcrMergedLabel(t *testing.T) {
	// "TempaUTgI Lahir" is the OCR merge of "Tempat/Tgl Lahir": the T and
	// the slash collapse into one glyph. The label stays within the
	// OCR-variant budget of the combined label, so both fields still parse.
	r := ParseRows([]Row{{Label: "TempaUTgI Lahir", Value: "KOTA BARU SEBERANG. 05-06-1975"}})
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "KOTA BARU SEBERANG." {
		t.Errorf("tempatLahir %v, want \"KOTA BARU SEBERANG.\"", v)
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "05-06-1975" {
		t.Errorf("tanggalLahir %v, want 05-06-1975", v)
	}
}

func TestParseRowsTempatTglNoCommaTempatOnly(t *testing.T) {
	r := ParseRows([]Row{{Label: "tempat/tgl lahir", Value: "SUKABUMI"}})
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "SUKABUMI" {
		t.Errorf("tempatLahir %v, want Sukabumi", v)
	}
	if r.Fields[ktp.FieldTanggalLahir].Status != ktp.StatusMissing {
		t.Errorf("tanggalLahir: status %q, want missing", r.Fields[ktp.FieldTanggalLahir].Status)
	}
}

func TestParseRowsSplitLabelFieldDirect(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "tempat lahir", Value: "BANDUNG"},
		{Label: "tgl lahir", Value: "01-01-1990"},
	})
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "BANDUNG" {
		t.Errorf("tempatLahir %v, want Bandung", v)
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "01-01-1990" {
		t.Errorf("tanggalLahir %v, want 01-01-1990", v)
	}
}

func TestParseRowsDuplicateSameValueAcceptedOnce(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "nama", Value: "SINTIA"},
		{Label: "nama", Value: "SINTIA"},
	})
	fr := r.Fields[ktp.FieldNama]
	if fr.Status != ktp.StatusOK {
		t.Errorf("status %q, want ok", fr.Status)
	}
	if fr.Value == nil || *fr.Value != "SINTIA" {
		t.Errorf("value %v, want SINTIA", fr.Value)
	}
}

func TestParseRowsDuplicateConflictingUnreadable(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "nama", Value: "SINTIA"},
		{Label: "nama", Value: "BUDI"},
	})
	fr := r.Fields[ktp.FieldNama]
	if fr.Status != ktp.StatusUnreadable {
		t.Errorf("status %q, want unreadable", fr.Status)
	}
	if fr.Value != nil {
		t.Errorf("value %v, want nil", fr.Value)
	}
	if r.Fields[ktp.FieldNIK].Status != ktp.StatusMissing {
		t.Errorf("nik: status %q, want missing", r.Fields[ktp.FieldNIK].Status)
	}
}

func TestParseRowsRawIsValueVerbatim(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "nama", Value: "  SINTIA  "},
		{Label: "tempat/tgl lahir", Value: "Bandung,  01-01-1990"},
	})
	if raw := r.Fields[ktp.FieldNama].Raw; raw == nil || *raw != "  SINTIA  " {
		t.Errorf("nama raw %v, want verbatim %q", raw, "  SINTIA  ")
	}
	// splitTempatTgl cuts at the comma: raw keeps the place part verbatim.
	if raw := r.Fields[ktp.FieldTempatLahir].Raw; raw == nil || *raw != "Bandung" {
		t.Errorf("tempatLahir raw %v, want verbatim %q", raw, "Bandung")
	}
	if raw := r.Fields[ktp.FieldTanggalLahir].Raw; raw == nil || *raw != "  01-01-1990" {
		t.Errorf("tanggalLahir raw %v, want verbatim", raw)
	}
}

func TestParseRowsConfidenceFromRow(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "nama", Value: "SINTIA", Confidence: f64(0.75)},
		{Label: "nik", Value: "3273010105900001", Confidence: f64(1.5)},
	})
	if c := r.Fields[ktp.FieldNama].Confidence; c == nil || *c != 0.75 {
		t.Errorf("nama confidence %v, want 0.75", c)
	}
	if c := r.Fields[ktp.FieldNIK].Confidence; c != nil {
		t.Errorf("nik confidence %v, want nil for out-of-range score", *c)
	}
}

func TestParseRowsLabelCaseAndSpacingInsensitive(t *testing.T) {
	r := ParseRows([]Row{
		{Label: "  NAMA  ", Value: "SINTIA"},
		{Label: "Jenis   Kelamin", Value: "Perempuan"},
	})
	if r.Fields[ktp.FieldNama].Status != ktp.StatusOK {
		t.Errorf("nama: status %q, want ok", r.Fields[ktp.FieldNama].Status)
	}
	if v := r.Fields[ktp.FieldJenisKelamin].Value; v == nil || *v != "PEREMPUAN" {
		t.Errorf("jenisKelamin %v, want PEREMPUAN", v)
	}
}

func TestParseRowsLabelOCRVariantOneEdit(t *testing.T) {
	res := ParseRows([]Row{{Label: "Tempat/Tgi Lahir", Value: "BANDUNG, 01-01-1990"}})
	if got := res.Fields[ktp.FieldTempatLahir]; got.Status != ktp.StatusOK || *got.Value != "BANDUNG" {
		t.Errorf("tempatLahir = %v", got)
	}
	if got := res.Fields[ktp.FieldTanggalLahir]; got.Status != ktp.StatusOK || *got.Value != "01-01-1990" {
		t.Errorf("tanggalLahir = %v", got)
	}
}

func TestParseRowsLabelOCRVariantDroppedSeparator(t *testing.T) {
	res := ParseRows([]Row{{Label: "KelDesa", Value: "TANAH RENDAH"}})
	if got := res.Fields[ktp.FieldKelurahan]; got.Status != ktp.StatusOK || *got.Value != "TANAH RENDAH" {
		t.Errorf("kelurahan = %v", got)
	}
}

func TestParseRowsLabelTwoEditsStaysUnknown(t *testing.T) {
	res := ParseRows([]Row{{Label: "Kewarganegrn", Value: "WNI"}})
	if got := res.Fields[ktp.FieldKewarganegaraan]; got.Status != ktp.StatusMissing {
		t.Errorf("kewarganegaraan = %v, want missing", got)
	}
}

func TestParseRowsLabelNoisePartFallback(t *testing.T) {
	// The label column can carry a misread fragment next to the real
	// label; the first part matching the known vocabulary wins.
	res := ParseRows([]Row{{Label: "PELAJARAMAHASISWA Pekerjaan", Value: "SWASTA"}})
	if got := res.Fields[ktp.FieldPekerjaan]; got.Status != ktp.StatusOK || *got.Value != "SWASTA" {
		t.Errorf("pekerjaan = %v", got)
	}
}

func TestParseRowsLabelNoisePartNoFalseMatch(t *testing.T) {
	// A value-like fragment that matches no label part keeps the row
	// unknown; nothing is guessed from value text.
	res := ParseRows([]Row{{Label: "SEUMUR HIDUP", Value: "X"}})
	if got := res.Fields[ktp.FieldBerlakuHingga]; got.Status != ktp.StatusMissing {
		t.Errorf("berlakuHingga = %v, want missing", got)
	}
}

func TestParseRowsLabelExactBeatsFuzzy(t *testing.T) {
	res := ParseRows([]Row{{Label: "AGAMA", Value: "ISLAM"}})
	if got := res.Fields[ktp.FieldAgama]; got.Status != ktp.StatusOK || *got.Value != "ISLAM" {
		t.Errorf("agama = %v", got)
	}
}

func TestParseRowsTempatTglFullWordLabel(t *testing.T) {
	// The DKI Jakarta card prints the full word "TANGGAL"; the label is the
	// same field and splits the same way.
	r := ParseRows([]Row{{Label: "Tempat/Tanggal Lahir", Value: "Jakarta/11-12-1999"}})
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "JAKARTA" {
		t.Errorf("tempatLahir %v, want Jakarta", v)
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "11-12-1999" {
		t.Errorf("tanggalLahir %v, want 11-12-1999", v)
	}
}

func TestParseRowsTempatTglSlashSeparator(t *testing.T) {
	r := ParseRows([]Row{{Label: "tempat/tgl lahir", Value: "BANDUNG / 01-01-1990"}})
	if v := r.Fields[ktp.FieldTempatLahir].Value; v == nil || *v != "BANDUNG" {
		t.Errorf("tempatLahir %v, want BANDUNG", v)
	}
	if v := r.Fields[ktp.FieldTanggalLahir].Value; v == nil || *v != "01-01-1990" {
		t.Errorf("tanggalLahir %v, want 01-01-1990", v)
	}
}

func TestParseRowsLabelPrefixMatch(t *testing.T) {
	// A stray word from the value column after the label does not hide the
	// field: the leading phrase is still the label.
	r := ParseRows([]Row{{Label: "Berlaku Hingga SEUMUR", Value: "HIDUP"}})
	if got := r.Fields[ktp.FieldBerlakuHingga]; got.Status != ktp.StatusOK || *got.Value != "HIDUP" {
		t.Errorf("berlakuHingga = %v", got)
	}
}

func TestParseRowsSideLabelStrippedFromValue(t *testing.T) {
	// The Gol. Darah column sits next to the name rows; its printed label
	// must not ride along in a neighboring row's value.
	r := ParseRows([]Row{{Label: "Jenis Kelamin", Value: "PEREMPUAN Gol Darah:"}})
	if got := r.Fields[ktp.FieldJenisKelamin]; got.Status != ktp.StatusOK || *got.Value != "PEREMPUAN" {
		t.Errorf("jenisKelamin = %v", got)
	}
}

func TestParseRowsSideLabelMidValueKept(t *testing.T) {
	// A value that merely mentions the words is not a printed side label;
	// only a trailing label with separator is stripped.
	r := ParseRows([]Row{{Label: "Pekerjaan", Value: "GOL DARAH PENGRAJIN"}})
	if got := r.Fields[ktp.FieldPekerjaan]; got.Status != ktp.StatusOK || *got.Value != "GOL DARAH PENGRAJIN" {
		t.Errorf("pekerjaan = %v", got)
	}
}
