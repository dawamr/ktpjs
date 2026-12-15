// Pipeline orchestration: tensor -> Detect -> Recognize -> Decode -> parse
// -> NIK consistency validation. Phase 3 runs with fake or stub stages; no
// real OCR model exists until Phase 4.
package pipeline

import (
	"context"
	"errors"
	"time"

	"ktp-ocr/internal/layout"
	"ktp-ocr/internal/parser"
	"ktp-ocr/internal/validation"
	"ktp-ocr/pkg/ktp"
)

// TextDecoder turns the recognizer output tensor into text lines. It
// receives the detector's boxes in batch-row order (nil when the source
// stage has no geometry) and copies box i into TextLine i. The neural
// decode is out of scope until Phase 4; implementations before then are
// fakes or explicit stubs.
type TextDecoder interface {
	Decode(ctx context.Context, in Tensor, boxes []parser.Box) ([]parser.TextLine, error)
}

// Pipeline orchestrates tensor -> Detect -> Recognize -> Decode -> row
// reconstruction -> parse -> NIK repair/consistency validation. It depends
// only on the stage interfaces.
type Pipeline struct {
	Detector     Detector
	Recognizer   Recognizer
	Decoder      TextDecoder
	ModelVersion string // reported in meta.modelVersion; "" becomes "unknown"
	// Layout switches row reconstruction on (real runs) or off (Phase 4
	// legacy behavior: parser.ParseLines straight on the decoded text,
	// geometry ignored). See Run.
	Layout bool
	// Deskewer is the optional shallow-skew pre-pass. When set, a weak straight
	// pass whose decoded boxes lean is rescanned once on the straightened
	// tensor. Nil disables deskew entirely (the straight path is unchanged).
	Deskewer Deskewer
}

// Run executes the pipeline over an already-decoded input tensor (the
// caller does image.Decode + image.ToTensor; internal/image imports
// pipeline, so the dependency points this way on purpose).
//
// Outcomes:
//   - detector error, invalid tensor, or cancelled ctx
//     -> ktp.FailedResult(ModelVersion, warning{code: PIPELINE_FAILED|CANCELLED})
//   - recognizer/decoder error -> partial result, every field missing,
//     one document-scoped warning (code RECOGNITION_FAILED)
//   - success -> parser.ParseLines(...) result with
//     validation.AddNIKConsistencyWarnings applied; meta.status is
//     "partial" unless every field is ok (then "complete")
//
// A failed field never fails the document. meta.durationMs is measured
// inside Run; meta.verification is forced by MarshalJSON.
func (p Pipeline) Run(ctx context.Context, in Tensor) ktp.Result {
	start := time.Now()

	if err := ctx.Err(); err != nil {
		return p.finish(start, cancelledResult(err))
	}
	if err := in.Validate(); err != nil {
		return p.finish(start, ktp.FailedResult(p.ModelVersion, ktp.Warning{
			Code:    ktp.WarningPipelineFailed,
			Message: "pipeline: invalid input tensor: " + err.Error(),
		}))
	}

	result, lines, boxes, stageErr := p.runStages(ctx, in)
	if stageErr != nil {
		if stageErr.kind == stageDetection {
			return p.finish(start, p.detectorFailure(stageErr.err))
		}
		return p.finish(start, p.recognitionFailure(stageErr.err))
	}

	best, bestScore := result, orientationScore(result, lines)
	bestInput, bestBoxes := in, boxes

	// Rotation is a bounded text-only fallback: a strong result returns
	// immediately. Portrait tensors try quarter turns; landscape tensors try
	// only 180 degrees. A candidate wins only on a strictly higher
	// deterministic text score, so ties preserve the original result.
	if wantsRotation(bestScore, lines) && ctx.Err() == nil {
		for _, degrees := range orientationCandidates(in) {
			if err := ctx.Err(); err != nil {
				return p.finish(start, cancelledResult(err))
			}
			rotated, rotateErr := rotateTensor(in, degrees)
			if rotateErr != nil {
				break // unsupported tensor geometry: retain the straight result
			}
			candidate, candidateLines, candidateBoxes, candidateErr := p.runStages(ctx, rotated)
			if candidateErr != nil {
				if errors.Is(candidateErr.err, context.Canceled) || errors.Is(candidateErr.err, context.DeadlineExceeded) {
					return p.finish(start, cancelledResult(candidateErr.err))
				}
				continue // candidate runner failure must not fail the original run
			}
			score := orientationScore(candidate, candidateLines)
			if score > bestScore {
				best, bestScore = candidate, score
				bestInput, bestBoxes = rotated, candidateBoxes
				if isReadableOrientation(candidate, score) {
					// A candidate that parsed fields and scored above the
					// threshold is readable: stop before trying further turns.
					break
				}
				// A higher score that parsed nothing (label text only) is not
				// readable: keep it as the best so far but still try the
				// remaining bounded turn, which may be the one that parses.
			}
		}
	}

	// Deskew runs after orientation, on the winning tensor, and at most once:
	// quarter turns pay for themselves only when the text is horizontal, so a
	// tilted card is first turned upright and only then straightened. When the
	// final boxes carry a measurable lean, the straightened tensor is rescanned
	// and kept only if it scores strictly higher. The pass is a shallow-skew
	// primitive only; it never claims to solve perspective. No boxes, no
	// letters, a near-zero lean, or an error keeps the winning result.
	if p.Deskewer != nil && wantsDeskew(lines, bestBoxes) && ctx.Err() == nil {
		deskewed, _, _, err := p.deskewAndRescan(ctx, bestInput, bestBoxes, best, lines, bestScore)
		if err != nil {
			return p.finish(start, cancelledResult(err))
		}
		best = deskewed
	}
	return p.finish(start, best)
}

