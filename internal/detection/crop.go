package detection

import (
	"fmt"
	"math"
	"sort"

	imgpkg "ktp-ocr/internal/image"
	"ktp-ocr/internal/pipeline"
)

// MaxRecWidth caps the resized width of any single recognition crop. A
// line wider than this after scaling to recHeight is clamped to
// MaxRecWidth (its aspect ratio beyond that point is distorted), so one
// pathological wide line cannot pad the whole batch tensor to its width.
const MaxRecWidth = 1280

// CropResize crops each box from the RGB8 source, resizes to recHeight
// with bilinear interpolation (ResizeBilinear) keeping aspect,
// right-pads all crops in the batch to the same width,
// normalizes (x/255 - 0.5) / 0.5, and returns [N,3,recHeight,W]. Boxes are
// sorted top-to-bottom then left-to-right. Zero boxes is an error. The
// returned box slice is the sorted, source-clamped box for each batch row
// (row i <-> box i) so callers can carry geometry through recognition.
//
// Memory is bounded before allocation: each crop's target size is computed
// from the box first and checked against a running byte budget
// (imgpkg.MaxTotalBytes/4 of float32 elements) before the crop or resize
// is allocated; a batch exceeding the budget fails early with an error.
// Individual crop widths are capped at MaxRecWidth.
func CropResize(src imgpkg.Image, boxes []Box, recHeight int) (pipeline.Tensor, []Box, error) {
	if err := src.Validate(); err != nil {
		return pipeline.Tensor{}, nil, fmt.Errorf("detection: crop-resize source invalid: %w", err)
	}
	if src.Format != imgpkg.PixelRGB8 {
		return pipeline.Tensor{}, nil, fmt.Errorf("detection: crop-resize requires rgb8, got %s", src.Format)
	}
	if len(boxes) == 0 {
		return pipeline.Tensor{}, nil, ErrNoTextBoxes
	}
	if recHeight <= 0 || recHeight > imgpkg.MaxDimension {
		return pipeline.Tensor{}, nil, fmt.Errorf("detection: invalid recognition height %d", recHeight)
	}
	// Boxes returned by Boxes are already sorted; the sort here is
	// defensive for direct callers passing unsorted boxes and is
	// idempotent (stable) for sorted input.
	ordered := append([]Box(nil), boxes...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Y0 != ordered[j].Y0 {
			return ordered[i].Y0 < ordered[j].Y0
		}
		return ordered[i].X0 < ordered[j].X0
	})
	// Budget in float32 elements for the final [N,3,recHeight,W] tensor.
	budget := imgpkg.MaxTotalBytes / 4
	used := 0
	crops := make([]imgpkg.Image, len(ordered))
	widths := make([]int, len(ordered))
	clamped := make([]Box, len(ordered))
	maxWidth := 0
	for i, box := range ordered {
		// Clamp the box to the source the same way Crop does, and
		// compute the target resize size before allocating anything.
		x0 := max(box.X0, 0)
		y0 := max(box.Y0, 0)
		x1 := min(box.X1, src.Width)
		y1 := min(box.Y1, src.Height)
		clamped[i] = Box{X0: x0, Y0: y0, X1: x1, Y1: y1}
		if x0 >= x1 || y0 >= y1 {
			return pipeline.Tensor{}, nil, fmt.Errorf("detection: crop box %d %+v out of bounds for %dx%d", i, box, src.Width, src.Height)
		}
		w := int(math.Round(float64(x1-x0) * float64(recHeight) / float64(y1-y0)))
		if w < 1 {
			w = 1
		}
		if w > MaxRecWidth {
			w = MaxRecWidth
		}
		need := w * recHeight * 3
		if used > budget-need {
			return pipeline.Tensor{}, nil, fmt.Errorf("detection: crop %d (rec %dx%d) would exceed batch tensor budget %d elements", i, w, recHeight, budget)
		}
		crop, err := imgpkg.Crop(src, box)
		if err != nil {
			return pipeline.Tensor{}, nil, fmt.Errorf("detection: crop box %d: %w", i, err)
		}
		resized, err := imgpkg.ResizeBilinear(crop, w, recHeight)
		if err != nil {
			return pipeline.Tensor{}, nil, fmt.Errorf("detection: resize crop %d: %w", i, err)
		}
		crops[i] = resized
		widths[i] = w
		used += need
		if w > maxWidth {
			maxWidth = w
		}
	}
	if len(ordered) > math.MaxInt/(3*recHeight*maxWidth) {
		return pipeline.Tensor{}, nil, fmt.Errorf("detection: batch tensor dimensions overflow")
	}
	total := len(ordered) * 3 * recHeight * maxWidth
	if total > budget {
		return pipeline.Tensor{}, nil, fmt.Errorf("detection: batch tensor elements %d exceed budget %d", total, budget)
	}
	data := make([]float32, total) // zero-initialized: padding stays 0.0
	plane := recHeight * maxWidth
	for n, crop := range crops {
		for y := 0; y < recHeight; y++ {
			for x := 0; x < widths[n]; x++ {
				pixel := (y*widths[n] + x) * 3
				dst := n*3*plane + y*maxWidth + x
				for c := 0; c < 3; c++ {
					v := float32(crop.Pix[pixel+c]) / 255
					// Upstream rec models are fed BGR (cv2-loaded);
					// plane order B,G,R. See
					// docs/research/phase4-model-candidates.md.
					data[dst+(2-c)*plane] = (v - 0.5) / 0.5
				}
			}
		}
		// Right padding stays 0.0: PaddleOCR pads the already-normalized
		// recognition tensor with zeros (gray 127.5 pre-normalization),
		// not black. The zero value of float32 is already 0.0.
	}
	out := pipeline.Tensor{Shape: []int{len(ordered), 3, recHeight, maxWidth}, Data: data}
	if err := out.Validate(); err != nil {
		return pipeline.Tensor{}, nil, fmt.Errorf("detection: crop-resize tensor invalid: %w", err)
	}
	return out, clamped, nil
}
