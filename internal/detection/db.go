// Package detection implements document text-box postprocessing for the
// DB (Differentiable Binarization) detector output: thresholding,
// connected-component scoring, unclip expansion, and crop/resize of the
// recognized line crops. Only the neural forward pass leaves Go; this
// package owns the surrounding pre/post-processing.
//
// Spike scope: the default path is axis-aligned boxes. An opt-in rotated-quad
// crop exists (see quad.go, dbquad.go, quadcrop.go); it shares this detection
// pass and never changes the returned bounds.
package detection

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"ktp-ocr/internal/image"
	"ktp-ocr/internal/pipeline"
)

// ErrNoTextBoxes is returned when the probability map yields no usable
// text box. Callers must map it to a failed document, not a fake partial
// result.
var ErrNoTextBoxes = errors.New("detection: no text boxes")

// Box re-exports the crop rectangle type. Coordinates are inclusive min,
// exclusive max, clamped to the image.
type Box = image.Box

// DBParams controls the DB postprocess thresholds.
type DBParams struct {
	Thresh      float64 // probability threshold for the binary mask
	BoxThresh   float64 // minimum mean component probability
	UnclipRatio float64 // unclip ratio: delta = ratio * area / perimeter
	MinSize     int     // minimum box side in pixels
	// MaxBoxes caps the number of components considered. At most
	// MaxBoxes components are labeled, in scan order (top-to-bottom,
	// left-to-right); components beyond the cap are dropped
	// deterministically. Scan-order capping (rather than keeping the
	// highest-scoring components) is what bounds peak memory: a
	// checkerboard probability map can otherwise produce one component
	// per pixel. Must be positive.
	MaxBoxes int
}

// DefaultDBParams returns the stock DB postprocess parameters.
func DefaultDBParams() DBParams {
	return DBParams{Thresh: 0.3, BoxThresh: 0.5, UnclipRatio: 1.6, MinSize: 3, MaxBoxes: 1000}
}

// Boxes thresholds the detector probability map at p.Thresh, labels
// 8-connected components, computes each component's mean probability as
// its score, drops components whose score is below p.BoxThresh or whose
// min side is below p.MinSize, unclips each axis-aligned box by
// delta = UnclipRatio * area / perimeter, and maps boxes back to the
// original width/height. prob shape must be [1,1,H,W]. The prob map may be
// smaller than the declared width/height; boxes are scaled back linearly.
// Non-finite (NaN or Inf) probabilities fail closed with an error. At most
// p.MaxBoxes components are considered, in scan order; the rest are
// dropped deterministically (see DBParams.MaxBoxes).
func Boxes(prob pipeline.Tensor, width, height int, p DBParams) ([]Box, error) {
	if len(prob.Shape) != 4 || prob.Shape[0] != 1 || prob.Shape[1] != 1 {
		return nil, fmt.Errorf("detection: prob shape %v, want [1,1,H,W]", prob.Shape)
	}
	ph, pw := prob.Shape[2], prob.Shape[3]
	if ph <= 0 || pw <= 0 {
		return nil, fmt.Errorf("detection: prob dims %dx%d must be positive", pw, ph)
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("detection: image dims %dx%d must be positive", width, height)
	}
	if p.MaxBoxes <= 0 {
		return nil, fmt.Errorf("detection: MaxBoxes %d must be positive", p.MaxBoxes)
	}
	if err := prob.Validate(); err != nil {
		return nil, fmt.Errorf("detection: prob tensor invalid: %w", err)
	}

	mask := make([]uint8, ph*pw)
	for i, v := range prob.Data {
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("detection: prob data non-finite at index %d", i)
		}
		if f >= p.Thresh {
			mask[i] = 1
		}
	}

	type comp struct {
		pixels int
		sum    float64
		x0, y0 int // in prob coords, inclusive
		x1, y1 int // exclusive
	}
	comps := labelComponents(prob, mask, ph, pw, p.MaxBoxes, false)

	sx := float64(width) / float64(pw)
	sy := float64(height) / float64(ph)
	boxes := make([]Box, 0, len(comps))
	for _, c := range comps {
		score := c.sum / float64(c.pixels)
		if score < p.BoxThresh {
			continue
		}
		bx0 := float64(c.x0) * sx
		by0 := float64(c.y0) * sy
		bx1 := float64(c.x1) * sx
		by1 := float64(c.y1) * sy
		w := bx1 - bx0
		h := by1 - by0
		if int(math.Round(math.Min(w, h))) < p.MinSize {
			continue
		}
		perimeter := 2 * (w + h)
		if perimeter <= 0 {
			continue
		}
		delta := p.UnclipRatio * (w * h) / perimeter
		b := Box{
			X0: clampInt(int(math.Round(bx0-delta)), 0, width),
			Y0: clampInt(int(math.Round(by0-delta)), 0, height),
			X1: clampInt(int(math.Round(bx1+delta)), 0, width),
			Y1: clampInt(int(math.Round(by1+delta)), 0, height),
		}
		if b.X1-b.X0 < 1 || b.Y1-b.Y0 < 1 {
			continue
		}
		boxes = append(boxes, b)
	}
	if len(boxes) == 0 {
		return nil, ErrNoTextBoxes
	}
	sortBoxes(boxes)
	return boxes, nil
}

