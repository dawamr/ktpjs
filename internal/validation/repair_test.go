package validation

import (
	"strings"
	"testing"
)

// Synthetic NIK builder: known region code + a valid birth-date component
// + serial, probed until ValidateNIK passes. No real identity data.

func validNIK(t *testing.T, region string) string {
	t.Helper()
	for serial := 0; serial < 10000; serial++ {
		nik := region + "010170" + pad4(serial)
		if _, warns := ValidateNIK(nik); len(warns) == 0 {
			return nik
		}
	}
	t.Fatalf("no valid NIK found for region %s", region)
	return ""
}

func pad4(n int) string {
	s := itoa(n)
	return strings.Repeat("0", 4-len(s)) + s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// mutateLastDigit returns the NIK with the last digit changed to the next
// value that still passes ValidateNIK.
func mutateLastDigit(t *testing.T, valid string) string {
	t.Helper()
	base := valid[:15]
	last := int(valid[15] - '0')
	for d := 1; d <= 9; d++ {
		cand := base + string(rune('0'+(last+d)%10))
		if _, warns := ValidateNIK(cand); len(warns) == 0 {
			return cand
		}
	}
	t.Fatalf("no mutated valid NIK for %s", valid)
	return ""
}

func TestRepairNIKSpacesStripped(t *testing.T) {
	nik := validNIK(t, "317501")
	spaced := ""
	for i, c := range nik {
		if i > 0 {
			spaced += " "
		}
		spaced += string(c)
	}
	got := RepairNIK(spaced)
	if len(got) != 1 || got[0] != nik {
		t.Fatalf("candidates = %v, want [%s]", got, nik)
	}
}

func TestRepairNIKConfusionMap(t *testing.T) {
	cases := []struct{ in, want string }{
		{"O", "0"},
		{"o", "0"},
		{"I", "1"},
		{"l", "1"},
		{"|", "1"},
		{"!", "1"},
		{"O3l7O9OI2l345678", "0317090121345678"},
	}
	for _, c := range cases {
		if got := confusionDigits(c.in); got != c.want {
			t.Errorf("confusionDigits(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRepairNIKValidCandidateOnly(t *testing.T) {
	nik := validNIK(t, "317501")
	// Replace serial digit '0' with 'O', add separators.
	confused := nik[:12] + "O" + nik[13:]
	confused = confused[:8] + "-" + confused[8:]
	got := RepairNIK(confused)
	if len(got) != 1 || got[0] != nik {
		t.Fatalf("candidates = %v, want [%s]", got, nik)
	}
}

func TestRepairNIKInvalidStaysRejected(t *testing.T) {
	// 16 digits after confusion, region 999901 unknown -> no candidate.
	got := RepairNIK("9999 0I 0l l7 00 00 0O")
	if len(got) != 0 {
		t.Fatalf("candidates = %v, want none", got)
	}
}

func TestRepairNIKTwoCandidatesBothReturned(t *testing.T) {
	a := validNIK(t, "317501")
	b := mutateLastDigit(t, a)
	// 'M' is a run boundary: two independent 16-digit runs.
	got := RepairNIK(a + "M" + b)
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("candidates = %v, want [%s %s]", got, a, b)
	}
}

func TestRepairNIKNeverInsertsDigits(t *testing.T) {
	for _, in := range []string{"", "12345", "317501010170000"} {
		if got := RepairNIK(in); len(got) != 0 {
			t.Fatalf("RepairNIK(%q) = %v, want none (too few characters)", in, got)
		}
	}
}

func TestRepairNIKNoDigitsAtAll(t *testing.T) {
	if got := RepairNIK("BUDI SETIAWAN"); len(got) != 0 {
		t.Fatalf("candidates = %v, want none", got)
	}
}

func TestRepairNIKOverlongRunRejected(t *testing.T) {
	// A 17+ character run is ambiguous: no candidate rather than a guess.
	nik := validNIK(t, "317501")
	if got := RepairNIK(nik + "7"); len(got) != 0 {
		t.Fatalf("candidates = %v, want none for overlong run", got)
	}
}

func TestRepairNIKContainsOnlyDigits(t *testing.T) {
	got := RepairNIK("3175O1OlOlOlOlOl")
	if len(got) == 0 {
		t.Fatal("expected at least one candidate (region 317501 valid, date 010170 valid)")
	}
	for _, c := range got {
		for _, r := range c {
			if r < '0' || r > '9' {
				t.Fatalf("candidate %q contains non-digit %q", c, r)
			}
		}
	}
}

func TestSnapNIKRegionKnownAndUnknown(t *testing.T) {
	if got := SnapNIKRegion("317501"); got != "317501" {
		t.Fatalf("SnapNIKRegion(317501) = %q, want 317501", got)
	}
	if got := SnapNIKRegion("000000"); got != "" {
		t.Fatalf("SnapNIKRegion(000000) = %q, want empty", got)
	}
	if got := SnapNIKRegion(""); got != "" {
		t.Fatalf("SnapNIKRegion(empty) = %q, want empty", got)
	}
	if got := SnapNIKRegion("31750"); got != "" {
		t.Fatalf("SnapNIKRegion(31750) = %q, want empty (not 6 digits)", got)
	}
}
