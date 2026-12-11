// Package pipeline holds the OCR orchestration types. Phase 1 defines only
// the inference interface contracts; no pipeline logic exists yet.
package pipeline

import (
	"context"
	"errors"
	"math"

	"ktp-ocr/internal/parser"
)

// Tensor is an unstable placeholder for the inference data exchange type.
// See ADR-0001: exact shapes and batching are not frozen until the Phase 3
// spike and a first benchmark.
type Tensor struct {
	Shape []int
	Data  []float32
}

// Validate reports whether the tensor is internally consistent: it must have
// a shape with every dimension positive and exactly prod(Shape) values.
func (t Tensor) Validate() error {
	if len(t.Shape) == 0 {
		return errors.New("tensor: empty shape")
	}
	size := 1
	for _, d := range t.Shape {
		if d <= 0 {
			return errors.New("tensor: non-positive dimension")
		}
		if size > math.MaxInt/d {
			return errors.New("tensor: shape overflow")
		}
		size *= d
	}
	if len(t.Data) != size {
		return errors.New("tensor: data length does not match shape")
	}
	return nil
}

// Detector is the document detection + alignment stage boundary. Only the
// neural forward pass crosses this interface; pre/post-processing stays in Go.
// Detect returns the recognition batch tensor plus the boxes that produced
// each batch row, in the same order (row i <-> box i), so the decoder can
// carry geometry into TextLine. A nil box slice means the source stage has
// no geometry (legacy/fake). Unstable placeholder, see ADR-0001.
type Detector interface {
	Detect(ctx context.Context, in Tensor) (Tensor, []parser.Box, error)
}

// Recognizer is the text recognition (CTC decode input) stage boundary.
// Unstable placeholder, see ADR-0001.
type Recognizer interface {
	Recognize(ctx context.Context, in Tensor) (Tensor, error)
}
