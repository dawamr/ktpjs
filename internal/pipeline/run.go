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

	detected, boxes, err := p.Detector.Detect(ctx, in)
	if err != nil {
		return p.finish(start, p.detectorFailure(err))
	}
	recognized, err := p.Recognizer.Recognize(ctx, detected)
	if err != nil {
		return p.finish(start, p.recognitionFailure(err))
	}
	lines, err := p.Decoder.Decode(ctx, recognized, boxes)
	if err != nil {
		return p.finish(start, p.recognitionFailure(err))
	}

	var result ktp.Result
	if p.Layout {
		// Row reconstruction path: group decoded lines into rows, split
		// label/value columns, join alamat continuations, parse rows, then
		// apply the conservative numeric repair. Lines without boxes (a
		// legacy/fake source) are dropped by row grouping: zero rows is not
		// an error, the result is all-missing partial per contract.
		result = runLayoutRows(lines)
	} else {
		// Legacy Phase 4 path: byte-identical to the pre-layout pipeline.
		result = parser.ParseLines(lines)
	}
	result.Warnings = append(result.Warnings, validation.AddNIKConsistencyWarnings(result.Fields)...)
	result.Meta.ModelVersion = p.modelVersion()
	result.Meta.Status = processingStatus(result.Fields)
	return p.finish(start, result)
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
