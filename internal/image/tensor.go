package image

import (
	"fmt"

	"ktp-ocr/internal/pipeline"
)

// NormalizeBGR converts a valid RGB8 image to planar CHW float32 in [0,1]
// with BGR channel order: plane 0 = B, plane 1 = G, plane 2 = R. This
// matches the upstream PaddleOCR/RapidOCR preprocessing, which feeds the
// det and rec models cv2-loaded BGR images (see
// docs/research/phase4-model-candidates.md, "Preprocessing verified from
// source"). Each plane is height x width in row major order. The only
// normalization is the byte-to-float scale 1/255.
func NormalizeBGR(src Image) ([]float32, error) {
	if err := src.Validate(); err != nil {
		return nil, fmt.Errorf("image: normalize source invalid: %w", err)
	}
	if src.Format != PixelRGB8 {
		return nil, fmt.Errorf("image: normalize requires rgb8, got %s", src.Format)
	}
	pixels := src.Width * src.Height
	out := make([]float32, 3*pixels)
	const scale = 1.0 / 255.0
	for i := 0; i < pixels; i++ {
		out[i] = float32(src.Pix[i*3+2]) * scale        // B
		out[pixels+i] = float32(src.Pix[i*3+1]) * scale // G
		out[2*pixels+i] = float32(src.Pix[i*3]) * scale // R
	}
	return out, nil
}

// ToTensor adapts a valid RGB8 image to the unstable pipeline.Tensor
// placeholder as CHW float32 data with shape [3, height, width], BGR
// channel order and [0,1] scale as NormalizeBGR. The output is validated
// before being returned.
func ToTensor(src Image) (pipeline.Tensor, error) {
	data, err := NormalizeBGR(src)
	if err != nil {
		return pipeline.Tensor{}, fmt.Errorf("image: to tensor: %w", err)
	}
	tsr := pipeline.Tensor{Shape: []int{3, src.Height, src.Width}, Data: data}
	if err := tsr.Validate(); err != nil {
		return pipeline.Tensor{}, fmt.Errorf("image: to tensor: %w", err)
	}
	return tsr, nil
}
