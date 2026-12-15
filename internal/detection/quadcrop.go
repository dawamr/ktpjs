package detection

import (
	"fmt"
	"math"
	"sort"

	imgpkg "ktp-ocr/internal/image"
	"ktp-ocr/internal/pipeline"
)

// CropResizeQuads rectifies each quad from the RGB8 source into a horizontal
// crop of recHeight rows, using bilinear sampling of the quad's inverse
// mapping. Each crop width follows the quad's axis-aligned bounds aspect
// (width * recHeight / height, capped at MaxRecWidth), matching CropResize so
// the batched tensor layout is unchanged. Quads are ordered top-to-bottom then
// left-to-right by bounds; the returned boxes are those sorted, clamped bounds
// (row i <-> box i). Zero quads is ErrNoTextBoxes; an invalid source, a
// degenerate quad, or a quad that does not overlap the source is an error.
func CropResizeQuads(src imgpkg.Image, quads []Quad, recHeight int) (pipeline.Tensor, []Box, error) {
	tsr, boxes, _, err := cropQuadsOrdered(src, quads, recHeight)
	return tsr, boxes, err
}

// cropQuadsOrdered is CropResizeQuads plus the input index of each output row:
// order[i] is the index in quads that produced batch row i. Callers that carry
// a parallel slice (the detector's canonical bounds) reorder it with order.
func cropQuadsOrdered(src imgpkg.Image, quads []Quad, recHeight int) (pipeline.Tensor, []Box, []int, error) {
	if err := src.Validate(); err != nil {
		return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: quad crop source invalid: %w", err)
	}
	if src.Format != imgpkg.PixelRGB8 {
		return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: quad crop requires rgb8, got %s", src.Format)
	}
	if len(quads) == 0 {
		return pipeline.Tensor{}, nil, nil, ErrNoTextBoxes
	}
	if recHeight <= 0 || recHeight > imgpkg.MaxDimension {
		return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: invalid recognition height %d", recHeight)
	}
	type item struct {
		q   Quad
		b   Box
		idx int
	}
	items := make([]item, len(quads))
	for i, q := range quads {
		q = QuadOrder(q)
		if !q.Valid(1) {
			return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: quad %d degenerate: %v", i, q)
		}
		b := q.Bounds(src.Width, src.Height)
		if b.X1 <= b.X0 || b.Y1 <= b.Y0 {
			return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: quad %d %v out of bounds for %dx%d", i, q, src.Width, src.Height)
		}
		items[i] = item{q: q, b: b, idx: i}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].b.Y0 != items[j].b.Y0 {
			return items[i].b.Y0 < items[j].b.Y0
		}
		return items[i].b.X0 < items[j].b.X0
	})
	budget := imgpkg.MaxTotalBytes / 4
	used := 0
	widths := make([]int, len(items))
	crops := make([]imgpkg.Image, len(items))
	boxes := make([]Box, len(items))
	order := make([]int, len(items))
	maxWidth := 0
	for i, it := range items {
		w := int(math.Round(float64(it.b.X1-it.b.X0) * float64(recHeight) / float64(it.b.Y1-it.b.Y0)))
		if w < 1 {
			w = 1
		}
		if w > MaxRecWidth {
			w = MaxRecWidth
		}
		need := w * recHeight * 3
		if used > budget-need {
			return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: quad crop %d (rec %dx%d) would exceed batch tensor budget %d elements", i, w, recHeight, budget)
		}
		crop, err := rectifyQuad(src, it.q, w, recHeight)
		if err != nil {
			return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: rectify quad %d: %w", i, err)
		}
		crops[i] = crop
		widths[i] = w
		boxes[i] = it.b
		order[i] = it.idx
		used += need
		if w > maxWidth {
			maxWidth = w
		}
	}
	if len(items) > math.MaxInt/(3*recHeight*maxWidth) {
		return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: quad batch tensor dimensions overflow")
	}
	total := len(items) * 3 * recHeight * maxWidth
	if total > budget {
		return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: quad batch tensor elements %d exceed budget %d", total, budget)
	}
	data := make([]float32, total)
	plane := recHeight * maxWidth
	for n, crop := range crops {
		for y := 0; y < recHeight; y++ {
			for x := 0; x < widths[n]; x++ {
				pixel := (y*widths[n] + x) * 3
				dst := n*3*plane + y*maxWidth + x
				for c := 0; c < 3; c++ {
					v := float32(crop.Pix[pixel+c]) / 255
					data[dst+(2-c)*plane] = (v - 0.5) / 0.5
				}
			}
		}
	}
	out := pipeline.Tensor{Shape: []int{len(items), 3, recHeight, maxWidth}, Data: data}
	if err := out.Validate(); err != nil {
		return pipeline.Tensor{}, nil, nil, fmt.Errorf("detection: quad crop tensor invalid: %w", err)
	}
	return out, boxes, order, nil
}

// rectifyQuad samples a w x height image from the quad by inverse mapping:
// destination pixel (x,y) maps to the bilinear point of the quad at
// u=(x+0.5)/w, v=(y+0.5)/height, then bilinearly samples the source with
// edge clamping (same pixel-center scheme as imgpkg.ResizeBilinear).
func rectifyQuad(src imgpkg.Image, q Quad, w, height int) (imgpkg.Image, error) {
	if w <= 0 || height <= 0 {
		return imgpkg.Image{}, fmt.Errorf("image: rectify target %dx%d must be positive", w, height)
	}
	if w*height*3 > imgpkg.MaxTotalBytes {
		return imgpkg.Image{}, fmt.Errorf("image: rectify output exceeds budget")
	}
	dst := imgpkg.Image{Width: w, Height: height, Format: src.Format, Pix: make([]byte, w*height*3)}
	tl, tr, br, bl := q[0], q[1], q[2], q[3]
	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			// Bilinear point inside the quad: along the top edge, along the
			// bottom edge, then between them.
			topX := tl.X + (tr.X-tl.X)*u
			topY := tl.Y + (tr.Y-tl.Y)*u
			botX := bl.X + (br.X-bl.X)*u
			botY := bl.Y + (br.Y-bl.Y)*u
			fx := topX + (botX-topX)*v
			fy := topY + (botY-topY)*v
			// Edge-clamp like ResizeBilinear: a quad that reaches past the
			// frame samples its boundary pixel rather than white padding.
			fx = math.Max(0, math.Min(fx, float64(src.Width-1)))
			fy = math.Max(0, math.Min(fy, float64(src.Height-1)))
			i := (y*w + x) * 3
			sampleBilinear(src, fx, fy, dst.Pix[i:i+3])
		}
	}
	return dst, nil
}
