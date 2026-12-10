package image

import (
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
)

// Decode reads a registered standard-library image format (PNG or JPEG) and
// converts it to tightly packed RGB8. Input is size-limited to prevent an
// untrusted reader from growing memory without bound. Unsupported and
// malformed input return explicit errors.
func Decode(r io.Reader) (Image, error) {
	if r == nil {
		return Image{}, errors.New("image: nil reader")
	}
	const maxEncodedBytes = 64 << 20
	limited := io.LimitReader(r, maxEncodedBytes+1)
	decoded, format, err := image.Decode(limited)
	if err != nil {
		return Image{}, fmt.Errorf("image: decode failed: %w", err)
	}
	if format != "png" && format != "jpeg" {
		return Image{}, fmt.Errorf("image: unsupported format %q", format)
	}
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	out := Image{Width: width, Height: height, Format: PixelRGB8}
	// Check before allocation, including hostile bounds from a decoder.
	if width <= 0 || height <= 0 || width > MaxDimension || height > MaxDimension || width > math.MaxInt/height || width*height > math.MaxInt/3 || width*height*3 > MaxTotalBytes {
		return Image{}, errors.New("image: decoded dimensions are invalid or too large")
	}
	out.Pix = make([]uint8, width*height*3)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r, g, b, _ := decoded.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			i := (y*width + x) * 3
			out.Pix[i] = uint8(r >> 8)
			out.Pix[i+1] = uint8(g >> 8)
			out.Pix[i+2] = uint8(b >> 8)
		}
	}
	return out, nil
}
