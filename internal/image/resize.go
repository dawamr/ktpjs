package image

import (
	"errors"
	"fmt"
	"math"
)

// ResizeNearest resizes src to width x height using nearest-neighbor
// sampling with pixel-center mapping: destination pixel (x, y) samples the
// source pixel at floor((x+0.5)*srcW/width), floor((y+0.5)*srcH/height).
// The mapping is pure integer arithmetic, so results are deterministic
// across platforms and runs. The source must be valid and the requested
// size must be positive and bounded; the total output byte count is checked
// for overflow and budget before any allocation.
func ResizeNearest(src Image, width, height int) (Image, error) {
	if err := src.Validate(); err != nil {
		return Image{}, fmt.Errorf("image: resize source invalid: %w", err)
	}
	if width <= 0 {
		return Image{}, fmt.Errorf("image: resize width must be positive, got %d", width)
	}
	if height <= 0 {
		return Image{}, fmt.Errorf("image: resize height must be positive, got %d", height)
	}
	if width > MaxDimension {
		return Image{}, fmt.Errorf("image: resize width %d exceeds %d", width, MaxDimension)
	}
	if height > MaxDimension {
		return Image{}, fmt.Errorf("image: resize height %d exceeds %d", height, MaxDimension)
	}
	bpp := src.Format.BytesPerPixel()
	if width > math.MaxInt/height || width*height > math.MaxInt/bpp {
		return Image{}, errors.New("image: resize output byte count overflows")
	}
	if width*height*bpp > MaxTotalBytes {
		return Image{}, fmt.Errorf("image: resize output %d bytes exceeds budget %d", width*height*bpp, MaxTotalBytes)
	}
	dst := Image{Width: width, Height: height, Format: src.Format, Pix: make([]uint8, width*height*bpp)}
	for y := 0; y < height; y++ {
		sy := (2*y + 1) * src.Height / (2 * height)
		if sy >= src.Height {
			sy = src.Height - 1
		}
		for x := 0; x < width; x++ {
			sx := (2*x + 1) * src.Width / (2 * width)
			if sx >= src.Width {
				sx = src.Width - 1
			}
			copy(dst.Pix[(y*width+x)*bpp:(y*width+x+1)*bpp],
				src.Pix[(sy*src.Width+sx)*bpp:(sy*src.Width+sx+1)*bpp])
		}
	}
	return dst, nil
}

// ResizeBilinear resizes src to width x height using bilinear interpolation
// with pixel-center mapping: destination pixel (x, y) samples source
// coordinates sx=(x+0.5)*srcW/width-0.5 and sy=(y+0.5)*srcH/height-0.5,
// blending the four nearest source pixels. Coordinates are edge-clamped: a
// sample outside [0, srcW-1] snaps to the boundary pixel, so edges never wrap
// or darken. Each channel is interpolated independently in floating point and
// rounded half away from zero; results are deterministic across runs and
// platforms. Validation and memory bounds match ResizeNearest: the source must
// be valid, the size positive and bounded, and the total output byte count is
// checked for overflow and budget before any allocation.
func ResizeBilinear(src Image, width, height int) (Image, error) {
	if err := src.Validate(); err != nil {
		return Image{}, fmt.Errorf("image: resize source invalid: %w", err)
	}
	if width <= 0 {
		return Image{}, fmt.Errorf("image: resize width must be positive, got %d", width)
	}
	if height <= 0 {
		return Image{}, fmt.Errorf("image: resize height must be positive, got %d", height)
	}
	if width > MaxDimension {
		return Image{}, fmt.Errorf("image: resize width %d exceeds %d", width, MaxDimension)
	}
	if height > MaxDimension {
		return Image{}, fmt.Errorf("image: resize height %d exceeds %d", height, MaxDimension)
	}
	bpp := src.Format.BytesPerPixel()
	if width > math.MaxInt/height || width*height > math.MaxInt/bpp {
		return Image{}, errors.New("image: resize output byte count overflows")
	}
	if width*height*bpp > MaxTotalBytes {
		return Image{}, fmt.Errorf("image: resize output %d bytes exceeds budget %d", width*height*bpp, MaxTotalBytes)
	}
	dst := Image{Width: width, Height: height, Format: src.Format, Pix: make([]uint8, width*height*bpp)}
	// Precompute per-destination coordinate weights so the inner loop does
	// only table lookups and a fixed 4-tap blend.
	xs := make([]bilinearAxis, width)
	for x := 0; x < width; x++ {
		xs[x] = axisBilinear(x, width, src.Width)
	}
	ys := make([]bilinearAxis, height)
	for y := 0; y < height; y++ {
		ys[y] = axisBilinear(y, height, src.Height)
	}
	row0 := make([]uint8, src.Width*bpp)
	row1 := make([]uint8, src.Width*bpp)
	for y := 0; y < height; y++ {
		ay := ys[y]
		copy(row0, src.Pix[ay.lo*src.Width*bpp:(ay.lo+1)*src.Width*bpp])
		copy(row1, src.Pix[ay.hi*src.Width*bpp:(ay.hi+1)*src.Width*bpp])
		for x := 0; x < width; x++ {
			ax := xs[x]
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
	return dst, nil
}

// bilinearAxis holds one axis of pixel-center interpolation weights: the two
// bracketing source indices and the fractional position between them.
type bilinearAxis struct {
	lo, hi int
	frac   float64
}

func axisBilinear(dstIndex, dstLen, srcLen int) bilinearAxis {
	if srcLen == 1 {
		return bilinearAxis{lo: 0, hi: 0, frac: 0}
	}
	pos := (float64(dstIndex)+0.5)*float64(srcLen)/float64(dstLen) - 0.5
	if pos < 0 {
		pos = 0
	}
	maxPos := float64(srcLen - 1)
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
