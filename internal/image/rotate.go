package image

import (
	"errors"
	"fmt"
	"math"
)

// Rotate returns src rotated clockwise by degrees, which must be a multiple
// of 90 (0, 90, 180, 270, and their equivalents such as 360 or -180). The
// result is a new tightly packed buffer with the source format preserved;
// quarter turns swap width and height. The mapping is exact (no
// interpolation): for a 90 clockwise turn, destination pixel (x, y) samples
// source (y, srcH-1-x). Source validation and the dimension/byte budget are
// checked before any allocation, so an invalid source, an unsupported angle,
// or an over-budget output is rejected instead of panicking.
func Rotate(src Image, degrees int) (Image, error) {
	if err := src.Validate(); err != nil {
		return Image{}, fmt.Errorf("image: rotate source invalid: %w", err)
	}
	if degrees%90 != 0 {
		return Image{}, fmt.Errorf("image: rotate degrees must be a multiple of 90, got %d", degrees)
	}
	normalized := ((degrees % 360) + 360) % 360
	quarter := normalized / 90

	bpp := src.Format.BytesPerPixel()
	dstW, dstH := src.Width, src.Height
	if quarter == 1 || quarter == 3 {
		dstW, dstH = src.Height, src.Width
	}
	if dstW > MaxDimension || dstH > MaxDimension {
		return Image{}, errors.New("image: rotate output exceeds max dimension")
	}
	if dstW > math.MaxInt/dstH || dstW*dstH > math.MaxInt/bpp {
		return Image{}, errors.New("image: rotate output byte count overflows")
	}
	if dstW*dstH*bpp > MaxTotalBytes {
		return Image{}, fmt.Errorf("image: rotate output %d bytes exceeds budget %d", dstW*dstH*bpp, MaxTotalBytes)
	}

	dst := Image{Width: dstW, Height: dstH, Format: src.Format, Pix: make([]uint8, dstW*dstH*bpp)}
	for y := 0; y < dstH; y++ {
		for x := 0; x < dstW; x++ {
			var sx, sy int
			switch quarter {
			case 0:
				sx, sy = x, y
			case 1: // clockwise 90: dst(x,y) <- src(y, srcH-1-x)
				sx, sy = y, src.Height-1-x
			case 2: // 180: dst(x,y) <- src(srcW-1-x, srcH-1-y)
				sx, sy = src.Width-1-x, src.Height-1-y
			case 3: // clockwise 270 == counter-clockwise 90
				sx, sy = src.Width-1-y, x
			}
			copy(dst.Pix[(y*dstW+x)*bpp:(y*dstW+x+1)*bpp],
				src.Pix[(sy*src.Width+sx)*bpp:(sy*src.Width+sx+1)*bpp])
		}
	}
	return dst, nil
}
