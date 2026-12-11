package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func generate(t *testing.T, out string, seed int64) {
	t.Helper()
	if err := run(out, seed, 5); err != nil {
		t.Fatalf("run: %v", err)
	}
}

func TestDeterministicBytes(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	generate(t, dirA, 20261211)
	generate(t, dirB, 20261211)
	for _, name := range []string{"ktp-clean.png", "ktp-blur.png", "ktp-blur.jpg"} {
		a, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A %s: %v", name, err)
		}
		b, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B %s: %v", name, err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s bytes differ between runs", name)
		}
	}
}

func TestSeedChangesBytes(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	generate(t, dirA, 1)
	generate(t, dirB, 2)
	a, _ := os.ReadFile(filepath.Join(dirA, "ktp-clean.png"))
	b, _ := os.ReadFile(filepath.Join(dirB, "ktp-clean.png"))
	if bytes.Equal(a, b) {
		t.Errorf("different seeds produced identical PNGs")
	}
}

func TestPNGValidDimensionsAndInk(t *testing.T) {
	dir := t.TempDir()
	generate(t, dir, 20261211)
	f, err := os.Open(filepath.Join(dir, "ktp-clean.png"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	b := img.Bounds()
	if b.Dx() < 200 || b.Dy() < 200 {
		t.Errorf("suspiciously small fixture: %dx%d", b.Dx(), b.Dy())
	}
	dark := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r < 128<<8 && g < 128<<8 && bl < 128<<8 {
				dark++
			}
		}
	}
	if dark == 0 {
		t.Errorf("fixture has no ink (all background)")
	}
}

func TestFixtureValuesFictitious(t *testing.T) {
	lines := fixtureLines(20261211)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "SINTETIS") {
		t.Errorf("fixture values lack the SINTETIS marker")
	}
	nikLine := ""
	for _, l := range lines {
		if strings.HasPrefix(l, "NIK:") {
			nikLine = l
		}
	}
	digits := strings.TrimPrefix(nikLine, "NIK: ")
	if len(digits) != 16 {
		t.Errorf("NIK value %q is not 16 characters", digits)
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			t.Errorf("NIK value %q contains non-digit", digits)
		}
	}
}

func TestOutputDirOnlyExpectedFiles(t *testing.T) {
	dir := t.TempDir()
	generate(t, dir, 7)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	got := map[string]bool{}
	for _, e := range entries {
		got[e.Name()] = true
	}
	want := []string{"ktp-clean.png", "ktp-blur.png", "ktp-blur.jpg"}
	for _, w := range want {
		if !got[w] {
			t.Errorf("missing fixture %s", w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("unexpected extra files: %v", got)
	}
}
