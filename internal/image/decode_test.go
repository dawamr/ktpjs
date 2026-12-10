package image

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func encodePNG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, m); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func encodeJPEG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, m, nil); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestDecodePNG(t *testing.T) {
	// Solid opaque red: every decoded pixel must be RGB (255, 0, 0).
	data := encodePNG(t, 3, 2, color.RGBA{R: 255, A: 255})
	im, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if im.Width != 3 || im.Height != 2 {
		t.Fatalf("size = %dx%d, want 3x2", im.Width, im.Height)
	}
	if im.Format != PixelRGB8 {
		t.Fatalf("format = %d, want PixelRGB8", im.Format)
	}
	if len(im.Pix) != 3*2*3 {
		t.Fatalf("len(Pix) = %d, want 18", len(im.Pix))
	}
	for i := 0; i < len(im.Pix); i += 3 {
		if im.Pix[i] != 255 || im.Pix[i+1] != 0 || im.Pix[i+2] != 0 {
			t.Fatalf("pixel %d = %v, want [255 0 0]", i/3, im.Pix[i:i+3])
		}
	}
}

func TestDecodePNGAlphaDropsAlpha(t *testing.T) {
	// Alpha composites over black: fully transparent black stays black, and
	// the output remains tightly packed RGB8 with no alpha channel.
	data := encodePNG(t, 1, 1, color.RGBA{R: 255, G: 0, B: 0, A: 0})
	im, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if im.Format != PixelRGB8 {
		t.Fatalf("format = %d, want PixelRGB8", im.Format)
	}
	if len(im.Pix) != 3 {
		t.Fatalf("len(Pix) = %d, want 3", len(im.Pix))
	}
}

func TestDecodeJPEG(t *testing.T) {
	data := encodeJPEG(t, 2, 2, color.RGBA{R: 0, G: 0, B: 0, A: 255})
	im, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if im.Width != 2 || im.Height != 2 {
		t.Fatalf("size = %dx%d, want 2x2", im.Width, im.Height)
	}
	if im.Format != PixelRGB8 {
		t.Fatalf("format = %d, want PixelRGB8", im.Format)
	}
	// JPEG is lossy: only assert rough darkness for a solid black source.
	for i, v := range im.Pix {
		if v > 64 {
			t.Fatalf("pixel byte %d = %d, want dark (<64)", i, v)
		}
	}
}

func TestDecodeValidatesOutput(t *testing.T) {
	// A decodable image must always pass Validate: Decode output is
	// guaranteed tightly packed RGB8.
	data := encodePNG(t, 4, 5, color.RGBA{G: 255, A: 255})
	im, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := im.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}
