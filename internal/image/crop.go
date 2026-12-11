package image

import (
	"errors"
	"fmt"

	"ktp-ocr/internal/parser"
)

// Box is a rectangle with inclusive minimum and exclusive maximum
// coordinates. It is parser.Box: the carrier shared with the decode stage
// and the layout package (detection aliases it too). Boxes produced by
// postprocessing are clamped to the image bounds; Crop clamps partially
// out-of-bounds boxes and rejects boxes with no overlap with the source.
type Box = parser.Box

// Crop extracts the box region from src as a new tightly packed image.
// The box is clamped to the source bounds; a box that does not overlap the
// source, an inverted box, or an invalid source returns an error.
func Crop(src Image, box Box) (Image, error) {
	if err := src.Validate(); err != nil {
		return Image{}, fmt.Errorf("image: crop source invalid: %w", err)
	}
	if box.X0 >= box.X1 || box.Y0 >= box.Y1 {
		return Image{}, fmt.Errorf("image: crop box empty or inverted: %+v", box)
	}
	x0 := max(box.X0, 0)
	y0 := max(box.Y0, 0)
	x1 := min(box.X1, src.Width)
	y1 := min(box.Y1, src.Height)
	if x0 >= x1 || y0 >= y1 {
		return Image{}, fmt.Errorf("image: crop box %+v out of bounds for %dx%d", box, src.Width, src.Height)
	}
	w := x1 - x0
	h := y1 - y0
	bpp := src.Format.BytesPerPixel()
	if w > MaxDimension || h > MaxDimension {
		return Image{}, errors.New("image: crop output exceeds max dimension")
	}
	if w > MaxTotalBytes/(h*bpp) {
		return Image{}, errors.New("image: crop output exceeds byte budget")
	}
	dst := Image{Width: w, Height: h, Format: src.Format, Pix: make([]uint8, w*h*bpp)}
	for y := 0; y < h; y++ {
		srcOff := ((y0+y)*src.Width + x0) * bpp
		copy(dst.Pix[y*w*bpp:(y+1)*w*bpp], src.Pix[srcOff:srcOff+w*bpp])
	}
	return dst, nil
}
