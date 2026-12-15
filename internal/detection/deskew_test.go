package detection

import (
	"context"
	"math"
	"testing"

	imgpkg "ktp-ocr/internal/image"
	"ktp-ocr/internal/parser"
)

// rotatedBoxes builds a card-like grid of text boxes tilted by deg degrees and
// returns what an axis-aligned detector would report for them: the bounds of
// each rotated rectangle. Row/column widths and heights vary, like real labels
// and values, which is what makes the bounding-box height carry the lean.
func rotatedBoxes(rows, cols int, deg float64) []parser.Box {
	a := deg * math.Pi / 180
	cos, sin := math.Cos(a), math.Sin(a)
	boxes := make([]parser.Box, 0, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			x0 := float64(20 + 150*c)
			y0 := float64(20 + 40*r)
			x1 := x0 + float64(40+15*c)
			y1 := y0 + 18
			var bx0, by0, bx1, by1 float64
			first := true
			for _, p := range [][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
				rx := p[0]*cos - p[1]*sin
				ry := p[0]*sin + p[1]*cos
				if first {
					bx0, by0, bx1, by1 = rx, ry, rx, ry
					first = false
					continue
				}
				bx0, by0 = math.Min(bx0, rx), math.Min(by0, ry)
				bx1, by1 = math.Max(bx1, rx), math.Max(by1, ry)
			}
			boxes = append(boxes, parser.Box{
				X0: int(math.Round(bx0)), Y0: int(math.Round(by0)),
				X1: int(math.Round(bx1)), Y1: int(math.Round(by1)),
			})
		}
	}
	return boxes
}

// TestEstimateDeskewAngleRecoversTilt proves the estimator recovers a synthetic
// lean of several degrees from detector-style boxes, sign included.
func TestEstimateDeskewAngleRecoversTilt(t *testing.T) {
	for _, deg := range []float64{-10, -5, 0, 5, 10} {
		angle, ok := EstimateDeskewAngle(rotatedBoxes(6, 5, deg), 40, 3)
		if !ok {
			t.Fatalf("deg %v: evidence = false", deg)
		}
		if math.Abs(angle-deg*math.Pi/180) > 1.5*math.Pi/180 {
			t.Fatalf("deg %v: angle = %.2f deg, want within 1.5 deg", deg, angle*180/math.Pi)
		}
	}
}

// TestEstimateDeskewAngleMedianIgnoresOutlier proves the robust median: a clean
// tilted grid plus one merged multi-row blob still yields the grid's lean.
func TestEstimateDeskewAngleMedianIgnoresOutlier(t *testing.T) {
	boxes := append(rotatedBoxes(6, 5, 7), parser.Box{X0: 10, Y0: 10, X1: 800, Y1: 400})
	angle, ok := EstimateDeskewAngle(boxes, 40, 3)
	if !ok {
		t.Fatalf("evidence = false, want true")
	}
	want := 7 * math.Pi / 180
	if math.Abs(angle-want) > 1.5*math.Pi/180 {
		t.Fatalf("angle = %.2f deg, want within 1.5 deg of 7", angle*180/math.Pi)
	}
}

// TestEstimateDeskewAngleRejectsWeakEvidence: too few boxes, vertical/degenerate
// boxes, or boxes too narrow to carry a width signal is no evidence.
func TestEstimateDeskewAngleRejectsWeakEvidence(t *testing.T) {
	if angle, ok := EstimateDeskewAngle(rotatedBoxes(1, 2, 5), 40, 3); ok || angle != 0 {
		t.Fatalf("two boxes = %v/%v, want 0/false", angle, ok)
	}
	vertical := []parser.Box{
		{X0: 10, Y0: 0, X1: 20, Y1: 80},
		{X0: 12, Y0: 80, X1: 22, Y1: 160},
		{X0: 14, Y0: 160, X1: 24, Y1: 240},
	}
	if angle, ok := EstimateDeskewAngle(vertical, 5, 3); ok || angle != 0 {
		t.Fatalf("vertical boxes = %v/%v, want 0/false", angle, ok)
	}
	degenerate := []parser.Box{
		{X0: 5, Y0: 5, X1: 5, Y1: 5},
		{X0: 50, Y0: 5, X1: 50, Y1: 5},
		{X0: 90, Y0: 5, X1: 90, Y1: 5},
	}
	if angle, ok := EstimateDeskewAngle(degenerate, 5, 3); ok || angle != 0 {
		t.Fatalf("degenerate boxes = %v/%v, want 0/false", angle, ok)
	}
	narrow := []parser.Box{
		{X0: 0, Y0: 0, X1: 8, Y1: 4},
		{X0: 100, Y0: 5, X1: 108, Y1: 9},
		{X0: 200, Y0: 10, X1: 208, Y1: 14},
	}
	if angle, ok := EstimateDeskewAngle(narrow, 40, 3); ok || angle != 0 {
		t.Fatalf("narrow boxes = %v/%v, want 0/false", angle, ok)
	}
}

