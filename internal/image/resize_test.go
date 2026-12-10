package image

import (
	"testing"
)

// gray builds a Width x Height Gray8 image where pixel (x, y) has the value
// y*100+x, giving every pixel a distinct value for mapping assertions.
func gray(t *testing.T, w, h int) Image {
	t.Helper()
	im := Image{Width: w, Height: h, Format: PixelGray8, Pix: make([]uint8, w*h)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Pix[y*w+x] = uint8(y*100 + x)
		}
	}
	return im
}

func TestResizeNearestIdentity(t *testing.T) {
	src := gray(t, 3, 2)
	dst, err := ResizeNearest(src, 3, 2)
	if err != nil {
		t.Fatalf("ResizeNearest: %v", err)
	}
	if dst.Width != 3 || dst.Height != 2 || dst.Format != PixelGray8 {
		t.Fatalf("dst = %dx%d fmt %d", dst.Width, dst.Height, dst.Format)
	}
	for i := range src.Pix {
		if dst.Pix[i] != src.Pix[i] {
			t.Fatalf("pixel %d = %d, want %d", i, dst.Pix[i], src.Pix[i])
		}
	}
}

func TestResizeNearestPixelCenterMapping(t *testing.T) {
	// 4x1 -> 2x1: source center for dst x is floor((x+0.5)*4/2) = 2x+1,
	// so dst samples source columns 1 and 3.
	src := Image{Width: 4, Height: 1, Format: PixelGray8, Pix: []uint8{10, 20, 30, 40}}
	dst, err := ResizeNearest(src, 2, 1)
	if err != nil {
		t.Fatalf("ResizeNearest: %v", err)
	}
	want := []uint8{20, 40}
	for i := range want {
		if dst.Pix[i] != want[i] {
			t.Fatalf("dst.Pix[%d] = %d, want %d", i, dst.Pix[i], want[i])
		}
	}
}

func TestResizeNearestUpscaleDeterministic(t *testing.T) {
	// 2x1 -> 4x1: dst x maps to source floor((x+0.5)*2/4) = 0,0,1,1.
	src := Image{Width: 2, Height: 1, Format: PixelGray8, Pix: []uint8{7, 9}}
	dst, err := ResizeNearest(src, 4, 1)
	if err != nil {
		t.Fatalf("ResizeNearest: %v", err)
	}
	want := []uint8{7, 7, 9, 9}
	for i := range want {
		if dst.Pix[i] != want[i] {
			t.Fatalf("dst.Pix[%d] = %d, want %d", i, dst.Pix[i], want[i])
		}
	}
}

func TestResizeNearestOneByOne(t *testing.T) {
	src := gray(t, 1, 1)
	dst, err := ResizeNearest(src, 1, 1)
	if err != nil {
		t.Fatalf("ResizeNearest: %v", err)
	}
	if dst.Pix[0] != src.Pix[0] {
		t.Fatalf("1x1 resize changed value: %d != %d", dst.Pix[0], src.Pix[0])
	}
}

func TestResizeNearestNonSquareRGB(t *testing.T) {
	src := Image{Width: 2, Height: 2, Format: PixelRGB8,
		Pix: []uint8{
			1, 2, 3, 4, 5, 6,
			7, 8, 9, 10, 11, 12,
		}}
	dst, err := ResizeNearest(src, 1, 2)
	if err != nil {
		t.Fatalf("ResizeNearest: %v", err)
	}
	if dst.Width != 1 || dst.Height != 2 || len(dst.Pix) != 6 {
		t.Fatalf("dst = %dx%d len %d", dst.Width, dst.Height, len(dst.Pix))
	}
	// Pixel-center mapping from 2 columns to 1 selects source x=1.
	want := []uint8{4, 5, 6, 10, 11, 12}
	for i := range want {
		if dst.Pix[i] != want[i] {
			t.Fatalf("dst.Pix[%d] = %d, want %d", i, dst.Pix[i], want[i])
		}
	}
}

func TestResizeNearestDeterministic(t *testing.T) {
	src := gray(t, 17, 13)
	a, err := ResizeNearest(src, 31, 7)
	if err != nil {
		t.Fatalf("ResizeNearest: %v", err)
	}
	b, err := ResizeNearest(src, 31, 7)
	if err != nil {
		t.Fatalf("ResizeNearest second: %v", err)
	}
	if len(a.Pix) != len(b.Pix) {
		t.Fatalf("length mismatch: %d vs %d", len(a.Pix), len(b.Pix))
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			t.Fatalf("non-deterministic at %d: %d vs %d", i, a.Pix[i], b.Pix[i])
		}
	}
}

func TestResizeNearestErrors(t *testing.T) {
	src := gray(t, 2, 2)
	if _, err := ResizeNearest(src, 0, 2); err == nil {
		t.Error("zero width: expected error")
	}
	if _, err := ResizeNearest(src, 2, 0); err == nil {
		t.Error("zero height: expected error")
	}
	if _, err := ResizeNearest(src, -1, 2); err == nil {
		t.Error("negative width: expected error")
	}
	if _, err := ResizeNearest(src, 2, MaxDimension+1); err == nil {
		t.Error("oversized height: expected error")
	}
	if err := src.Validate(); err != nil {
		t.Fatalf("src invalid: %v", err)
	}
}

func TestResizeNearestHugeOutputRefused(t *testing.T) {
	// A 1x1 source asked for a MaxDimension x MaxDimension output must error
	// instead of allocating unbounded memory. A 256M pixel RGB8 buffer is
	// 768 MB, so the implementation must bound total output bytes, not only
	// each side.
	src := Image{Width: 1, Height: 1, Format: PixelRGB8, Pix: []uint8{0, 0, 0}}
	if _, err := ResizeNearest(src, MaxDimension, MaxDimension); err == nil {
		t.Error("max-dimension square output: expected error, got nil")
	}
}
