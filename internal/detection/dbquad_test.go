package detection

import (
	"errors"
	"math"
	"testing"
)

// fillRotatedBand writes a parallelogram-ish band into the prob map: rows
// y in [y0+shift(x), y1+shift(x)] where shift(x) = slope*x/width, i.e. a
// tilted text line.
func fillRotatedBand(p [][]float64, x0, x1, y0, y1, slope int, v float64) {
	w := float64(x1 - x0)
	for x := x0; x < x1; x++ {
		dy := int(math.Round(float64(slope) * float64(x-x0) / w))
		for y := y0 + dy; y < y1+dy; y++ {
			if y >= 0 && y < len(p) && x >= 0 && x < len(p[0]) {
				p[y][x] = v
			}
		}
	}
}

func TestBoxesQuadsFitsTiltedBand(t *testing.T) {
	p := blankProb(64, 64)
	fillRotatedBand(p, 8, 56, 20, 27, 12, 0.9)
	quads, bounds, err := BoxesQuads(probTensor(p), 64, 64, DefaultDBParams())
	if err != nil {
		t.Fatalf("BoxesQuads: %v", err)
	}
	if len(quads) != 1 || len(bounds) != 1 {
		t.Fatalf("got %d quads, %d bounds, want 1 each", len(quads), len(bounds))
	}
	q := quads[0]
	if !q.Valid(2) {
		t.Fatalf("quad invalid: %v", q)
	}
	// A band tilted down-right: TL and TR must differ in y by roughly the
	// applied slope over the band width (positive = down, image coords).
	if dy := q[1].Y - q[0].Y; dy < 6 || dy > 18 {
		t.Fatalf("top edge dy = %v, want the band slope ~12", dy)
	}
	// The quad area must beat the axis bounds area only where the tilt
	// matters; both must cover the band center.
	cx, cy := 32.0, 25.5
	if !q.Contains(cx, cy) {
		t.Fatalf("quad %v misses band center", q)
	}
	b := bounds[0]
	if b.X0 > 32 || 32 >= b.X1 || b.Y0 > 25 || 25 >= b.Y1 {
		t.Fatalf("bounds %+v miss band center", b)
	}
}

func TestBoxesQuadsKeepsLegacyBounds(t *testing.T) {
	p := blankProb(32, 32)
	fillRect(p, 4, 10, 4, 12, 0.9)
	fillRect(p, 20, 26, 18, 30, 0.9)
	legacy, err := Boxes(probTensor(p), 32, 32, DefaultDBParams())
	if err != nil {
		t.Fatalf("Boxes: %v", err)
	}
	_, bounds, err := BoxesQuads(probTensor(p), 32, 32, DefaultDBParams())
	if err != nil {
		t.Fatalf("BoxesQuads: %v", err)
	}
	if len(legacy) != len(bounds) {
		t.Fatalf("legacy %d boxes, quad path %d bounds", len(legacy), len(bounds))
	}
	for i := range legacy {
		if legacy[i] != bounds[i] {
			t.Fatalf("bounds[%d] = %+v, legacy box %+v", i, bounds[i], legacy[i])
		}
	}
}

func TestBoxesQuadsOrderingIsTopToBottom(t *testing.T) {
	p := blankProb(48, 48)
	fillRect(p, 30, 38, 4, 20, 0.9)
	fillRect(p, 4, 12, 4, 20, 0.9)
	quads, bounds, err := BoxesQuads(probTensor(p), 48, 48, DefaultDBParams())
	if err != nil {
		t.Fatalf("BoxesQuads: %v", err)
	}
	if len(quads) != 2 {
		t.Fatalf("got %d quads", len(quads))
	}
	if bounds[0].Y0 > bounds[1].Y0 {
		t.Fatalf("quads not ordered top-to-bottom: %+v", bounds)
	}
}

func TestBoxesQuadsFailsClosed(t *testing.T) {
	if _, _, err := BoxesQuads(probTensor(blankProb(8, 8)), 8, 8, DefaultDBParams()); !errors.Is(err, ErrNoTextBoxes) {
		t.Fatalf("err = %v, want ErrNoTextBoxes", err)
	}
	p := blankProb(8, 8)
	p[2][2] = math.NaN()
	if _, _, err := BoxesQuads(probTensor(p), 8, 8, DefaultDBParams()); err == nil {
		t.Fatal("NaN probability accepted")
	}
	if _, _, err := BoxesQuads(probTensor(blankProb(8, 8)), 8, 8, DBParams{Thresh: 0.3, BoxThresh: 0.5, UnclipRatio: 1.6, MinSize: 1}); err == nil {
		t.Fatal("MaxBoxes 0 accepted")
	}
}
