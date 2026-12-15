package detection

import (
	"fmt"
	"math"
	"sort"

	imgpkg "ktp-ocr/internal/image"
	"ktp-ocr/internal/parser"
)

// deskewPadValue is the constant fill for pixels that fall outside the source
// when the photo is rotated in place. Padding keeps the canvas size fixed, so
// text near an edge is never cropped away; the value is the white card stock,
// which is what a rotated edge most often uncovers.
const deskewPadValue = 255

// maxDeskewAngle is the shallow-skew limit. Past 45 degrees this primitive is
// the wrong tool (a quarter turn belongs to the orientation pass), so the
// estimate is rejected rather than clamped.
const maxDeskewAngle = math.Pi / 4

// boxCenter is a text box's center in pixel coordinates; the estimator works on
// box geometry (width, height, center) only, never on pixel data.
type boxCenter struct{ x, y float64 }

// EstimateDeskewAngle returns the lean of horizontal text lines in radians
// (positive = text runs downward to the right in image coordinates), plus
// whether the evidence is strong enough to act on.
//
// Two independent signals, because one axis-aligned box cannot carry both:
//
//   - Magnitude. A text line of width w and ink height hl, rotated by |a|, has
//     an axis-aligned bounding box of height H = hl*cos|a| + w*sin|a| and width
//     W = w*cos|a| + hl*sin|a|. Between two boxes that differ only in line
//     width, dH/dW = tan|a|. A robust (Theil-Sen median) signed slope of H on W
//     over pairs with clearly different widths recovers tan|a|; the median is
//     taken before the sign is stripped, because per-line text height scatters
//     the slopes symmetrically. This stays correct on a card that is a grid of
//     rows and columns, where any global line fit would land near zero.
//   - Sign. Among boxes of similar height (same text size, so likely the same
//     row) and a wide horizontal gap, the median vertical offset dy gives the
//     direction: dy > 0 means the row runs downward to the right.
//
// Boxes narrower than minWidth or with no height are dropped (a narrow or
// degenerate box carries no usable width signal), and boxes taller than three
// times the median height are dropped as merged multi-row blobs that would
// otherwise fake a huge slope. Fewer than minBoxes survivors, a magnitude past
// the shallow limit, or no sign evidence is "no evidence" (angle 0, ok false).
func EstimateDeskewAngle(boxes []parser.Box, minWidth, minBoxes int) (float64, bool) {
	type measured struct {
		w, h   float64
		center boxCenter
	}
	ms := make([]measured, 0, len(boxes))
	for _, b := range boxes {
		w := b.X1 - b.X0
		h := b.Y1 - b.Y0
		if w < minWidth || h <= 0 {
			continue
		}
		ms = append(ms, measured{
			w:      float64(w),
			h:      float64(h),
			center: boxCenter{x: (float64(b.X0) + float64(b.X1)) / 2, y: (float64(b.Y0) + float64(b.Y1)) / 2},
		})
	}
	if len(ms) < minBoxes {
		return 0, false
	}
	heights := make([]float64, len(ms))
	for i, m := range ms {
		heights[i] = m.h
	}
	sort.Float64s(heights)
	medianHeight := heights[len(heights)/2]
	kept := ms[:0]
	for _, m := range ms {
		if m.h > 3*medianHeight {
			continue // merged blob, not one text line
		}
		kept = append(kept, m)
	}
	ms = kept
	if len(ms) < minBoxes {
		return 0, false
	}

	// Slope: weighted mode of pairwise center slopes. Two boxes of similar
	// height are very likely on the same text row, and their centers lie on that
	// row's baseline, so (dy/dx) is tan(lean) exactly. Pairs from different rows
	// do not share a slope and scatter across the range, so a plain median over
	// all pairs is destroyed by the lattice. Restricting to same-height pairs
	// and weighting each pair by |dx| (a far pair pins the angle far more
	// tightly than a near one) leaves the row slope as the clear peak.
	slopes := make([]slopeSample, 0, len(ms)*len(ms))
	for i := 0; i < len(ms); i++ {
		for j := i + 1; j < len(ms); j++ {
			hi, hj := ms[i].h, ms[j].h
			if math.Max(hi, hj) > 1.5*math.Min(hi, hj) {
				continue // different text size: probably a different row
			}
			dx := ms[j].center.x - ms[i].center.x
			if math.Abs(dx) < math.Max(medianHeight, 1) {
				continue // too close to pin a slope
			}
			slopes = append(slopes, slopeSample{
				slope:  (ms[j].center.y - ms[i].center.y) / dx,
				weight: math.Abs(dx),
			})
		}
	}
	if len(slopes) < 1 {
		return 0, false
	}
	slope, ok := modeSlope(slopes)
	if !ok {
		return 0, false
	}
	angle := math.Atan(slope)
	if math.Abs(angle) > maxDeskewAngle {
		return 0, false
	}
	return angle, true
}

// slopeSample is one pairwise center slope with its confidence weight (the
// horizontal separation of the pair).
type slopeSample struct {
	slope, weight float64
}

