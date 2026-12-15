package alignment

import (
	"testing"

	im "ktp-ocr/internal/image"
)

// alignmentTestImage returns a 100x100 RGB image with a deterministic
// per-pixel pattern (no real or synthetic KTP content, just geometry).
func alignmentTestImage(t *testing.T, w, h int) im.Image {
	t.Helper()
	img := im.Image{Width: w, Height: h, Format: im.PixelRGB8, Pix: make([]uint8, w*h*3)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 3
			img.Pix[i] = uint8((x*7 + y*13) % 256)
			img.Pix[i+1] = uint8((x*3 + y*11) % 256)
			img.Pix[i+2] = uint8((x*5 + y*17) % 256)
		}
	}
	if err := img.Validate(); err != nil {
		t.Fatalf("alignmentTestImage: invalid fixture: %v", err)
	}
	return img
}

// makeGradientImage returns a w x h RGB image whose red channel increases
// linearly with x and green with y, so a warped sample can be predicted
// analytically from the source coordinate.
func makeGradientImage(t *testing.T, w, h int) im.Image {
	t.Helper()
	img := im.Image{Width: w, Height: h, Format: im.PixelRGB8, Pix: make([]uint8, w*h*3)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 3
			img.Pix[i] = uint8(x * 255 / (w - 1))
			img.Pix[i+1] = uint8(y * 255 / (h - 1))
			img.Pix[i+2] = 0
		}
	}
	return img
}

// sampleBilinearGradient predicts the bilinearly blended color of the
// gradient fixture at floating-point source coordinates.
func sampleBilinearGradient(w, h int, sx, sy float64) [3]uint8 {
	if sx < 0 {
		sx = 0
	}
	if sy < 0 {
		sy = 0
	}
	if sx > float64(w-1) {
		sx = float64(w - 1)
	}
	if sy > float64(h-1) {
		sy = float64(h - 1)
	}
	x0, y0 := int(sx), int(sy)
	x1, y1 := x0+1, y0+1
	if x1 >= w {
		x1 = w - 1
	}
	if y1 >= h {
		y1 = h - 1
	}
	fx, fy := sx-float64(x0), sy-float64(y0)
	// Red depends on x only, green on y only: blend each independently.
	rx0 := float64(x0) * 255 / float64(w-1)
	rx1 := float64(x1) * 255 / float64(w-1)
	r := rx0 + (rx1-rx0)*fx
	gy0 := float64(y0) * 255 / float64(h-1)
	gy1 := float64(y1) * 255 / float64(h-1)
	g := gy0 + (gy1-gy0)*fy
	return [3]uint8{uint8(r + 0.5), uint8(g + 0.5), 0}
}

// alignmentPixel reads the RGB color at integer coordinates, clamped.
func alignmentPixel(img im.Image, x, y int) [3]uint8 {
	if x < 0 {
		x = 0
	}
	if x >= img.Width {
		x = img.Width - 1
	}
	if y < 0 {
		y = 0
	}
	if y >= img.Height {
		y = img.Height - 1
	}
	i := (y*img.Width + x) * 3
	return [3]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2]}
}

// colorDiff is the maximum absolute per-channel difference.
func colorDiff(a, b [3]uint8) int {
	d := 0
	for i := range a {
		if v := int(a[i]) - int(b[i]); v > d {
			d = v
		} else if -v > d {
			d = -v
		}
	}
	return d
}

var _ = testing.Short