// runLayoutRows reconstructs rows from the decoded lines and parses them.
// Numeric repair runs before the NIK consistency check so it sees repaired
// values. The parser never sees geometry: rows are pure label/value text.
func runLayoutRows(lines []parser.TextLine) ktp.Result {
	rows, _ := layout.GroupRows(toLayoutLines(lines))
	valueX := layout.ValueColumn(rows)
	rows, _ = layout.AttachContinuations(rows, valueX)
	split := make([]parser.Row, 0, len(rows))
	for _, r := range rows {
		label, value, conf := layout.SplitRow(r, valueX)
		split = append(split, parser.Row{Label: label, Value: value, Confidence: conf})
	}
	result := parser.ParseRows(split)
	result.Warnings = append(result.Warnings, validation.RepairNumericFields(result.Fields)...)
	return result
}

// toLayoutLines copies parser.TextLines into layout Lines. The box types are
// the same (layout.Box = parser.Box), so the pointers carry over unchanged.
func toLayoutLines(lines []parser.TextLine) []layout.Line {
	out := make([]layout.Line, len(lines))
	for i, l := range lines {
		out[i] = layout.Line{Text: l.Text, Confidence: l.Confidence, Box: l.Box}
	}
	return out
}

// detectorFailure maps a detector error to a failed result: a cancellation
// fails the run with CANCELLED, anything else with PIPELINE_FAILED.
func (p Pipeline) detectorFailure(err error) ktp.Result {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return cancelledResult(err)
	}
	return ktp.FailedResult(p.ModelVersion, ktp.Warning{
		Code:    ktp.WarningPipelineFailed,
		Message: "pipeline: detection failed: " + err.Error(),
	})
}

// recognitionFailure maps a recognizer or decoder error: a cancellation
// fails the run with CANCELLED; any other failure leaves a partial result
// with every field missing and one RECOGNITION_FAILED warning.
func (p Pipeline) recognitionFailure(err error) ktp.Result {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return cancelledResult(err)
	}
	return partialRecognitionFailure(p.modelVersion(), err)
}

// partialRecognitionFailure builds the partial result used when the
// recognizer or decoder fails: the pipeline ran, but no field was
// extracted.
func partialRecognitionFailure(modelVersion string, cause error) ktp.Result {
	if modelVersion == "" {
		modelVersion = "unknown"
	}
	fields := make(map[ktp.FieldName]ktp.FieldResult, len(ktp.AllFields))
	for _, name := range ktp.AllFields {
		fields[name] = ktp.FieldResult{Status: ktp.StatusMissing, Warnings: []ktp.Warning{}}
	}
	return ktp.Result{
		Fields:   fields,
		Warnings: []ktp.Warning{recognitionWarning(cause)},
		Meta: ktp.Meta{
			Status:       ktp.ProcessingPartial,
			ModelVersion: modelVersion,
			Verification: ktp.VerificationUnverified,
		},
	}
}

func cancelledResult(cause error) ktp.Result {
	return ktp.FailedResult("", ktp.Warning{
		Code:    ktp.WarningCancelled,
		Message: "pipeline: run cancelled: " + cause.Error(),
	})
}

func recognitionWarning(cause error) ktp.Warning {
	return ktp.Warning{
		Code:    ktp.WarningRecognitionFailed,
		Message: "pipeline: recognition failed: " + cause.Error(),
	}
}

// processingStatus reports "complete" only when every field is ok;
// anything else (a missing field is normal) stays "partial".
func processingStatus(fields map[ktp.FieldName]ktp.FieldResult) ktp.ProcessingStatus {
	for _, name := range ktp.AllFields {
		if fields[name].Status != ktp.StatusOK {
			return ktp.ProcessingPartial
		}
	}
	return ktp.ProcessingComplete
}

func (p Pipeline) modelVersion() string {
	if p.ModelVersion == "" {
		return "unknown"
	}
	return p.ModelVersion
}

// finish stamps meta.durationMs on the result produced by Run.
func (p Pipeline) finish(start time.Time, result ktp.Result) ktp.Result {
	result.Meta.DurationMs = float64(time.Since(start)) / float64(time.Millisecond)
	return result
}
