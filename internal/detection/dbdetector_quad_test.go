package detection

import (
	"context"
	"testing"

	"ktp-ocr/internal/pipeline"
)

// tiltedBandProb returns a prob map with a band whose rows drift down to the
// right: y in [y0+dy(x), y1+dy(x)) where dy(x) = slope*(x-x0)/(x1-x0).
func tiltedBandProb(h, w int, x0, x1, y0, y1 int, slope float64) pipeline.Tensor {
	data := make([]float32, h*w)
	for x := x0; x < x1; x++ {
		dy := int(slope*float64(x-x0)/float64(x1-x0) + 0.5)
		for y := y0 + dy; y < y1+dy; y++ {
			if y >= 0 && y < h {
				data[y*w+x] = 0.9
			}
		}
	}
	return pipeline.Tensor{Shape: []int{1, 1, h, w}, Data: data}
}

// tiltedBandInput builds the [3,H,W] input whose dark line matches the prob
// band: 0.75 on the band, 0.25 elsewhere.
func tiltedBandInput(h, w int, x0, x1, y0, y1 int, slope float64) pipeline.Tensor {
	prob := tiltedBandProb(h, w, x0, x1, y0, y1, slope)
	data := make([]float32, 3*h*w)
	for c := 0; c < 3; c++ {
		base := c * h * w
		for i := 0; i < h*w; i++ {
			if prob.Data[i] > 0 {
				data[base+i] = 0.75
			} else {
				data[base+i] = 0.25
			}
		}
	}
	return pipeline.Tensor{Shape: []int{3, h, w}, Data: data}
}

func TestDBDetectorQuadPathKeepsLegacyBoxes(t *testing.T) {
	h, w := 32, 64
	ff := &fakeForward{prob: probWithRect(h, w, 4, 4, 60, 12)}
	legacy := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	quad := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48, UseQuads: true}
	in := inputTensor(h, w, 4, 4, 60, 12)
	tsrLegacy, boxesLegacy, err := legacy.Detect(context.Background(), in)
	if err != nil {
		t.Fatalf("legacy Detect: %v", err)
	}
	tsrQuad, boxesQuad, err := quad.Detect(context.Background(), in)
	if err != nil {
		t.Fatalf("quad Detect: %v", err)
	}
	if len(boxesLegacy) != len(boxesQuad) {
		t.Fatalf("legacy %d boxes, quad %d", len(boxesLegacy), len(boxesQuad))
	}
	for i := range boxesLegacy {
		if boxesLegacy[i] != boxesQuad[i] {
			t.Fatalf("box[%d] = %+v, legacy %+v", i, boxesQuad[i], boxesLegacy[i])
		}
	}
	if len(tsrQuad.Shape) != 4 || tsrQuad.Shape[0] != len(boxesQuad) ||
		tsrQuad.Shape[1] != 3 || tsrQuad.Shape[2] != 48 {
		t.Fatalf("quad tensor shape = %v, want [%d,3,48,W]", tsrQuad.Shape, len(boxesQuad))
	}
	if err := tsrQuad.Validate(); err != nil {
		t.Fatalf("quad tensor invalid: %v", err)
	}
	_ = tsrLegacy
}

func TestDBDetectorQuadPathRectifiesTiltedLine(t *testing.T) {
	h, w := 64, 96
	prob := tiltedBandProb(h, w, 8, 88, 20, 26, 10)
	ff := &fakeForward{prob: prob}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48, UseQuads: true}
	tsr, boxes, err := det.Detect(context.Background(), tiltedBandInput(h, w, 8, 88, 20, 26, 10))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(boxes) != 1 {
		t.Fatalf("boxes = %d, want 1", len(boxes))
	}
	// The rectified crop is a horizontal band: the dark run's center sits at
	// the same row in every interior column. An axis-aligned crop would keep
	// the tilt and drift the center by ~30 rows across the width.
	width := tsr.Shape[3]
	plane := 48 * width
	lo, hi := width/5, 4*width/5
	ref := -1
	length := 0
	for x := lo; x < hi; x++ {
		first, last := -1, -1
		for y := 0; y < 48; y++ {
			if tsr.Data[2*plane+y*width+x] > 0 {
				if first < 0 {
					first = y
				}
				last = y
			}
		}
		if first < 0 {
			t.Fatalf("col %d has no dark run", x)
		}
		center := (first + last) / 2
		if ref < 0 {
			ref = center
			length = last - first + 1
			continue
		}
		if d := center - ref; d < -3 || d > 3 {
			t.Fatalf("col %d band center = %d, reference %d: band still tilted", x, center, ref)
		}
	}
	if length < 8 || length > 40 {
		t.Fatalf("dark run = %d rows, want a horizontal band", length)
	}
}
