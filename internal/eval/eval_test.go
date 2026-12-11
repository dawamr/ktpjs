package eval

import (
	"math"
	"testing"

	"ktp-ocr/pkg/ktp"
)

func str(s string) *string { return &s }

func TestFieldExactMatch(t *testing.T) {
	cases := []FieldCase{
		{
			Field:    ktp.FieldNIK,
			Expected: "3175010101900001",
			Actual:   ktp.FieldResult{Value: str("3175010101900001")},
		},
		{
			Field:    ktp.FieldNIK,
			Expected: "3175010101900001",
			Actual:   ktp.FieldResult{Value: str("3175010101900002")},
		},
		{
			// Case-sensitive, no normalization.
			Field:    ktp.FieldNama,
			Expected: "SINTETIS A",
			Actual:   ktp.FieldResult{Value: str("Sintetis A")},
		},
		{
			// Missing value never matches.
			Field:    ktp.FieldNama,
			Expected: "SINTETIS A",
			Actual:   ktp.FieldResult{},
		},
	}
	want := []bool{true, false, false, false}
	got := FieldExactMatch(cases)
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("case %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestFieldExactMatchEmpty(t *testing.T) {
	cases := []FieldCase{
		{Field: ktp.FieldNama, Expected: "", Actual: ktp.FieldResult{Value: str("")}},
		{Field: ktp.FieldNama, Expected: "", Actual: ktp.FieldResult{}},
	}
	got := FieldExactMatch(cases)
	if got[0] != true || got[1] != true {
		t.Errorf("empty/empty should match exactly: %v", got)
	}
}

func TestCER(t *testing.T) {
	tests := []struct {
		expected, actual string
		want             float64
	}{
		{"kitten", "sitting", 3.0 / 6},
		{"", "", 0},
		{"", "abc", 1},
		{"abc", "", 1},
		{"abc", "abc", 0},
		{"abc", "abd", 1.0 / 3},
		{"flat", "flat", 0},
	}
	for _, tt := range tests {
		if got := CER(tt.expected, tt.actual); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("CER(%q, %q) = %v, want %v", tt.expected, tt.actual, got, tt.want)
		}
	}
}

func TestSummary(t *testing.T) {
	// Field Nama: one exact hit, one with CER 1/3 on raw line.
	// Field NIK: two exact hits.
	cases := []FieldCase{
		{
			Field:    ktp.FieldNIK,
			Expected: "3175010101900001",
			Actual:   ktp.FieldResult{Value: str("3175010101900001"), Raw: str("3175010101900001")},
		},
		{
			Field:    ktp.FieldNIK,
			Expected: "3175010101900002",
			Actual:   ktp.FieldResult{Value: str("3175010101900002"), Raw: str("3175010101900002")},
		},
		{
			Field:    ktp.FieldNama,
			Expected: "SINTETIS A",
			Actual:   ktp.FieldResult{Value: str("SINTETIS A"), Raw: str("SINTETIS A")},
		},
		{
			Field:    ktp.FieldNama,
			Expected: "SINTETIS B",
			Actual:   ktp.FieldResult{Value: str("SINTETIS X"), Raw: str("SINTETIS X")},
		},
	}
	got := Summary(cases)
	// NIK: EM 1.0, mean CER 0 -> 1.0.
	if got[ktp.FieldNIK] != 1.0 {
		t.Errorf("NIK summary = %v, want 1.0", got[ktp.FieldNIK])
	}
	// Nama: EM 0.5, mean CER (1/10)/2 = 0.05 -> 0.5*(0.5 + 0.95) = 0.725.
	wantNama := 0.5 * (0.5 + 1 - 0.05)
	if math.Abs(got[ktp.FieldNama]-wantNama) > 1e-9 {
		t.Errorf("Nama summary = %v, want %v", got[ktp.FieldNama], wantNama)
	}
	if len(got) != 2 {
		t.Errorf("summary has %d fields, want 2", len(got))
	}
}

func TestSummaryEmptyCases(t *testing.T) {
	got := Summary(nil)
	if len(got) != 0 {
		t.Errorf("Summary(nil) = %v, want empty", got)
	}
}

func TestSummaryMultipleCasesPerField(t *testing.T) {
	// Three NIK cases: EM 2/3, per-case CER {0,0,1}, mean 1/3 -> 2/3.
	cases := []FieldCase{
		{Field: ktp.FieldNIK, Expected: "1", Actual: ktp.FieldResult{Value: str("1"), Raw: str("1")}},
		{Field: ktp.FieldNIK, Expected: "2", Actual: ktp.FieldResult{Value: str("2"), Raw: str("2")}},
		{Field: ktp.FieldNIK, Expected: "3", Actual: ktp.FieldResult{Value: str("4"), Raw: str("4")}},
	}
	got := Summary(cases)
	want := 2.0 / 3
	if math.Abs(got[ktp.FieldNIK]-want) > 1e-9 {
		t.Errorf("NIK summary = %v, want %v", got[ktp.FieldNIK], want)
	}
}
