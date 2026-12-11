// Command synthgen generates deterministic, clearly fictitious synthetic
// KTP-layout PNG/JPEG fixtures for the Phase 4 spike (plan Task 6). Stdlib
// only, built-in 5x7 bitmap font, supersampled anti-aliasing, black on
// white. Values are seeded and carry the marker "SINTETIS"; there is no
// real identity data and dummy-sample-ktp/ is never read.
//
// Usage: go run ./cmd/synthgen -out dist/synthetic
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
)

const (
	glyphW, glyphH = 5, 7
	cellW, cellH   = 6, 9 // glyph + 1px letter gap, 2px line gap
	// ink/background gray levels (black on white, anti-aliased between)
	inkLevel    = 30
	bgLevel     = 235
	supersample = 4 // anti-aliasing supersampling factor per glyph pixel
)

// fixtureLines returns the deterministic, fictitious KTP-layout lines.
// Everything is synthetic: names, NIK, and places carry the SINTETIS marker
// or are seeded digits; no real wilayah pairing, no real name corpus.
func fixtureLines(seed int64) []string {
	rng := rand.New(rand.NewSource(seed))
	nik := make([]byte, 16)
	for i := range nik {
		nik[i] = byte('0' + rng.Intn(10))
	}
	serial := 'A' + rune(rng.Intn(26))
	return []string{
		"PROVINSI SINTETIS",
		"NIK: " + string(nik),
		"Nama: SINTETIS " + string(serial),
		"Tempat/Tgl lahir: SINTETIS, 01-01-1990",
		"Jenis Kelamin: LAKI-LAKI",
		"Alamat: JL. SINTETIS NO. 1",
		"RT/RW: 001/002",
		"Kelurahan: SINTETIS",
		"Kecamatan: SINTETIS",
		"Agama: ISLAM",
		"Status Perkawinan: BELUM MENIKAH",
		"Pekerjaan: PELAJAR MAHASISWA",
		"Kewarganegaraan: WNI",
		"Berlaku Hingga: SEUMUR HIDUP",
	}
}

// render renders the text uppercase: the built-in 5x7 font has uppercase
// glyphs only, and PP-OCR is case-sensitive, so mixed-case source lines
// would render as X-boxes.
func renderText(lines []string, scale int) *image.RGBA {
	upper := make([]string, len(lines))
	for i, l := range lines {
		upper[i] = strings.ToUpper(l)
	}
	return render(upper, scale)
}

// measure returns the pixel size needed for the lines at the given scale.
func measure(lines []string, scale int) (int, int) {
	maxCols := 0
	for _, l := range lines {
		if n := len(l); n > maxCols {
			maxCols = n
		}
	}
	w := 2*margin + maxCols*cellW*scale
	h := 2*margin + len(lines)*cellH*scale
	return w, h
}

const margin = 40

// render draws the lines black-on-white. Glyph pixels are supersampled
// (supersample^2 sub-samples per output pixel) so glyph edges are
// anti-aliased instead of hard stair steps.
func render(lines []string, scale int) *image.RGBA {
	w, h := measure(lines, scale)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{bgLevel, bgLevel, bgLevel, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, bg)
		}
	}
	s := supersample
	for li, line := range lines {
		for ci, ch := range line {
			glyph, ok := font[ch]
			if !ok {
				glyph = font['X']
			}
			ox := margin + ci*cellW*scale
			oy := margin + li*cellH*scale
			// anti-aliased glyph cell: coverage of the s*s sub-samples of
			// each output pixel inside the glyph's ink blocks
			for py := 0; py < glyphH*scale; py++ {
				for px := 0; px < glyphW*scale; px++ {
					cov := 0
					for sy := 0; sy < s; sy++ {
						for sx := 0; sx < s; sx++ {
							// sub-sample center in glyph units
							numX := 2*(px*s+sx) + 1
							numY := 2*(py*s+sy) + 1
							gx := numX / (2 * s * scale)
							gy := numY / (2 * s * scale)
							if gx < glyphW && gy < glyphH && glyph[gy][gx] == '1' {
								cov++
							}
						}
					}
					c := byte(int(bgLevel) + (int(inkLevel)-int(bgLevel))*cov/(s*s))
					img.SetRGBA(ox+px, oy+py, color.RGBA{c, c, c, 255})
				}
			}
		}
	}
	return img
}

// boxBlur applies one 3x3 box blur pass (mild distortion set).
func boxBlur(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			var r, g, bl, n int
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					c := src.RGBAAt(x+dx, y+dy)
					r += int(c.R)
					g += int(c.G)
					bl += int(c.B)
					n++
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(bl / n), 255})
		}
	}
	return out
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return png.Encode(f, img)
}

func writeJPEG(path string, img image.Image, quality int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return jpeg.Encode(f, img, &jpeg.Options{Quality: quality})
}

func main() {
	out := flag.String("out", "dist/synthetic", "output directory")
	seed := flag.Int64(seedFlag, 20261211, "deterministic seed")
	scale := flag.Int("scale", 5, "glyph pixel scale (integer)")
	flag.Parse()
	if err := run(*out, *seed, *scale); err != nil {
		fmt.Fprintln(os.Stderr, "synthgen:", err)
		os.Exit(1)
	}
}

const seedFlag = "seed"

func run(out string, seed int64, scale int) error {
	if scale < 1 {
		return fmt.Errorf("scale must be >= 1, got %d", scale)
	}
	lines := fixtureLines(seed)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	clean := renderText(lines, scale)
	files := []struct {
		name  string
		write func() error
	}{
		{"ktp-clean.png", func() error { return writePNG(filepath.Join(out, "ktp-clean.png"), clean) }},
		{"ktp-blur.png", func() error {
			return writePNG(filepath.Join(out, "ktp-blur.png"), boxBlur(clean))
		}},
		{"ktp-blur.jpg", func() error {
			return writeJPEG(filepath.Join(out, "ktp-blur.jpg"), boxBlur(clean), 80)
		}},
	}
	for _, f := range files {
		if err := f.write(); err != nil {
			return fmt.Errorf("write %s: %w", f.name, err)
		}
		fmt.Println("wrote", filepath.Join(out, f.name))
	}
	return nil
}
