package detection

import (
	"errors"
	"math"
	"testing"

	imgpkg "ktp-ocr/internal/image"
)

// tiltedStripeSource builds a fictitious white card with a red band whose top
// edge runs from (4,4) to (27,8) and is 8 px thick, matching the quad used in
// the crops below with a 2 px margin. Thin blue bands sit just outside the red
// band on both sides; a rectified crop must never sample them.
func tiltedStripeSource(w, h int) imgpkg.Image {
	src := imgpkg.Image{Width: w, Height: h, Format: imgpkg.PixelRGB8, Pix: make([]byte, w*h*3)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 3
			src.Pix[i], src.Pix[i+1], src.Pix[i+2] = 255, 255, 255
			top := 4 + 4*(float64(x)-4)/23
			rel := float64(y) - top
			switch {
			case rel >= -2 && rel < 6:
				src.Pix[i], src.Pix[i+1], src.Pix[i+2] = 220, 0, 0
			case (rel >= -4 && rel < -2) || (rel >= 6 && rel < 8):
				src.Pix[i], src.Pix[i+1], src.Pix[i+2] = 0, 0, 255
			}
		}
	}
	return src
}

func TestCropResizeQuadsRectifiesTiltedLine(t *testing.T) {
	src := tiltedStripeSource(32, 20)
	// The quad wraps only the tilted red band, sloping down to the right.
	q := Quad{{X: 4, Y: 4}, {X: 27, Y: 8}, {X: 27, Y: 12}, {X: 4, Y: 8}}
	tsr, boxes, err := CropResizeQuads(src, []Quad{q}, 48)
	if err != nil {
		t.Fatalf("CropResizeQuads: %v", err)
	}
	if len(tsr.Shape) != 4 || tsr.Shape[0] != 1 || tsr.Shape[1] != 3 || tsr.Shape[2] != 48 {
		t.Fatalf("shape = %v, want [1,3,48,W]", tsr.Shape)
	}
	if len(boxes) != 1 || boxes[0] != (Box{X0: 4, Y0: 4, X1: 27, Y1: 12}) {
		t.Fatalf("bounds = %+v", boxes)
	}
	// Every rectified row samples the red band at mid column: the quad was
	// straightened, not merely cropped axis-aligned (an axis crop would mix
	// in the white background above and below a tilted band).
	plane := 48 * tsr.Shape[3]
	for y := 0; y < 48; y++ {
		mid := y*tsr.Shape[3] + tsr.Shape[3]/2
		r := tsr.Data[2*plane+mid]
		b := tsr.Data[mid]
		if r < 0.4 || b > -0.6 {
			t.Fatalf("row %d red = %v blue = %v, want the red band", y, r, b)
		}
	}
}

func TestCropResizeQuadsKeepsOrderAndPadding(t *testing.T) {
	src := imgpkg.Image{Width: 40, Height: 50, Format: imgpkg.PixelRGB8, Pix: make([]byte, 40*50*3)}
	for i := range src.Pix {
		src.Pix[i] = 50
	}
	// Unsorted input: bottom quad first, narrower top quad second.
	quads := []Quad{
		{{X: 2, Y: 30}, {X: 38, Y: 30}, {X: 38, Y: 40}, {X: 2, Y: 40}},
		{{X: 5, Y: 2}, {X: 15, Y: 2}, {X: 15, Y: 12}, {X: 5, Y: 12}},
	}
	tsr, boxes, err := CropResizeQuads(src, quads, 48)
	if err != nil {
		t.Fatalf("CropResizeQuads: %v", err)
	}
	if boxes[0].Y0 > boxes[1].Y0 {
		t.Fatalf("rows not sorted top-to-bottom: %+v", boxes)
	}
	// The wide quad sets the batch width; padding after the narrow row's
	// crop must stay exactly 0.
	if tsr.Shape[3] != 173 {
		t.Fatalf("batch width = %d, want 173", tsr.Shape[3])
	}
	narrow := 48
	for c := 0; c < 3; c++ {
		for y := 0; y < 48; y++ {
			for x := narrow; x < tsr.Shape[3]; x++ {
				if v := tsr.Data[(c*48+y)*tsr.Shape[3]+x]; v != 0 {
					t.Fatalf("padding[%d,%d,%d] = %v, want 0", c, y, x, v)
				}
			}
		}
	}
}

func TestCropResizeQuadsErrors(t *testing.T) {
	src := tiltedStripeSource(32, 20)
	if _, _, err := CropResizeQuads(src, nil, 48); !errors.Is(err, ErrNoTextBoxes) {
		t.Fatalf("err = %v, want ErrNoTextBoxes", err)
	}
	if _, _, err := CropResizeQuads(imgpkg.Image{}, []Quad{{}}, 48); err == nil {
		t.Fatal("expected error for invalid source")
	}
	degenerate := Quad{{X: 1, Y: 1}, {X: 2, Y: 2}, {X: 3, Y: 3}, {X: 4, Y: 4}}
	if _, _, err := CropResizeQuads(src, []Quad{degenerate}, 48); err == nil {
		t.Fatal("expected error for degenerate quad")
	}
	far := Quad{{X: 100, Y: 100}, {X: 110, Y: 100}, {X: 110, Y: 110}, {X: 100, Y: 110}}
	if _, _, err := CropResizeQuads(src, []Quad{far}, 48); err == nil {
		t.Fatal("expected error for out-of-frame quad")
	}
}

func TestCropResizeQuadsClampsWide(t *testing.T) {
	src := imgpkg.Image{Width: 1000, Height: 10, Format: imgpkg.PixelRGB8, Pix: make([]byte, 1000*10*3)}
	q := Quad{{X: 0, Y: 0}, {X: 1000, Y: 0}, {X: 1000, Y: 8}, {X: 0, Y: 8}}
	tsr, _, err := CropResizeQuads(src, []Quad{q}, 48)
	if err != nil {
		t.Fatalf("CropResizeQuads: %v", err)
	}
	if tsr.Shape[3] != MaxRecWidth {
		t.Fatalf("batch width = %d, want %d", tsr.Shape[3], MaxRecWidth)
	}
	_ = math.Pi
}
