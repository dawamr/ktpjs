// Package alignment implements card corner detection postprocessing for the
// DocAligner lcnet100 heatmap model and the geometry that maps its output
// back to source-image coordinates. The ONNX forward pass is not implemented
// here: inference is provided by the JS ORT runner adapter; this package owns
// preprocessing (letterbox to [1,3,256,256]) and postprocessing (heatmap peak
// extraction, confidence gating, quad validation) so both are deterministic
// and testable on synthetic fixtures.
//
// Model output is four heatmaps [1,4,128,128] in corner order TL, TR, BR, BL.
// No accuracy claim is made; status stays unverified.
package alignment

import (
	"fmt"
	"math"

	im "ktp-ocr/internal/image"
)

// DocAligner lcnet100 tensor geometry.
const (
	CornerInputSize   = 256
	CornerHeatmapSize = 128
	CornerCount       = 4
)

// Point is a corner in source-image pixel coordinates.
type Point struct{ X, Y float64 }

// Corners is the detected card quad ordered TL, TR, BR, BL with the
// confidence and validation summary the pipeline fallback logic needs.
type Corners struct {
	Points [4]Point
	Score  float64 // minimum of the four per-corner peak confidences
	Area   float64 // shoelace area of the quad in source pixels
	Valid  bool
}

// CornerDetector holds tunable thresholds for heatmap postprocessing. The
// zero value uses DefaultCornerConfidence; tuning happens only on permitted
// synthetic tuning samples (0-3), never on CI data.
type CornerDetector struct {
	ConfidenceThreshold float64
}

// DefaultCornerConfidence is the conservative default peak threshold.
const DefaultCornerConfidence = 0.5

func (d CornerDetector) threshold() float64 {
	if d.ConfidenceThreshold > 0 {
		return d.ConfidenceThreshold
	}
	return DefaultCornerConfidence
}

// CornersInput is the letterboxed model input plus the geometry needed to
// map detected heatmap coordinates back to source pixels.
type CornersInput struct {
	Shape [4]int
	Data  []float32
	// Letterbox geometry: the source was scaled by Scale to fit
	// CornerInputSize and centered with the given offsets.
	Scale         float64
	OffX, OffY    float64
	Width, Height int
}

// PreprocessCorners converts an RGB8 source image to the letterboxed,
// planar CHW float32 input tensor the DocAligner corner model expects:
// [1,3,256,256], values in [0,1], RGB channel order. The image is scaled to
// fit 256x256 preserving aspect and centered; padding is black (0).
func PreprocessCorners(src im.Image) (CornersInput, error) {
	if err := src.Validate(); err != nil {
		return CornersInput{}, fmt.Errorf("alignment: preprocess invalid image: %w", err)
	}
	if src.Format != im.PixelRGB8 {
		return CornersInput{}, fmt.Errorf("alignment: preprocess requires rgb8, got %s", src.Format)
	}
	scale := float64(CornerInputSize) / float64(max(src.Width, src.Height))
	w := min(CornerInputSize, max(1, int(float64(src.Width)*scale)))
	h := min(CornerInputSize, max(1, int(float64(src.Height)*scale)))
	resized, err := im.ResizeBilinear(src, w, h)
	if err != nil {
		return CornersInput{}, fmt.Errorf("alignment: preprocess resize: %w", err)
	}
	offX := (CornerInputSize - w) / 2
	offY := (CornerInputSize - h) / 2
	plane := CornerInputSize * CornerInputSize
	data := make([]float32, 3*plane)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*resized.Width + x) * 3
			p := (y+offY)*CornerInputSize + (x + offX)
			data[p] = float32(resized.Pix[i]) / 255
			data[plane+p] = float32(resized.Pix[i+1]) / 255
			data[2*plane+p] = float32(resized.Pix[i+2]) / 255
		}
	}
	return CornersInput{
		Shape:  [4]int{1, 3, CornerInputSize, CornerInputSize},
		Data:   data,
		Scale:  scale,
		OffX:   float64(offX),
		OffY:   float64(offY),
		Width:  src.Width,
		Height: src.Height,
	}, nil
}

// DetectFromHeatmaps extracts the four corner points from model heatmaps
// laid out [1,4,128,128] (TL, TR, BR, BL), gating each corner on its peak
// value against ConfidenceThreshold and mapping the peak back to source
// coordinates with the preprocessing geometry (heatmap pixel center x2 to
// the 256 letterbox, then undo scale and offset). Non-finite or out-of-range
// heatmap values, a sub-threshold corner, or a degenerate quad fail closed
// with an error: callers must fall back to classic localization instead of
// treating an alignment failure as an OCR failure.
func (d CornerDetector) DetectFromHeatmaps(data []float32, in CornersInput, srcW, srcH int) (Corners, error) {
	if len(data) != CornerCount*CornerHeatmapSize*CornerHeatmapSize {
		return Corners{}, fmt.Errorf("alignment: corner heatmap has %d elements, want %d", len(data), CornerCount*CornerHeatmapSize*CornerHeatmapSize)
	}
	if srcW <= 0 || srcH <= 0 {
		return Corners{}, fmt.Errorf("alignment: invalid source size %dx%d", srcW, srcH)
	}
	const plane = CornerHeatmapSize * CornerHeatmapSize
	out := Corners{Score: 1}
	for c := 0; c < CornerCount; c++ {
		best, bestV := 0, float32(-1)
		for i, v := range data[c*plane : (c+1)*plane] {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || v < 0 || v > 1 {
				return Corners{}, fmt.Errorf("alignment: corner heatmap %d has invalid value at %d", c, i)
			}
			if v > bestV {
				bestV, best = v, i
			}
		}
		if float64(bestV) < d.threshold() {
			return Corners{}, fmt.Errorf("alignment: corner %d confidence %.3f below threshold %.3f", c, bestV, d.threshold())
		}
		hx, hy := best%CornerHeatmapSize, best/CornerHeatmapSize
		// Heatmap pixel center -> letterboxed input coordinate (x2),
		// then undo the letterbox offset and scale back to source pixels.
		x := ((float64(hx)+0.5)*2 - in.OffX) / in.Scale
		y := ((float64(hy)+0.5)*2 - in.OffY) / in.Scale
		out.Points[c] = Point{X: clamp(x, 0, float64(srcW-1)), Y: clamp(y, 0, float64(srcH-1))}
		out.Score = math.Min(out.Score, float64(bestV))
	}
	out.Area = quadArea(out.Points)
	out.Valid = out.Area > 0
	if !out.Valid {
		return Corners{}, fmt.Errorf("alignment: detected corners degenerate (area %.1f)", out.Area)
	}
	return out, nil
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// quadArea returns the absolute shoelace area of the quad in its stored
// TL, TR, BR, BL order.
func quadArea(p [4]Point) float64 {
	sum := 0.0
	for i := range p {
		j := (i + 1) % len(p)
		sum += p[i].X*p[j].Y - p[j].X*p[i].Y
	}
	return math.Abs(sum) / 2
}
