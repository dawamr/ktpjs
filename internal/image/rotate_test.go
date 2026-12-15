package image

import (
	"strings"
	"testing"
)

// rotateGray builds a 3x2 Gray8 image with distinct values so every
// destination pixel can be traced back to a source coordinate:
//
//	src (3 wide, 2 tall):
//	  1 2 3
//	  4 5 6
func rotateGray() Image {
	return Image{Width: 3, Height: 2, Format: PixelGray8, Pix: []uint8{1, 2, 3, 4, 5, 6}}
}

// assertPix compares the full pixel buffer and the dimensions/format.
func assertPix(t *testing.T, got, want Image) {
	t.Helper()
	if got.Width != want.Width || got.Height != want.Height || got.Format != want.Format {
		t.Fatalf("dst = %dx%d fmt %s, want %dx%d fmt %s",
			got.Width, got.Height, got.Format, want.Width, want.Height, want.Format)
	}
	if len(got.Pix) != len(want.Pix) {
		t.Fatalf("pix length = %d, want %d", len(got.Pix), len(want.Pix))
	}
	for i := range want.Pix {
		if got.Pix[i] != want.Pix[i] {
			t.Fatalf("pix[%d] = %d, want %d", i, got.Pix[i], want.Pix[i])
		}
	}
}

func TestRotate90CW(t *testing.T) {
	// Clockwise 90: new(x, y) = old(x_src = y, y_src = h-1-x), so the
	// left column of the source becomes the top row of the result.
	//   1 2 3      4 1
	//   4 5 6  ->  5 2
	//              6 3
	want := Image{Width: 2, Height: 3, Format: PixelGray8, Pix: []uint8{4, 1, 5, 2, 6, 3}}
	got, err := Rotate(rotateGray(), 90)
	if err != nil {
		t.Fatalf("Rotate(90): %v", err)
	}
	assertPix(t, got, want)
}

func TestRotate270CWIs90CCW(t *testing.T) {
	// Counter-clockwise 90: the top row becomes the left column.
	//   1 2 3      3 6
	//   4 5 6  ->  2 5
	//              1 4
	want := Image{Width: 2, Height: 3, Format: PixelGray8, Pix: []uint8{3, 6, 2, 5, 1, 4}}
	got, err := Rotate(rotateGray(), 270)
	if err != nil {
		t.Fatalf("Rotate(270): %v", err)
	}
	assertPix(t, got, want)

	// 270 is the inverse of 90: rotating back restores the source.
	back, err := Rotate(got, 90)
	if err != nil {
		t.Fatalf("Rotate(90) after 270: %v", err)
	}
	assertPix(t, back, rotateGray())
}

func TestRotate180(t *testing.T) {
	want := Image{Width: 3, Height: 2, Format: PixelGray8, Pix: []uint8{6, 5, 4, 3, 2, 1}}
	got, err := Rotate(rotateGray(), 180)
	if err != nil {
		t.Fatalf("Rotate(180): %v", err)
	}
	assertPix(t, got, want)

	if again, err := Rotate(got, 180); err != nil {
		t.Fatalf("Rotate(180) twice: %v", err)
	} else {
		assertPix(t, again, rotateGray())
	}
}

func TestRotate0And360AreIdentityCopies(t *testing.T) {
	src := rotateGray()
	for _, degrees := range []int{0, 360, -360} {
		got, err := Rotate(src, degrees)
		if err != nil {
			t.Fatalf("Rotate(%d): %v", degrees, err)
		}
		assertPix(t, got, src)
		if len(got.Pix) > 0 && &got.Pix[0] == &src.Pix[0] {
			t.Fatalf("Rotate(%d) aliased the source buffer", degrees)
		}
	}
}

