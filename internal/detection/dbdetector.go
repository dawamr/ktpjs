package detection

import (
	"context"
	"errors"
	"fmt"
	"math"

	imgpkg "ktp-ocr/internal/image"
	"ktp-ocr/internal/parser"
	"ktp-ocr/internal/pipeline"
)

// ForwardFunc is the neural detection forward pass boundary: it receives the
// DB-normalized [3,H,W] tensor and returns the [1,1,H,W] probability map.
// In the wasm adapter this crosses into the JS runner; in tests it is a fake.
type ForwardFunc func(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, error)

// DB pre-processing resize spec, verified from RapidOCR v3.10.0
// python/rapidocr/ch_ppocr_det/utils.py (DetPreProcess.resize) and
// python/rapidocr/config.yaml (Det: limit_side_len 736, limit_type min):
// if min(h, w) < limitSideLen, scale up so the shorter side reaches it;
// then round both sides to multiples of 32. See
// docs/research/phase4-model-candidates.md.
const (
	detLimitSideLen = 736
	detMultipleOf   = 32
)

// DBDetector composes the real detection stage: neural forward (via Forward),
// DB postprocess (Boxes), and crop/resize into the recognition batch tensor.
// Only the forward pass leaves Go; boxes, crops, and the rec tensor stay here.
type DBDetector struct {
	Forward   ForwardFunc
	Params    DBParams
	RecHeight int
	// UseQuads switches crop preparation to the rotated-quad path: BoxesQuads
	// fits a quad per component and CropResizeQuads rectifies it. Returned
	// boxes are still the axis-aligned bounds, so detection geometry and the
	// layout row reconstruction are unchanged; only the recognizer crop is
	// straightened. Default false keeps the legacy axis-aligned crop.
	UseQuads bool
}

// Detect runs the neural det forward, then Boxes, then CropResize. The input
// tensor is the image.ToTensor output: [3,H,W] CHW in [0,1], BGR channel
// order. It is resized to the DB resize spec (min side at least 736, both
// sides multiples of 32), then normalized to DB's (x/255-0.5)/0.5 scale
// (i.e. v -> 2v-1) before the forward call. The probability map is expected
// back as [1,1,H,W] in the resized frame; Boxes maps boxes back to the
// original coordinates. Zero boxes returns detection.ErrNoTextBoxes (via
// Boxes and CropResize). The returned boxes are the sorted, clamped source
// boxes in batch-row order (row i <-> box i).
func (d *DBDetector) Detect(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, []parser.Box, error) {
	if err := ctx.Err(); err != nil {
		return pipeline.Tensor{}, nil, err
	}
	if d.Forward == nil {
		return pipeline.Tensor{}, nil, errors.New("detection: DBDetector.Forward is nil")
	}
	if err := in.Validate(); err != nil {
		return pipeline.Tensor{}, nil, fmt.Errorf("detection: invalid input tensor: %w", err)
	}
	if len(in.Shape) != 3 {
		return pipeline.Tensor{}, nil, fmt.Errorf("detection: want shape [3,H,W], got %v", in.Shape)
	}
	h, w := in.Shape[1], in.Shape[2]

	rh, rw := detResizeTarget(h, w)
	resized := in
	if rh != h || rw != w {
		var err error
		resized, err = resizeCHW(in, rh, rw)
		if err != nil {
			return pipeline.Tensor{}, nil, fmt.Errorf("detection: resize input: %w", err)
		}
	}

	scaled := make([]float32, len(resized.Data))
	for i, v := range resized.Data {
		scaled[i] = v*2 - 1
	}
	prob, err := d.Forward(ctx, pipeline.Tensor{Shape: []int{3, rh, rw}, Data: scaled})
	if err != nil {
		return pipeline.Tensor{}, nil, err
	}

	// Boxes scales the prob-map coordinates back to the original frame.
	src, err := tensorToRGB8(in)
	if err != nil {
		return pipeline.Tensor{}, nil, err
	}
	if d.UseQuads {
		// The canonical geometry is always Boxes (legacy axis-aligned bounds,
		// already ordered). BoxesQuads re-uses it and adds the quad fit, so
		// bounds and crop stay in lockstep by construction.
		boxes, err := Boxes(prob, w, h, d.Params)
		if err != nil {
			return pipeline.Tensor{}, nil, err
		}
		quads, _, err := BoxesQuads(prob, w, h, d.Params)
		if err != nil {
			return pipeline.Tensor{}, nil, err
		}
		tsr, _, order, err := cropQuadsOrdered(src, quads, d.RecHeight)
		if err != nil {
			return pipeline.Tensor{}, nil, err
		}
		if len(order) != len(boxes) {
			return pipeline.Tensor{}, nil, fmt.Errorf("detection: quad crop rows %d != detected boxes %d", len(order), len(boxes))
		}
		// Batch row i came from quad order[i]; hand back that quad's legacy
		// box so row i <-> box i holds exactly as in the axial path.
		out := make([]parser.Box, len(order))
		for i, srcIdx := range order {
			out[i] = parser.Box(boxes[srcIdx])
		}
		return tsr, out, nil
	}
	boxes, err := Boxes(prob, w, h, d.Params)
	if err != nil {
		return pipeline.Tensor{}, nil, err
	}
	tsr, cropBoxes, err := CropResize(src, boxes, d.RecHeight)
	if err != nil {
		return pipeline.Tensor{}, nil, err
	}
	out := make([]parser.Box, len(cropBoxes))
	for i, b := range cropBoxes {
		out[i] = parser.Box(b)
	}
	return tsr, out, nil
}

