// Package image provides generic image input and preprocessing primitives:
// decoding, nearest-neighbor resizing, RGB normalization and tensor
// conversion for the KTP OCR pipeline. This package is generic
// preprocessing only: it performs no document detection, alignment, or
// recognition; those live in later pipeline stages.
package image

import (
	"errors"
	"fmt"
	"math"
)

// MaxDimension bounds each side of an image. It exists so dimension
// overflow is rejected before any allocation happens; no accuracy or
// latency claim is attached to this value.
const MaxDimension = 1 << 14 // 16384

// MaxTotalBytes bounds the pixel buffer byte count of any image produced
// or accepted by this package, so a dimensionally valid but enormous image
// is rejected instead of exhausting memory.
const MaxTotalBytes = 256 << 20

// PixelFormat identifies the pixel layout of an Image.
type PixelFormat uint8

const (
	// PixelGray8 is one byte per pixel, luminance.
	PixelGray8 PixelFormat = iota + 1
	// PixelRGB8 is three bytes per pixel, R, G, B order, tightly packed.
	PixelRGB8
	// PixelRGBA8 is four bytes per pixel, R, G, B, A order, tightly packed.
	PixelRGBA8
)

// BytesPerPixel returns the tightly packed byte count per pixel.
func (f PixelFormat) BytesPerPixel() int {
	switch f {
	case PixelGray8:
		return 1
	case PixelRGB8:
		return 3
	case PixelRGBA8:
		return 4
	default:
		return 0
	}
}

// String names the format for error messages.
func (f PixelFormat) String() string {
	switch f {
	case PixelGray8:
		return "gray8"
	case PixelRGB8:
		return "rgb8"
	case PixelRGBA8:
		return "rgba8"
	default:
		return fmt.Sprintf("unknown(%d)", uint8(f))
	}
}

// Image is a tightly packed, interleaved pixel buffer. Pix length must be
// exactly Width*Height*Format.BytesPerPixel(); see Validate.
type Image struct {
	Width  int
	Height int
	Format PixelFormat
	Pix    []uint8
}

// Validate reports whether the image has positive bounded dimensions, a
// known format, and an exact pixel byte count. Dimension arithmetic is
// overflow-safe: it never computes an unbounded product.
func (im Image) Validate() error {
	if im.Width <= 0 {
		return fmt.Errorf("image: width must be positive, got %d", im.Width)
	}
	if im.Height <= 0 {
		return fmt.Errorf("image: height must be positive, got %d", im.Height)
	}
	if im.Width > MaxDimension {
		return fmt.Errorf("image: width %d exceeds %d", im.Width, MaxDimension)
	}
	if im.Height > MaxDimension {
		return fmt.Errorf("image: height %d exceeds %d", im.Height, MaxDimension)
	}
	bpp := im.Format.BytesPerPixel()
	if bpp == 0 {
		return fmt.Errorf("image: unknown pixel format %d", uint8(im.Format))
	}
	if im.Width > math.MaxInt/im.Height {
		return errors.New("image: dimensions overflow int")
	}
	pixels := im.Width * im.Height
	if pixels > math.MaxInt/bpp {
		return errors.New("image: pixel byte count overflows int")
	}
	want := pixels * bpp
	if len(im.Pix) != want {
		return fmt.Errorf("image: pix length %d, want %d", len(im.Pix), want)
	}
	return nil
}
