package image

import (
	"testing"
)

func rgbImg(w, h int, fill func(x, y int) [3]uint8) Image {
	img := Image{Width: w, Height: h, Format: PixelRGB8, Pix: make([]uint8, w*h*3)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := fill(x, y)
			i := (y*w + x) * 3
			img.Pix[i] = c[0]
			img.Pix[i+1] = c[1]
			img.Pix[i+2] = c[2]
		}
	}
	return img
}

func TestCropExtractsPixels(t *testing.T) {
	src := rgbImg(4, 3, func(x, y int) [3]uint8 {
		return [3]uint8{uint8(x), uint8(y), 7}
	})
	got, err := Crop(src, Box{X0: 1, Y0: 0, X1: 3, Y1: 2})
	if err != nil {
		t.Fatalf("Crop: %v", err)
	}
	if got.Width != 2 || got.Height != 2 {
		t.Fatalf("got %dx%d, want 2x2", got.Width, got.Height)
	}
	want := []uint8{
		1, 0, 7, // (1,0)
		2, 0, 7, // (2,0)
		1, 1, 7, // (1,1)
		2, 1, 7, // (2,1)
	}
	for i := range want {
		if got.Pix[i] != want[i] {
			t.Fatalf("pix[%d] = %d, want %d", i, got.Pix[i], want[i])
		}
	}
}

func TestCropClampsToBounds(t *testing.T) {
	src := rgbImg(4, 3, func(x, y int) [3]uint8 { return [3]uint8{9, 9, 9} })
	got, err := Crop(src, Box{X0: -5, Y0: -5, X1: 100, Y1: 100})
	if err != nil {
		t.Fatalf("Crop: %v", err)
	}
	if got.Width != 4 || got.Height != 3 {
		t.Fatalf("clamped %dx%d, want 4x3", got.Width, got.Height)
	}
}

func TestCropRejectsOutOfBounds(t *testing.T) {
	src := rgbImg(4, 3, func(x, y int) [3]uint8 { return [3]uint8{0, 0, 0} })
	for _, box := range []Box{
		{X0: 5, Y0: 5, X1: 6, Y1: 6},
		{X0: 0, Y0: 5, X1: 2, Y1: 8},
		{X0: 2, Y0: 0, X1: 2, Y1: 2},
		{X0: 3, Y0: 0, X1: 1, Y1: 2},
	} {
		if _, err := Crop(src, box); err == nil {
			t.Fatalf("Crop(%v): expected error", box)
		}
	}
}

func TestCropRejectsInvalidSource(t *testing.T) {
	var src Image
	if _, err := Crop(src, Box{X0: 0, Y0: 0, X1: 1, Y1: 1}); err == nil {
		t.Fatal("expected error for invalid source")
	}
}