// modeSlope returns the weighted mode of the samples: it bins slopes into
// half-degree-wide buckets, picks the bucket with the greatest total weight,
// then returns the weighted mean of the samples within two degrees of that
// peak. A broad scatter of unrelated slopes (cross-row pairs) cannot win over
// the tight cluster that the same-row pairs form.
func modeSlope(samples []slopeSample) (float64, bool) {
	const binWidth = 0.5 * math.Pi / 180
	bins := make(map[int]float64, len(samples))
	for _, s := range samples {
		// A slope is a tangent, so near +/-45 degrees a bucket is huge in
		// angle; clamping the candidate there is the same limit the caller
		// enforces, so out-of-range bins are dropped instead of clamped.
		b := int(math.Floor(s.slope / binWidth))
		bins[b] += s.weight
	}
	if len(bins) == 0 {
		return 0, false
	}
	bestBin, bestWeight := 0, -1.0
	for b, w := range bins {
		if w > bestWeight || (w == bestWeight && math.Abs(float64(b)) < math.Abs(float64(bestBin))) {
			bestBin, bestWeight = b, w
		}
	}
	peak := float64(bestBin) * binWidth
	// Weighted mean of the winning cluster (peak +/- two buckets).
	var sum, weight float64
	for _, s := range samples {
		if math.Abs(s.slope-peak) <= 2*binWidth {
			sum += s.slope * s.weight
			weight += s.weight
		}
	}
	if weight == 0 {
		return 0, false
	}
	return sum / weight, true
}

// RotateBilinearPadded rotates src counter-clockwise by angle radians about its
// center and keeps the canvas dimensions, sampling with bilinear interpolation.
// Destination pixel (dx, dy) maps to source coordinates
//
//	center + R(angle) * (d - center),  R(angle) = [[cos,-sin],[sin,cos]]
//
// i.e. the inverse of a CCW rotation of the image, so the visible text is
// straightened to horizontal when angle is the measured positive lean. Samples
// outside the source rectangle are filled with deskewPadValue (constant
// padding), never wrapped or cropped, so text at a rotated edge survives.
//
// Validation and memory bounds match image.ResizeBilinear: the source must be
// valid, and the angle must be finite and within 45 degrees (shallower than a
// quarter turn). The output is the same size and format as the source.
func RotateBilinearPadded(src imgpkg.Image, angle float64) (imgpkg.Image, error) {
	if err := src.Validate(); err != nil {
		return imgpkg.Image{}, fmt.Errorf("detection: deskew source invalid: %w", err)
	}
	if math.IsNaN(angle) || math.IsInf(angle, 0) || math.Abs(angle) > maxDeskewAngle {
		return imgpkg.Image{}, fmt.Errorf("detection: deskew angle %v out of range", angle)
	}
	w, h := src.Width, src.Height
	bpp := src.Format.BytesPerPixel()
	if w > math.MaxInt/h || w*h > math.MaxInt/bpp {
		return imgpkg.Image{}, fmt.Errorf("detection: deskew output byte count overflows")
	}
	if w*h*bpp > imgpkg.MaxTotalBytes {
		return imgpkg.Image{}, fmt.Errorf("detection: deskew output %d bytes exceeds budget %d", w*h*bpp, imgpkg.MaxTotalBytes)
	}
	dst := imgpkg.Image{Width: w, Height: h, Format: src.Format, Pix: make([]uint8, w*h*bpp)}
	if angle == 0 {
		copy(dst.Pix, src.Pix)
		return dst, nil
	}
	cos, sin := math.Cos(angle), math.Sin(angle)
	cx := float64(w) / 2
	cy := float64(h) / 2
	for dy := 0; dy < h; dy++ {
		oy := float64(dy) + 0.5 - cy
		for dx := 0; dx < w; dx++ {
			ox := float64(dx) + 0.5 - cx
			sx := cx + cos*ox - sin*oy - 0.5
			sy := cy + sin*ox + cos*oy - 0.5
			sampleBilinear(src, sx, sy, dst.Pix[(dy*w+dx)*bpp:(dy*w+dx+1)*bpp])
		}
	}
	return dst, nil
}

// sampleBilinear writes the bilinearly sampled source pixel at (sx, sy) into
// out. Samples outside the source give deskewPadValue on every channel; inside,
// the four neighbors are blended per channel and rounded, matching
// image.ResizeBilinear's rounding so results are deterministic.
func sampleBilinear(src imgpkg.Image, sx, sy float64, out []uint8) {
	if sx < 0 || sy < 0 || sx > float64(src.Width-1) || sy > float64(src.Height-1) {
		for c := range out {
			out[c] = deskewPadValue
		}
		return
	}
	x0 := int(math.Floor(sx))
	y0 := int(math.Floor(sy))
	x1 := min(x0+1, src.Width-1)
	y1 := min(y0+1, src.Height-1)
	fx := sx - float64(x0)
	fy := sy - float64(y0)
	bpp := src.Format.BytesPerPixel()
	for c := 0; c < bpp; c++ {
		tl := float64(src.Pix[(y0*src.Width+x0)*bpp+c])
		tr := float64(src.Pix[(y0*src.Width+x1)*bpp+c])
		bl := float64(src.Pix[(y1*src.Width+x0)*bpp+c])
		br := float64(src.Pix[(y1*src.Width+x1)*bpp+c])
		top := tl + (tr-tl)*fx
		bot := bl + (br-bl)*fx
		out[c] = uint8(math.Floor(top + (bot-top)*fy + 0.5))
	}
}
