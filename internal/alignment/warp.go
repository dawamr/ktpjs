package alignment

import (
	"errors"
	"fmt"
	"math"

	im "ktp-ocr/internal/image"
)

// DefaultCardWidth and DefaultCardHeight are the canonical card canvas
// dimensions for the KTP pipeline: 856x540 (landscape ID-1 ratio).
const (
	DefaultCardWidth  = 856
	DefaultCardHeight = 540
)

// minQuadSide is the shortest card edge, in source pixels, that can define a
// stable homography. A sliver thinner than this collapses precision along
// the short axis and is rejected rather than stretched to the canvas.
const minQuadSide = 4.0

// WarpCard rectifies src by mapping the four detected card corners
// (TL, TR, BR, BL, in source pixel coordinates) onto the four corners of a
// width x height canvas via a projective homography, sampling the source
// bilinearly at each destination pixel center. The result is a new tightly
// packed image with the source pixel format.
//
// The mapping is destination-driven: a homography is solved from the
// canonical canvas corners to the source corners, so for each destination
// pixel (x, y) the homography image gives the source coordinate, and the four
// surrounding source pixels are blended with edge clamping. Out-of-card
// destination pixels therefore take the nearest source edge color instead of
// wrapping or turning black.
//
// The quad is validated before any allocation: duplicate, crossed
// (self-intersecting), collinear or zero-area corners and sliver quads are
// rejected, as is a homography whose projective denominator vanishes on the
// canvas. Output size must be positive and bounded; the total output byte
// count is checked for overflow and the same budget as the image package
// before any pixels are written. Alignment failure is an error for the
// caller to fall back on, never an OCR failure.
func WarpCard(src im.Image, corners [4]Point, width, height int) (im.Image, error) {
	if err := src.Validate(); err != nil {
		return im.Image{}, fmt.Errorf("alignment: warp source invalid: %w", err)
	}
	if err := validateWarpSize(width, height, src.Format); err != nil {
		return im.Image{}, err
	}
	if err := validateSourceQuad(corners); err != nil {
		return im.Image{}, err
	}
	h, err := computeHomography(canonicalCorners(width, height), corners)
	if err != nil {
		return im.Image{}, err
	}
	if err := checkCanvasDenominator(h, width, height); err != nil {
		return im.Image{}, err
	}
	return sampleWarp(src, h, width, height), nil
}

// canonicalCorners returns the four canvas corners in TL, TR, BR, BL order.
// The corners sit on the outermost pixel centers so a destination pixel at
// index x maps linearly across the card width.
func canonicalCorners(width, height int) [4]Point {
	return [4]Point{
		{X: 0, Y: 0},
		{X: float64(width - 1), Y: 0},
		{X: float64(width - 1), Y: float64(height - 1)},
		{X: 0, Y: float64(height - 1)},
	}
}

// validateWarpSize rejects a non-positive, over-large or over-budget output
// before any allocation.
func validateWarpSize(width, height int, format im.PixelFormat) error {
	if width <= 0 {
		return fmt.Errorf("alignment: warp width must be positive, got %d", width)
	}
	if height <= 0 {
		return fmt.Errorf("alignment: warp height must be positive, got %d", height)
	}
	if width > im.MaxDimension {
		return fmt.Errorf("alignment: warp width %d exceeds %d", width, im.MaxDimension)
	}
	if height > im.MaxDimension {
		return fmt.Errorf("alignment: warp height %d exceeds %d", height, im.MaxDimension)
	}
	bpp := format.BytesPerPixel()
	if bpp == 0 {
		return fmt.Errorf("alignment: warp unknown pixel format %d", uint8(format))
	}
	if width > math.MaxInt/height || width*height > math.MaxInt/bpp {
		return errors.New("alignment: warp output byte count overflows")
	}
	if width*height*bpp > im.MaxTotalBytes {
		return fmt.Errorf("alignment: warp output %d bytes exceeds budget %d", width*height*bpp, im.MaxTotalBytes)
	}
	return nil
}

// validateSourceQuad rejects corner sets that cannot define a card: a
// crossed quad (wrong winding), zero-area or collinear corners, and sliver
// quads with an edge shorter than minQuadSide.
func validateSourceQuad(q [4]Point) error {
	if err := validateQuad(q); err != nil {
		return fmt.Errorf("alignment: card corners: %w", err)
	}
	if signedArea(q) <= 0 {
		return errors.New("alignment: card corners are crossed (wrong winding order)")
	}
	for i := range q {
		j := (i + 1) % len(q)
		if hypot2(q[j].X-q[i].X, q[j].Y-q[i].Y) < minQuadSide {
			return fmt.Errorf("alignment: card edge %d is shorter than %.0f px (sliver quad)", i, minQuadSide)
		}
	}
	return nil
}

// checkCanvasDenominator rejects a homography whose projective denominator
// is not strictly positive on the canvas: sampling would divide by a
// non-positive value and fold the card onto itself.
func checkCanvasDenominator(h homography, width, height int) error {
	const tiny = 1e-6
	for _, p := range canonicalCorners(width, height) {
		if w := h[6]*p.X + h[7]*p.Y + 1; w < tiny {
			return errors.New("alignment: homography denominator is not positive on the canvas")
		}
	}
	return nil
}

// sampleWarp renders the destination canvas by inverse-mapping each pixel
// center through h and blending the four surrounding source pixels with edge
// clamping. h maps canonical (x, y) into source coordinates.
func sampleWarp(src im.Image, h homography, width, height int) im.Image {
	bpp := src.Format.BytesPerPixel()
	dst := im.Image{Width: width, Height: height, Format: src.Format, Pix: make([]uint8, width*height*bpp)}
	row0 := make([]uint8, src.Width*bpp)
	row1 := make([]uint8, src.Width*bpp)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			sx, sy := h.apply(float64(x), float64(y))
			ax, ay := warpAxis(sx, src.Width), warpAxis(sy, src.Height)
			copy(row0, src.Pix[ay.lo*src.Width*bpp:(ay.lo+1)*src.Width*bpp])
			copy(row1, src.Pix[ay.hi*src.Width*bpp:(ay.hi+1)*src.Width*bpp])
			off := (y*width + x) * bpp
			for c := 0; c < bpp; c++ {
				tl := float64(row0[ax.lo*bpp+c])
				tr := float64(row0[ax.hi*bpp+c])
				bl := float64(row1[ax.lo*bpp+c])
				br := float64(row1[ax.hi*bpp+c])
				top := tl + (tr-tl)*ax.frac
				bot := bl + (br-bl)*ax.frac
				v := top + (bot-top)*ay.frac
				dst.Pix[off+c] = uint8(math.Floor(v + 0.5))
			}
		}
	}
	return dst
}

// warpAxis converts a source coordinate on one axis into the two bracketing
// indices and the fraction between them, clamping to the edge pixel so a
// sample outside the source never wraps or darkens.
func warpAxis(pos float64, srcLen int) bilinearAxis {
	if srcLen <= 1 {
		return bilinearAxis{lo: 0, hi: 0, frac: 0}
	}
	maxPos := float64(srcLen - 1)
	if pos < 0 {
		pos = 0
	}
	if pos > maxPos {
		pos = maxPos
	}
	lo := int(math.Floor(pos))
	hi := lo + 1
	if hi >= srcLen {
		hi = srcLen - 1
	}
	return bilinearAxis{lo: lo, hi: hi, frac: pos - float64(lo)}
}

// bilinearAxis holds the two bracketing source indices and the fraction
// between them for one axis of bilinear sampling.
type bilinearAxis struct {
	lo, hi int
	frac   float64
}