// detResizeTarget returns the DB pre-processing target size for an h x w
// input: scale so min(h, w) >= detLimitSideLen when it is smaller (limit_type
// min), then round both sides to multiples of detMultipleOf, minimum 32.
func detResizeTarget(h, w int) (int, int) {
	ratio := 1.0
	if min(h, w) < detLimitSideLen {
		if h < w {
			ratio = float64(detLimitSideLen) / float64(h)
		} else {
			ratio = float64(detLimitSideLen) / float64(w)
		}
	}
	rh := int(math.Round(float64(h)*ratio/detMultipleOf)) * detMultipleOf
	rw := int(math.Round(float64(w)*ratio/detMultipleOf)) * detMultipleOf
	if rh < detMultipleOf {
		rh = detMultipleOf
	}
	if rw < detMultipleOf {
		rw = detMultipleOf
	}
	return rh, rw
}

// resizeCHW bilinearly resizes a [3,H,W] tensor to [3,nh,nw]. Pixel-center
// mapping ((d+0.5)*src/n - 0.5, clamped) matches cv2.INTER_LINEAR, which is
// what upstream uses in DetPreProcess.resize.
func resizeCHW(in pipeline.Tensor, nh, nw int) (pipeline.Tensor, error) {
	if nh <= 0 || nw <= 0 || nh > imgpkg.MaxDimension || nw > imgpkg.MaxDimension {
		return pipeline.Tensor{}, fmt.Errorf("detection: resize target %dx%d out of range", nw, nh)
	}
	h, w := in.Shape[1], in.Shape[2]
	plane := h * w
	if len(in.Data) != 3*plane {
		return pipeline.Tensor{}, fmt.Errorf("detection: data length %d does not match [3,%d,%d]", len(in.Data), h, w)
	}
	out := make([]float32, 3*nh*nw)
	for c := 0; c < 3; c++ {
		base := c * plane
		dstBase := c * nh * nw
		for y := 0; y < nh; y++ {
			fy := (float64(y)+0.5)*float64(h)/float64(nh) - 0.5
			if fy < 0 {
				fy = 0
			}
			if fy > float64(h-1) {
				fy = float64(h - 1)
			}
			y0 := int(math.Floor(fy))
			y1 := min(y0+1, h-1)
			ly := float64(fy) - float64(y0)
			for x := 0; x < nw; x++ {
				fx := (float64(x)+0.5)*float64(w)/float64(nw) - 0.5
				if fx < 0 {
					fx = 0
				}
				if fx > float64(w-1) {
					fx = float64(w - 1)
				}
				x0 := int(math.Floor(fx))
				x1 := min(x0+1, w-1)
				lx := float64(fx) - float64(x0)
				v00 := float64(in.Data[base+y0*w+x0])
				v01 := float64(in.Data[base+y0*w+x1])
				v10 := float64(in.Data[base+y1*w+x0])
				v11 := float64(in.Data[base+y1*w+x1])
				top := v00 + (v01-v00)*lx
				bot := v10 + (v11-v10)*lx
				out[dstBase+y*nw+x] = float32(top + (bot-top)*ly)
			}
		}
	}
	return pipeline.Tensor{Shape: []int{3, nh, nw}, Data: out}, nil
}

// tensorToRGB8 converts the [0,1] CHW BGR tensor back to an RGB8 image for
// cropping. The round trip quantizes to 8 bits; the crop source only needs
// pixel values, not the original float precision.
func tensorToRGB8(in pipeline.Tensor) (imgpkg.Image, error) {
	if len(in.Shape) != 3 {
		return imgpkg.Image{}, fmt.Errorf("detection: want shape [3,H,W], got %v", in.Shape)
	}
	h, w := in.Shape[1], in.Shape[2]
	plane := h * w
	if len(in.Data) != 3*plane {
		return imgpkg.Image{}, fmt.Errorf("detection: data length %d does not match [3,%d,%d]", len(in.Data), h, w)
	}
	pix := make([]byte, 3*plane)
	for c := 0; c < 3; c++ {
		base := c * plane
		// Plane order is B,G,R; the image stores R,G,B.
		dst := 2 - c
		for i := 0; i < plane; i++ {
			v := math.Round(float64(in.Data[base+i]) * 255)
			if v < 0 {
				v = 0
			}
			if v > 255 {
				v = 255
			}
			pix[i*3+dst] = byte(v)
		}
	}
	img := imgpkg.Image{Width: w, Height: h, Format: imgpkg.PixelRGB8, Pix: pix}
	if err := img.Validate(); err != nil {
		return imgpkg.Image{}, fmt.Errorf("detection: reconstructed image invalid: %w", err)
	}
	return img, nil
}
