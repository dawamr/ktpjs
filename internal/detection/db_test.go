package detection

import (
	"errors"
	"math"
	"testing"

	"ktp-ocr/internal/pipeline"
)

// probTensor builds a [1,1,H,W] tensor from a row-major probability map.
func probTensor(p [][]float64) pipeline.Tensor {
	h := len(p)
	w := len(p[0])
	data := make([]float32, 0, h*w)
	for _, row := range p {
		for _, v := range row {
			data = append(data, float32(v))
		}
	}
	return pipeline.Tensor{Shape: []int{1, 1, h, w}, Data: data}
}

func blankProb(h, w int) [][]float64 {
	p := make([][]float64, h)
	for i := range p {
		p[i] = make([]float64, w)
	}
	return p
}

func fillRect(p [][]float64, y0, y1, x0, x1 int, v float64) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			p[y][x] = v
		}
	}
}

func TestBoxesFindsTwoSeparatedRectangles(t *testing.T) {
	p := blankProb(32, 32)
	fillRect(p, 2, 8, 2, 10, 0.9)
	fillRect(p, 20, 26, 20, 30, 0.9)
	boxes, err := Boxes(probTensor(p), 32, 32, DefaultDBParams())
	if err != nil {
		t.Fatalf("Boxes: %v", err)
	}
	if len(boxes) != 2 {
		t.Fatalf("got %d boxes, want 2: %v", len(boxes), boxes)
	}
	contains := func(b Box, y, x int) bool {
		return b.Y0 <= y && y < b.Y1 && b.X0 <= x && x < b.X1
	}
	if !contains(boxes[0], 4, 5) || !contains(boxes[0], 3, 9) {
		t.Fatalf("box %v does not cover first rectangle", boxes[0])
	}
	if !contains(boxes[1], 22, 24) || !contains(boxes[1], 21, 29) {
		t.Fatalf("box %v does not cover second rectangle", boxes[1])
	}
}

func TestBoxesDropsLowScoreComponent(t *testing.T) {
	p := blankProb(16, 16)
	fillRect(p, 4, 8, 4, 10, 0.4) // above Thresh, below BoxThresh
	if _, err := Boxes(probTensor(p), 16, 16, DefaultDBParams()); !errors.Is(err, ErrNoTextBoxes) {
		t.Fatalf("err = %v, want ErrNoTextBoxes", err)
	}
}

func TestBoxesDropsTinyComponent(t *testing.T) {
	p := blankProb(16, 16)
	fillRect(p, 4, 6, 4, 6, 0.9) // 2x2, below MinSize 3
	if _, err := Boxes(probTensor(p), 16, 16, DefaultDBParams()); !errors.Is(err, ErrNoTextBoxes) {
		t.Fatalf("err = %v, want ErrNoTextBoxes", err)
	}
}

func TestBoxesUnclipGrowsByDelta(t *testing.T) {
	p := blankProb(32, 32)
	fillRect(p, 10, 20, 10, 20, 0.9) // 10x10
	boxes, err := Boxes(probTensor(p), 32, 32, DefaultDBParams())
	if err != nil {
		t.Fatalf("Boxes: %v", err)
	}
	if len(boxes) != 1 {
		t.Fatalf("got %d boxes, want 1", len(boxes))
	}
	// area=100, perimeter=40, delta = 1.6*100/40 = 4.
	want := Box{X0: 6, Y0: 6, X1: 24, Y1: 24}
	if boxes[0] != want {
		t.Fatalf("box = %+v, want %+v", boxes[0], want)
	}
}

func TestBoxesClampToBounds(t *testing.T) {
	p := blankProb(16, 16)
	fillRect(p, 0, 4, 12, 16, 0.9)
	boxes, err := Boxes(probTensor(p), 16, 16, DefaultDBParams())
	if err != nil {
		t.Fatalf("Boxes: %v", err)
	}
	if len(boxes) != 1 {
		t.Fatalf("got %d boxes, want 1", len(boxes))
	}
	b := boxes[0]
	if b.X0 < 0 || b.Y0 < 0 || b.X1 > 16 || b.Y1 > 16 {
		t.Fatalf("box %+v out of bounds", b)
	}
	if b.X1 != 16 || b.Y0 != 0 {
		t.Fatalf("box %+v not clamped to top-right edge", b)
	}
}

func TestBoxesMalformedShape(t *testing.T) {
	for _, tsr := range []pipeline.Tensor{
		{Shape: []int{3, 8, 8}, Data: make([]float32, 3*8*8)},
		{Shape: []int{1, 1, 0, 8}, Data: nil},
		{Shape: []int{1, 1, 8, 8}, Data: make([]float32, 10)},
	} {
		if _, err := Boxes(tsr, 8, 8, DefaultDBParams()); err == nil {
			t.Fatalf("Boxes(%v): expected error", tsr.Shape)
		}
	}
}

