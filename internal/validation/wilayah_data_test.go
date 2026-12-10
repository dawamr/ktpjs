// Package validation contains structural checks only: NIK structure, dates
// and region codes. It never issues a verdict about a person or a document.
//
// The wilayah region table is generated from models/wilayah/wilayah.csv, which
// is owner-provided data explicitly approved by the project owner for use in
// NIK region checks and for committing. See docs/REFERENCES.md.
package validation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ktp-ocr/internal/wilayahgen"
)

// miniCSV builds a temporary miniature CSV with the real header.
func miniCSV(t *testing.T, rows string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "wilayah.csv")
	content := "kode,nama\n" + rows
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// All fixtures below use synthetic region-code patterns; they are test
// vectors, not records of real places or people.

func TestGenerateWilayahValidHierarchy(t *testing.T) {
	path := miniCSV(t, strings.Join([]string{
		"11,Provinsi A",
		"1101,Kabupaten B",
		"110101,Kecamatan C",
		"1101012001,Desa D",
		"12,Provinsi E",
		"1201,Kabupaten F",
		"120102,Kecamatan G",
	}, "\n"))

	table, err := wilayahgen.GenerateWilayahFromCSV(path)
	if err != nil {
		t.Fatalf("wilayahgen.GenerateWilayahFromCSV: %v", err)
	}
	if len(table) != 2 {
		t.Fatalf("got %d six-digit codes, want 2", len(table))
	}
	want := []string{"110101", "120102"}
	for i, code := range want {
		if table[i] != code {
			t.Fatalf("table[%d] = %q, want %q", i, table[i], code)
		}
	}
}

func TestGenerateWilayahMalformedHeader(t *testing.T) {
	path := miniCSV(t, "11,Provinsi A\n")
	// Rewrite with a wrong header.
	if err := os.WriteFile(path, []byte("kode;nama\n11,Provinsi A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wilayahgen.GenerateWilayahFromCSV(path); err == nil {
		t.Fatal("expected error for malformed header, got nil")
	}
}

func TestGenerateWilayahBadCodeSyntax(t *testing.T) {
	// Non-digit, 6-char but non-numeric, and 8-digit rows are not prefix
	// sources; a 3/5/7-digit row is an invalid length and must fail.
	for _, bad := range []string{"11A,Provinsi A", "110,Invalid", "11010,Invalid", "1101010,Invalid"} {
		path := miniCSV(t, bad)
		if _, err := wilayahgen.GenerateWilayahFromCSV(path); err == nil {
			t.Fatalf("expected error for %q row, got nil", bad)
		}
	}
}

func TestGenerateWilayahDuplicateCode(t *testing.T) {
	path := miniCSV(t, strings.Join([]string{
		"11,Provinsi A",
		"1101,Kabupaten B",
		"1101,Kabupaten Dup",
	}, "\n"))
	if _, err := wilayahgen.GenerateWilayahFromCSV(path); err == nil {
		t.Fatal("expected error for duplicate code, got nil")
	}
}

func TestGenerateWilayahMissingParent(t *testing.T) {
	path := miniCSV(t, strings.Join([]string{
		"11,Provinsi A",
		"110101,Kecamatan Orphan",
	}, "\n"))
	if _, err := wilayahgen.GenerateWilayahFromCSV(path); err == nil {
		t.Fatal("expected error for missing parent, got nil")
	}
}

func TestGenerateWilayahEmptyName(t *testing.T) {
	path := miniCSV(t, strings.Join([]string{
		"11,Provinsi A",
		"1101,",
	}, "\n"))
	if _, err := wilayahgen.GenerateWilayahFromCSV(path); err == nil {
		t.Fatal("expected error for empty name, got nil")
	}
}

func TestGenerateWilayahDeterministic(t *testing.T) {
	rows := strings.Join([]string{
		"96,Provinsi Z",
		"9601,Kabupaten Y",
		"960102,Kecamatan X",
		"11,Provinsi A",
		"1101,Kabupaten B",
		"110101,Kecamatan C",
	}, "\n")
	path := miniCSV(t, rows)
	a, err := wilayahgen.GenerateWilayahFromCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := wilayahgen.GenerateWilayahFromCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != len(b) {
		t.Fatalf("lengths differ: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("output not deterministic at %d: %q vs %q", i, a[i], b[i])
		}
	}
	if a[0] != "110101" {
		t.Fatalf("first entry = %q, want sorted order 110101", a[0])
	}
}

func TestKnownRegionCode(t *testing.T) {
	// Synthetic table only.
	codes := regionCodes{"110101"}
	if !codes.has("110101") {
		t.Fatal("known code rejected")
	}
	for _, unknown := range []string{"", "11", "1101", "11010100", "999999", "11010a", "110101 "} {
		if codes.has(unknown) {
			t.Fatalf("code %q accepted but unknown", unknown)
		}
	}
}

// TestGeneratedTableSourceEntries checks representative entries from the
// approved source CSV without embedding personal data.
func TestGeneratedTableSourceEntries(t *testing.T) {
	for _, code := range []string{"110101", "317505", "320101"} {
		if !knownRegionCode(code) {
			t.Fatalf("source code %s missing from generated table", code)
		}
	}
	if knownRegionCode("999999") {
		t.Fatal("impossible code accepted")
	}
}

// TestGeneratedTableCoversSource checks the generated table has exactly the
// distinct six-digit codes in the approved source CSV. The count is computed
// independently here with a plain CSV parse, not via the generator, so a
// generator bug cannot make this test pass vacuously.
func TestGeneratedTableCoversSource(t *testing.T) {
	const source = "../../models/wilayah/wilayah.csv"
	if _, err := os.Stat(source); err != nil {
		t.Skipf("source CSV not present: %v", err)
	}
	codes, err := wilayahgen.GenerateWilayahFromCSV(source)
	if err != nil {
		t.Fatalf("source CSV rejected: %v", err)
	}

	// Independent count: raw CSV parse, no shared generator logic.
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	distinct := make(map[string]struct{})
	for _, row := range strings.Split(strings.TrimPrefix(string(data), "kode,nama\n"), "\n") {
		if row == "" {
			continue
		}
		code := strings.SplitN(row, ",", 2)[0]
		if len(code) == 6 {
			distinct[code] = struct{}{}
		}
	}
	if len(codes) != len(distinct) {
		t.Fatalf("generator produced %d six-digit codes, CSV has %d distinct", len(codes), len(distinct))
	}
	if got := len(regionTable.entries) / 6; got != len(codes) {
		t.Fatalf("table has %d entries, generator produced %d", got, len(codes))
	}
	for _, code := range codes {
		if !knownRegionCode(code) {
			t.Fatalf("source code %s missing from generated table", code)
		}
	}
}
