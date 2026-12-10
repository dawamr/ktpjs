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