func TestRotateCarriesEveryChannel(t *testing.T) {
	// 2x1 RGB8: two distinct colours. A 180 rotation must preserve the
	// R,G,B triplets together, not interleave channels.
	src := Image{Width: 2, Height: 1, Format: PixelRGB8, Pix: []uint8{10, 20, 30, 40, 50, 60}}
	want := Image{Width: 2, Height: 1, Format: PixelRGB8, Pix: []uint8{40, 50, 60, 10, 20, 30}}
	got, err := Rotate(src, 180)
	if err != nil {
		t.Fatalf("Rotate(180): %v", err)
	}
	assertPix(t, got, want)

	// 90 CW of a 2x1 becomes a 1x2 column: src(x,y) -> dst(srcH-1-y, x),
	// so the left pixel lands on top.
	wantCW := Image{Width: 1, Height: 2, Format: PixelRGB8, Pix: []uint8{10, 20, 30, 40, 50, 60}}
	gotCW, err := Rotate(src, 90)
	if err != nil {
		t.Fatalf("Rotate(90): %v", err)
	}
	assertPix(t, gotCW, wantCW)
}

func TestRotateSquareIsStable(t *testing.T) {
	// A 4x4 RGBA whose pixel (x, y) encodes its coordinates; a 90 CW then
	// 90 CCW returns the original, checkable per pixel.
	const w, h = 4, 4
	src := Image{Width: w, Height: h, Format: PixelRGBA8, Pix: make([]uint8, w*h*4)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			src.Pix[i] = uint8(x)
			src.Pix[i+1] = uint8(y)
			src.Pix[i+2] = uint8(x*16 + y)
			src.Pix[i+3] = 255
		}
	}
	cw, err := Rotate(src, 90)
	if err != nil {
		t.Fatalf("Rotate(90): %v", err)
	}
	ccw, err := Rotate(cw, 270)
	if err != nil {
		t.Fatalf("Rotate(270): %v", err)
	}
	assertPix(t, ccw, src)
}

func TestRotateRejectsInvalidAngle(t *testing.T) {
	src := rotateGray()
	for _, degrees := range []int{45, 1, 89, 91, 44, -45, 100} {
		if _, err := Rotate(src, degrees); err == nil {
			t.Errorf("Rotate(%d) = nil error, want rejection", degrees)
		} else if !strings.Contains(err.Error(), "multiple of 90") {
			t.Errorf("Rotate(%d) error = %q, want a multiple-of-90 message", degrees, err)
		}
	}
}

func TestRotateRejectsInvalidSource(t *testing.T) {
	cases := map[string]Image{
		"empty":          {Width: 0, Height: 1, Format: PixelGray8},
		"bad format":     {Width: 1, Height: 1, Format: 0, Pix: []uint8{0}},
		"wrong pix len":  {Width: 2, Height: 2, Format: PixelGray8, Pix: []uint8{1, 2, 3}},
		"negative side":  {Width: -1, Height: 1, Format: PixelGray8},
		"too big a side": {Width: MaxDimension + 1, Height: 1, Format: PixelGray8},
	}
	for name, src := range cases {
		if _, err := Rotate(src, 90); err == nil {
			t.Errorf("%s: Rotate = nil error, want rejection", name)
		}
	}
}

func TestRotateOutputWithinBudget(t *testing.T) {
	// The output must fit the same dimension/byte budget as resize; a source
	// that is valid but whose rotation is unchanged in size always fits, so
	// the test asserts the budget contract via a normal rotation.
	src := gray(t, 7, 5)
	got, err := Rotate(src, 90)
	if err != nil {
		t.Fatalf("Rotate(90): %v", err)
	}
	if len(got.Pix) != len(src.Pix) {
		t.Fatalf("rotated len = %d, want %d", len(got.Pix), len(src.Pix))
	}
}

func TestRotateDeterministic(t *testing.T) {
	src := gray(t, 9, 4)
	a, err := Rotate(src, 270)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	b, err := Rotate(src, 270)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	assertPix(t, a, b)
}

func TestRotateEquivalentAngles(t *testing.T) {
	// -90 == 270, 450 == 90, 720 == 0; equivalent angles must produce
	// identical buffers.
	src := rotateGray()
	cases := []struct{ a, b int }{{-90, 270}, {450, 90}, {720, 0}, {-180, 180}, {-270, 90}}
	for _, c := range cases {
		got, err := Rotate(src, c.a)
		if err != nil {
			t.Fatalf("Rotate(%d): %v", c.a, err)
		}
		want, err := Rotate(src, c.b)
		if err != nil {
			t.Fatalf("Rotate(%d): %v", c.b, err)
		}
		assertPix(t, got, want)
	}
}