// component is one 8-connected region of the thresholded probability mask, in
// prob-map coordinates: inclusive min, exclusive max, plus pixel count, summed
// probability and (when requested) the pixel indices it occupies.
type component struct {
	pixels int
	sum    float64
	x0, y0 int // inclusive
	x1, y1 int // exclusive
	idx    []int
}

// labelComponents labels the 8-connected regions of mask (1 = foreground) in
// scan order, capped at maxBoxes regions. keepPixels stores each region's
// pixel indices; without it memory stays O(1) beyond the mask itself (the cap
// is what bounds peak memory on adversarial checkerboard masks).
func labelComponents(prob pipeline.Tensor, mask []uint8, ph, pw, maxBoxes int, keepPixels bool) []component {
	visited := make([]uint8, ph*pw)
	queue := make([]int, 0, 64)
	var comps []component
	for start := range mask {
		if mask[start] == 0 || visited[start] != 0 {
			continue
		}
		visited[start] = 1
		queue = queue[:0]
		queue = append(queue, start)
		c := component{x0: pw, y0: ph}
		for len(queue) > 0 {
			idx := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			y, x := idx/pw, idx%pw
			c.pixels++
			c.sum += float64(prob.Data[idx])
			if keepPixels {
				c.idx = append(c.idx, idx)
			}
			if x < c.x0 {
				c.x0 = x
			}
			if y < c.y0 {
				c.y0 = y
			}
			if x+1 > c.x1 {
				c.x1 = x + 1
			}
			if y+1 > c.y1 {
				c.y1 = y + 1
			}
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dy == 0 && dx == 0 {
						continue
					}
					ny, nx := y+dy, x+dx
					if ny < 0 || ny >= ph || nx < 0 || nx >= pw {
						continue
					}
					n := ny*pw + nx
					if mask[n] != 0 && visited[n] == 0 {
						visited[n] = 1
						queue = append(queue, n)
					}
				}
			}
		}
		comps = append(comps, c)
		if len(comps) >= maxBoxes {
			// Deterministic cap: components beyond maxBoxes (in scan order)
			// are dropped, which bounds peak memory.
			break
		}
	}
	return comps
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// sortBoxes orders boxes top-to-bottom, then left-to-right, using a
// stable O(n log n) sort. Stability keeps the scan-order tiebreak of
// Boxes deterministic.
func sortBoxes(boxes []Box) {
	sort.SliceStable(boxes, func(i, j int) bool {
		if boxes[i].Y0 != boxes[j].Y0 {
			return boxes[i].Y0 < boxes[j].Y0
		}
		return boxes[i].X0 < boxes[j].X0
	})
}
