package pipeline

import (
	"context"
	"errors"

	"ktp-ocr/internal/parser"
	"ktp-ocr/pkg/ktp"
)

// wantsDeskew gates the deskew attempt. It only requires detector geometry and
// at least one decoded letter: a blank frame is "no card", not "skewed card".
//
// A weak score is deliberately NOT required. A 5-degree tilt still reads about
// half the fields, so gating on "weak" would never fire on the exact case
// deskew exists for. The attempt itself is cheap (no inference until the lean
// is measurable): the Deskewer computes the angle from the boxes and returns
// ok=false when the lean sits inside the near-zero band or the geometry is
// weak. Only a measurable lean pays the one bounded rescan, and that rescan
// replaces the straight result only when it scores strictly higher.
func wantsDeskew(lines []parser.TextLine, boxes []parser.Box) bool {
	if len(boxes) == 0 {
		return false
	}
	for _, line := range lines {
		if hasLetter(line.Text) {
			return true
		}
	}
	return false
}

// deskewAndRescan runs the deskewer once and, when it reports a measurable lean
// (ok=true), rescans the straightened tensor and keeps whichever result scores
// higher; ties keep the straight result. The returned result, lines and score
// always describe the same winning pass, so a lost deskew leaves the straight
// lines intact for the rotation pass.
//
// Errors are best-effort: a deskew or candidate stage failure keeps the
// straight result, except cancellation, which is returned so Run maps it to
// CANCELLED like every other stage.
func (p Pipeline) deskewAndRescan(ctx context.Context, in Tensor, boxes []parser.Box, best ktp.Result, lines []parser.TextLine, bestScore int) (ktp.Result, []parser.TextLine, int, error) {
	straightened, ok, err := p.Deskewer.Deskew(ctx, in, boxes)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return ktp.Result{}, nil, 0, err
		}
		return best, lines, bestScore, nil // keep the straight result
	}
	if !ok {
		return best, lines, bestScore, nil
	}
	candidate, candidateLines, _, stageErr := p.runStages(ctx, straightened)
	if stageErr != nil {
		if errors.Is(stageErr.err, context.Canceled) || errors.Is(stageErr.err, context.DeadlineExceeded) {
			return ktp.Result{}, nil, 0, stageErr.err
		}
		return best, lines, bestScore, nil // candidate failure must not fail the run
	}
	if score := orientationScore(candidate, candidateLines); score > bestScore {
		return candidate, candidateLines, score, nil
	}
	return best, lines, bestScore, nil
}
