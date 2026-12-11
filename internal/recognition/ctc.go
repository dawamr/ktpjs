// Package recognition holds the text recognition postprocessing: CTC decode
// of recognizer output probabilities into text lines. The neural forward
// pass stays behind the pipeline.Recognizer boundary; only decode lives here.
package recognition

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"ktp-ocr/internal/parser"
	"ktp-ocr/internal/pipeline"
)

// ErrBoxCountMismatch is returned when a non-empty box list does not have
// exactly one box per batch row. The boxes must stay order-preserving and
// aligned; a partial or reordered list is a caller bug, not a decode result.
var ErrBoxCountMismatch = errors.New("recognition: box count does not match batch size")

// CTCDecoder decodes recognizer output probabilities [N,T,C] into one
// TextLine per batch row. BlankIndex is 0 for PP-OCR models; Labels is the
// charset excluding blank, with space as the final label.
type CTCDecoder struct {
	Labels     []string
	BlankIndex int
}

// NewCTCDecoder builds a decoder with BlankIndex 0. Labels must be non-empty
// and contain no empty strings; duplicate labels are allowed (each class maps
// to its own entry, so repeats decode faithfully).
func NewCTCDecoder(labels []string) (CTCDecoder, error) {
	if len(labels) == 0 {
		return CTCDecoder{}, errors.New("recognition: labels must be non-empty")
	}
	for i, l := range labels {
		if l == "" {
			return CTCDecoder{}, fmt.Errorf("recognition: labels[%d] is empty", i)
		}
	}
	return CTCDecoder{Labels: labels, BlankIndex: 0}, nil
}

// Decode turns recognizer post-softmax probabilities [N,T,C] into one
// TextLine per batch row. The rec model graph already applies Softmax, so
// callers must NOT apply softmax again. For each frame: argmax; skip blank;
// collapse consecutive repeats; map the class through Labels[class-1].
// Confidence is the mean of the kept frames' (non-blank) max probabilities.
// A row with no kept frames yields TextLine{Text: "", Confidence: nil}.
//
// boxes is the optional detector geometry in batch-row order: when non-empty,
// boxes[row] is copied into TextLine.Box unchanged (the CTC math is
// unaffected). A nil/empty list leaves every Box nil (legacy/fake sources).
// A non-empty list whose length is not N fails with ErrBoxCountMismatch.
// The interface shape is plan decision (b): TextDecoder.Decode carries the
// boxes; there is no separate DecodeBoxes entry point.
func (d CTCDecoder) Decode(ctx context.Context, in pipeline.Tensor, boxes []parser.Box) ([]parser.TextLine, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("recognition: decode cancelled: %w", err)
	}
	if err := in.Validate(); err != nil {
		return nil, fmt.Errorf("recognition: %w", err)
	}
	if len(in.Shape) != 3 {
		return nil, fmt.Errorf("recognition: want shape [N,T,C], got %v", in.Shape)
	}
	n, t, c := in.Shape[0], in.Shape[1], in.Shape[2]
	if len(boxes) > 0 && len(boxes) != n {
		return nil, fmt.Errorf("%w: boxes = %d, batch rows = %d", ErrBoxCountMismatch, len(boxes), n)
	}
	want := len(d.Labels) + 1
	if c != want {
		return nil, fmt.Errorf("recognition: classes = %d, want len(Labels)+1 = %d", c, want)
	}
	if d.BlankIndex != 0 {
		// Labels[bestIdx-1] assumes blank is class 0 and excluded from Labels.
		return nil, fmt.Errorf("recognition: BlankIndex = %d, want 0 (Labels excludes blank)", d.BlankIndex)
	}

	out := make([]parser.TextLine, 0, n)
	for row := 0; row < n; row++ {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("recognition: decode cancelled at row %d: %w", row, err)
		}
		base := row * t * c
		var sb strings.Builder
		var confSum float64
		kept := 0
		prev := -1 // reset per row so repeats do not leak across batch rows
		for f := 0; f < t; f++ {
			frame := base + f*c
			best, bestIdx := frame, 0
			for cls := 1; cls < c; cls++ {
				v := frame + cls
				if math.IsNaN(float64(in.Data[v])) || math.IsInf(float64(in.Data[v]), 0) {
					return nil, fmt.Errorf("recognition: non-finite probability at row %d frame %d class %d", row, f, cls)
				}
				if in.Data[v] > in.Data[best] {
					best, bestIdx = v, cls
				}
			}
			if math.IsNaN(float64(in.Data[best])) || math.IsInf(float64(in.Data[best]), 0) {
				return nil, fmt.Errorf("recognition: non-finite probability at row %d frame %d class 0", row, f)
			}
			if bestIdx == d.BlankIndex {
				prev = -1
				continue
			}
			if bestIdx == prev {
				continue
			}
			prev = bestIdx
			sb.WriteString(d.Labels[bestIdx-1])
			confSum += float64(in.Data[best])
			kept++
		}
		line := parser.TextLine{Text: sb.String()}
		if kept > 0 {
			conf := confSum / float64(kept)
			line.Confidence = &conf
		}
		if len(boxes) > 0 {
			box := boxes[row] // copy, so the slice cannot be mutated through the line
			line.Box = &box
		}
		out = append(out, line)
	}
	return out, nil
}