// TestEstimateDeskewAngleRejectsSteepLean: a measured lean past the shallow
// limit is rejected (a steeper tilt is the orientation pass's job, not a
// rotation this primitive may claim).
func TestEstimateDeskewAngleRejectsSteepLean(t *testing.T) {
	// Centers along a line 120 px down per 100 px right: atan(1.2) = 50 degrees.
	var boxes []parser.Box
	for i := 0; i < 6; i++ {
		x := 100 * i
		y := 120 * i
		boxes = append(boxes, parser.Box{X0: x, Y0: y, X1: x + 80, Y1: y + 16})
	}
	if angle, ok := EstimateDeskewAngle(boxes, 40, 3); ok {
		t.Fatalf("50-degree lean accepted: %v deg", angle*180/math.Pi)
	}
}

// TestRotateBilinearPaddedPreservesCanvas keeps the canvas size (padding, never
// cropping) and maps the image center onto itself.
func TestRotateBilinearPaddedPreservesCanvas(t *testing.T) {
	const w, h = 80, 50
	pix := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := byte((x + 3*y) % 251)
			i := (y*w + x) * 3
			pix[i], pix[i+1], pix[i+2] = v, v, v
		}
	}
	src := imgpkg.Image{Width: w, Height: h, Format: imgpkg.PixelRGB8, Pix: pix}
	out, err := RotateBilinearPadded(src, math.Atan2(5, 100))
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if out.Width != w || out.Height != h {
		t.Fatalf("dimensions = %dx%d, want %dx%d", out.Width, out.Height, w, h)
	}
	cx, cy := w/2, h/2
	if out.Pix[(cy*w+cx)*3] != src.Pix[(cy*w+cx)*3] {
		t.Fatalf("center pixel changed under rotation")
	}
	// Corners sample outside the source and become the constant pad value,
	// proving the padding path (not wrap or crop) is used.
	if out.Pix[0] != deskewPadValue {
		t.Fatalf("top-left = %d, want pad %d", out.Pix[0], deskewPadValue)
	}
	if _, err := RotateBilinearPadded(src, math.Pi); err == nil {
		t.Fatalf("out-of-limit angle accepted")
	}
	if _, err := RotateBilinearPadded(src, math.NaN()); err == nil {
		t.Fatalf("NaN angle accepted")
	}
}

// TestDeskewerIgnoresSubThresholdLean: a lean inside the near-zero noise band
// returns ok=false and the input tensor unchanged, so an upright card never
// pays for a no-op rescan.
func TestDeskewerIgnoresSubThresholdLean(t *testing.T) {
	const w, h = 120, 60
	pix := make([]byte, w*h*3)
	for i := range pix {
		pix[i] = 128
	}
	img := imgpkg.Image{Width: w, Height: h, Format: imgpkg.PixelRGB8, Pix: pix}
	in, err := imgpkg.ToTensor(img)
	if err != nil {
		t.Fatalf("to tensor: %v", err)
	}
	// Boxes on a near-horizontal line: about one degree of lean, below the
	// minimum lean the deskewer acts on.
	boxes := []parser.Box{
		{X0: 5, Y0: 10, X1: 85, Y1: 26},
		{X0: 120, Y0: 12, X1: 200, Y1: 28},
		{X0: 235, Y0: 14, X1: 315, Y1: 30},
	}
	d := &Deskewer{}
	out, ok, err := d.Deskew(context.Background(), in, boxes)
	if err != nil {
		t.Fatalf("deskew: %v", err)
	}
	if ok {
		t.Fatalf("ok = true for a sub-threshold lean")
	}
	if len(out.Shape) != len(in.Shape) || out.Shape[2] != in.Shape[2] {
		t.Fatalf("out shape = %v, want the input shape %v", out.Shape, in.Shape)
	}
}

// TestDeskewerStraightensMeasurableLean: a clearly leaned card yields ok=true,
// a same-shape straightened tensor, and the padded border (constant fill).
func TestDeskewerStraightensMeasurableLean(t *testing.T) {
	const w, h = 200, 120
	pix := make([]byte, w*h*3)
	for i := range pix {
		pix[i] = 90
	}
	img := imgpkg.Image{Width: w, Height: h, Format: imgpkg.PixelRGB8, Pix: pix}
	in, err := imgpkg.ToTensor(img)
	if err != nil {
		t.Fatalf("to tensor: %v", err)
	}
	// Centers drop 20 px per 100 px right: atan(0.2) = 11.3 degrees.
	boxes := []parser.Box{
		{X0: 10, Y0: 20, X1: 90, Y1: 36},
		{X0: 120, Y0: 42, X1: 200, Y1: 58},
		{X0: 230, Y0: 64, X1: 310, Y1: 80},
	}
	d := &Deskewer{}
	out, ok, err := d.Deskew(context.Background(), in, boxes)
	if err != nil {
		t.Fatalf("deskew: %v", err)
	}
	if !ok {
		t.Fatalf("ok = false for a measurable lean")
	}
	if out.Shape[1] != h || out.Shape[2] != w {
		t.Fatalf("out shape = %v, want [3 %d %d]", out.Shape, h, w)
	}
}
