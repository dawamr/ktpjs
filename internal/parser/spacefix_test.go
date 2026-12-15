package parser

import (
	"testing"

	"ktp-ocr/pkg/ktp"
)

// Space restoration: a joined OCR reading of a multi-word official name
// keeps its printed spaces restored; a single-word name is never split.
// All inputs are synthetic place/profession spellings, no person data.
func TestSpaceRestoreJoinedNames(t *testing.T) {
	tests := []struct {
		field ktp.FieldName
		raw   string
		want  string
	}{
		{ktp.FieldAlamat, "SUKAMAKMUR", "SUKAMAKMUR"}, // listed token: printed spacing kept as read
		{ktp.FieldKelurahan, "SUKARAME", "SUKARAME"},  // listed token: kept as read
		{ktp.FieldKecamatan, "SUKAANGGREK", "SUKA ANGGREK"},
		{ktp.FieldKecamatan, "DURENSAWIT", "DURENSAWIT"}, // listed token: kept as read
		{ktp.FieldAlamat, "SUKAANGGREK", "SUKA ANGGREK"},
		{ktp.FieldKelurahan, "PURWOKERTO", "PURWOKERTO"},
		{ktp.FieldKecamatan, "NGADILUWIH", "NGADILUWIH"},
		{ktp.FieldTempatLahir, "CILACAP", "CILACAP"},
		{ktp.FieldTempatLahir, "GOMBONG", "GOMBONG"},
		{ktp.FieldPekerjaan, "PELAJARMAHASISWA", "PELAJAR MAHASISWA"},
		{ktp.FieldPekerjaan, "PELAJARAMAHASISWA", "PELAJARAMAHASISWA"}, // ambiguous slash phrase: unchanged
		{ktp.FieldNama, "XAEQWV", "XAEQWV"},                            // unknown: unchanged
		{ktp.FieldKecamatan, "QWZXVKJ", "QWZXVKJ"},                     // unknown: unchanged
	}
	for _, tc := range tests {
		got := NormalizeField(tc.field, tc.raw)
		if got.Value != tc.want {
			t.Errorf("%s %q: Value = %q, want %q", tc.field, tc.raw, got.Value, tc.want)
		}
		if got.Raw != tc.raw {
			t.Errorf("%s %q: Raw = %q, want verbatim", tc.field, tc.raw, got.Raw)
		}
	}
}

func TestSpaceRestoreIdempotent(t *testing.T) {
	// Restoring twice changes nothing: the spaced result is a fixed point.
	for _, tc := range []struct {
		field ktp.FieldName
		once  string
	}{
		{ktp.FieldAlamat, "SUKAMAKMUR"},
		{ktp.FieldKecamatan, "SUKA ANGGREK"},
	} {
		first := NormalizeField(tc.field, tc.once)
		second := NormalizeField(tc.field, first.Value)
		if second.Value != tc.once {
			t.Errorf("%s: not idempotent: %q -> %q", tc.field, first.Value, second.Value)
		}
	}
}

func TestSpaceRestorePunctuationAndCasePreserved(t *testing.T) {
	// Punctuation is never inserted or removed and letters keep their case;
	// only spaces are restored.
	for _, tc := range []struct{ in, want string }{
		{"SUKAMAKMUR, RT003", "SUKAMAKMUR, RT003"}, // listed token: kept as read
		{"SUKAANGGREK", "SUKA ANGGREK"},            // join not listed: restore
		{"JL. KENANGA NO. 10", "JL. KENANGA NO. 10"},
	} {
		got := NormalizeField(ktp.FieldAlamat, tc.in)
		if got.Value != tc.want {
			t.Errorf("%q: Value = %q, want %q", tc.in, got.Value, tc.want)
		}
	}
}

func TestSpaceRestoreChangedFlag(t *testing.T) {
	if n := NormalizeField(ktp.FieldAlamat, "JL RAYA 1"); n.Changed {
		t.Errorf("Changed = true, want false")
	}
	if n := NormalizeField(ktp.FieldAlamat, "SUKAANGGREK"); !n.Changed {
		t.Errorf("Changed = false, want true")
	}
}

// wordCover is a synthetic word set for segmentation behavior tests.
var wordCover = []string{"AB", "BA", "BI", "ABI", "ABIA", "IAB"}

// installTestWords swaps the parser word set for a synthetic one for the
// duration of one test.
func installTestWords(t *testing.T, words []string) {
	t.Helper()
	prev := testWords
	testWords = make(map[string]bool, len(words))
	for _, w := range words {
		testWords[w] = true
	}
	t.Cleanup(func() { testWords = prev })
}

func TestSegmentWordsFullCover(t *testing.T) {
	installTestWords(t, wordCover)
	cases := []struct {
		in   string
		want []string
	}{
		{"ABABI", []string{"AB", "ABI"}}, // split when the whole is not a word
		{"BABI", []string{"BA", "BI"}},   // split when the whole is not a word
		{"ABIA", []string{"ABIA"}},       // single segment
		{"IAB", []string{"IAB"}},         // single segment
		{"Q", nil},                       // shorter than minWordLen
		{"QQQ", nil},                     // no word cover
		{"ABQBI", nil},                   // partial cover fails
	}
	for _, tc := range cases {
		got := segmentWords(tc.in, ktp.FieldName("__test"))
		if len(got) != len(tc.want) {
			t.Errorf("segmentWords(%q) = %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("segmentWords(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestRestoreSpacesRebuildsOriginal(t *testing.T) {
	installTestWords(t, wordCover)
	cases := []struct{ in, want string }{
		{"ABABI", "AB ABI"},
		{"ababi", "ab abi"},
		{"AbAbi", "Ab Abi"},
		{"ABABI-2", "AB ABI-2"},
		{"AB,ABI", "AB, ABI"},
	}
	for _, tc := range cases {
		got := restoreSpaces(tc.in, ktp.FieldName("__test"))
		if got != tc.want {
			t.Errorf("restoreSpaces(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRestoreSpacesNoCover(t *testing.T) {
	installTestWords(t, wordCover)
	for _, in := range []string{"QQQQ", "", "12", "ABQBI"} {
		got := restoreSpaces(in, ktp.FieldName("__test"))
		if got != in {
			t.Errorf("restoreSpaces(%q) = %q, want unchanged", in, got)
		}
	}
}