func TestBoxesSizeMismatch(t *testing.T) {
	p := blankProb(8, 8)
	fillRect(p, 2, 4, 2, 4, 0.9)
	// prob dims 8x8 but declared image 16x16: valid scaling case, must not error.
	if _, err := Boxes(probTensor(p), 16, 16, DefaultDBParams()); err != nil {
		t.Fatalf("Boxes scaled: %v", err)
	}
	// zero-dimension width/height must error.
	if _, err := Boxes(probTensor(p), 0, 16, DefaultDBParams()); err == nil {
		t.Fatal("expected error for zero width")
	}
}

func TestDefaultDBParams(t *testing.T) {
	p := DefaultDBParams()
	if p.Thresh != 0.3 || p.BoxThresh != 0.5 || p.UnclipRatio != 1.6 || p.MinSize != 3 || p.MaxBoxes != 1000 {
		t.Fatalf("params = %+v", p)
	}
}

func TestBoxesRejectsMaxBoxes(t *testing.T) {
	if _, err := Boxes(probTensor(blankProb(8, 8)), 8, 8, DBParams{MaxBoxes: 0}); err == nil {
		t.Fatal("expected error for MaxBoxes 0")
	}
}

func TestBoxesCapsComponentCount(t *testing.T) {
	// 8x8 grid of 4x4 rects (64 components), capped at MaxBoxes 10.
	p := blankProb(64, 64)
	for by := 0; by < 8; by++ {
		for bx := 0; bx < 8; bx++ {
			fillRect(p, by*8+2, by*8+6, bx*8+2, bx*8+6, 0.9)
		}
	}
	params := DefaultDBParams()
	params.MaxBoxes = 10
	boxes, err := Boxes(probTensor(p), 64, 64, params)
	if err != nil {
		t.Fatalf("Boxes: %v", err)
	}
	if len(boxes) != 10 {
		t.Fatalf("got %d boxes, want 10 (MaxBoxes cap)", len(boxes))
	}
	// Deterministic: same input, same boxes.
	boxes2, err := Boxes(probTensor(p), 64, 64, params)
	if err != nil {
		t.Fatalf("Boxes second run: %v", err)
	}
	for i := range boxes {
		if boxes[i] != boxes2[i] {
			t.Fatalf("box %d differs across runs: %+v vs %+v", i, boxes[i], boxes2[i])
		}
	}
}

func TestBoxesRejectsNonFinite(t *testing.T) {
	p := blankProb(8, 8)
	fillRect(p, 2, 4, 2, 4, 0.9)
	p[3][3] = math.Inf(1)
	if _, err := Boxes(probTensor(p), 8, 8, DefaultDBParams()); err == nil {
		t.Fatal("expected error for +Inf probability")
	}
	p[3][3] = math.NaN()
	if _, err := Boxes(probTensor(p), 8, 8, DefaultDBParams()); err == nil {
		t.Fatal("expected error for NaN probability")
	}
}

func TestBoxesThreshControlsBridge(t *testing.T) {
	// Two 0.9 rects joined by a 0.35 bridge: one component at Thresh 0.3,
	// two at Thresh 0.5.
	p := blankProb(16, 32)
	fillRect(p, 4, 12, 2, 8, 0.9)
	fillRect(p, 4, 12, 14, 20, 0.9)
	fillRect(p, 8, 9, 8, 14, 0.35)
	low := DefaultDBParams()
	boxes, err := Boxes(probTensor(p), 32, 16, low)
	if err != nil {
		t.Fatalf("Boxes thresh 0.3: %v", err)
	}
	if len(boxes) != 1 {
		t.Fatalf("thresh 0.3: got %d boxes, want 1 (bridge connects)", len(boxes))
	}
	high := DefaultDBParams()
	high.Thresh = 0.5
	boxes, err = Boxes(probTensor(p), 32, 16, high)
	if err != nil {
		t.Fatalf("Boxes thresh 0.5: %v", err)
	}
	if len(boxes) != 2 {
		t.Fatalf("thresh 0.5: got %d boxes, want 2 (bridge dropped)", len(boxes))
	}
}

// Guard against NaN leaking through the unclip math on degenerate boxes.
func TestBoxesFiniteOutput(t *testing.T) {
	p := blankProb(16, 16)
	fillRect(p, 3, 8, 3, 8, 0.9)
	boxes, err := Boxes(probTensor(p), 16, 16, DefaultDBParams())
	if err != nil {
		t.Fatalf("Boxes: %v", err)
	}
	for _, b := range boxes {
		if b.X0 < 0 || b.Y0 < 0 || b.X1 <= b.X0 || b.Y1 <= b.Y0 ||
			b.X1 > 16 || b.Y1 > 16 {
			t.Fatalf("degenerate box %+v", b)
		}
	}
}
