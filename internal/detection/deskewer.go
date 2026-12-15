package detection

import (
	"context"
	"fmt"
	"math"

	imgpkg "ktp-ocr/internal/image"
	"ktp-ocr/internal/parser"
	"ktp-ocr/internal/pipeline"
)

// Deskew gate defaults. A box must be at least this wide to vote (narrow boxes
// lose their angle in quantization), at least this many boxes must agree before
// a rescan is worth one extra inference, and the measured lean must exceed
// minimumDeskewLean. All three are deskew-only tuning knobs; no accuracy claim
// is attached.
//
// Why a minimum lean: the estimator's own noise on an upright card is a degree
// or two, and every rescan costs a full extra inference pass. Below the minimum
// the card is treated as already straight (ok false), so a straight card never
// pays for a no-op rotation.
const (
	defaultDeskewMinBoxWidth = 40
	defaultDeskewMinBoxes    = 3
	minimumDeskewLean        = 2 * math.Pi / 180
)

// Deskewer implements pipeline.Deskewer: it estimates the median text-line
// slope from the decoded line boxes and rotates the [3,H,W] tensor by the
// opposite angle with constant padding. It is a shallow-skew pre-pass, not a
// perspective fix: it never warps, only spins the frame about its center, so
// text stays inside the same canvas.
type Deskewer struct {
	// MinBoxWidth overrides the minimum box width that may vote (0 uses the
	// default 40).
	MinBoxWidth int
	// MinBoxes overrides the minimum agreeing boxes required (0 uses the
	// default 3).
	MinBoxes int
}

// Deskew estimates the card's text skew from boxes, rotates in counter-
// clockwise by the measured lean, and returns the straightened tensor. ok is
// false (and the input tensor is returned unchanged) when there is too little
// geometry, the lean is within the near-zero band, or the lean exceeds the
// deskew limit: the caller then keeps its straight result untouched.
//
// Coordinate note: EstimateDeskewAngle returns the counter-clockwise-positive
// lean of the text baseline; RotateBilinearPadded applies the inverse map, so
// passing the estimate straight through straightens the text.
func (d *Deskewer) Deskew(ctx context.Context, in pipeline.Tensor, boxes []parser.Box) (pipeline.Tensor, bool, error) {
	if err := ctx.Err(); err != nil {
		return pipeline.Tensor{}, false, err
	}
	minWidth := d.MinBoxWidth
	if minWidth <= 0 {
		minWidth = defaultDeskewMinBoxWidth
	}
	minBoxes := d.MinBoxes
	if minBoxes <= 0 {
		minBoxes = defaultDeskewMinBoxes
	}
	angle, ok := EstimateDeskewAngle(boxes, minWidth, minBoxes)
	if !ok || math.Abs(angle) < minimumDeskewLean {
		return in, false, nil
	}
	img, err := tensorToRGB8(in)
	if err != nil {
		return pipeline.Tensor{}, false, err
	}
	rotated, err := RotateBilinearPadded(img, angle)
	if err != nil {
		return pipeline.Tensor{}, false, err
	}
	out, err := imgpkg.ToTensor(rotated)
	if err != nil {
		return pipeline.Tensor{}, false, fmt.Errorf("detection: deskew tensor: %w", err)
	}
	return out, true, nil
}
