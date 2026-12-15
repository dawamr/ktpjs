package pipeline

import (
	"context"
	"errors"
	"fmt"
	"math"

	"ktp-ocr/internal/parser"
	"ktp-ocr/internal/validation"
	"ktp-ocr/pkg/ktp"
)

// stageKind distinguishes which stage failed so Run can map the error to the
// same failed/partial result the straight path has always produced.
type stageKind uint8

const (
	stageDetection stageKind = iota + 1
	stageRecognition
)

// stageError carries the failing stage and its cause.
type stageError struct {
	kind stageKind
	err  error
}

// runStages executes Detect -> Recognize -> Decode -> parse for one tensor.
// It is the single place that turns a tensor into a result, so the straight
// pass, the deskew rescan and every rotation candidate use identical logic. A
// nil result with a nil error cannot happen: either the result is complete or
// stageErr is set. boxes are the straight pass's line boxes (nil when the
// detector reported no geometry); the deskew pass needs them for its angle.
func (p Pipeline) runStages(ctx context.Context, in Tensor) (ktp.Result, []parser.TextLine, []parser.Box, *stageError) {
	detected, boxes, err := p.Detector.Detect(ctx, in)
	if err != nil {
		return ktp.Result{}, nil, nil, &stageError{kind: stageDetection, err: err}
	}
	recognized, err := p.Recognizer.Recognize(ctx, detected)
	if err != nil {
		return ktp.Result{}, nil, nil, &stageError{kind: stageRecognition, err: err}
	}
	lines, err := p.Decoder.Decode(ctx, recognized, boxes)
	if err != nil {
		return ktp.Result{}, nil, nil, &stageError{kind: stageRecognition, err: err}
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
	return result, lines, boxes, nil
}

// orientationScore is the deterministic, model-free text score used to rank
// rotation candidates. It only looks at OCR output that already exists: KTP
// label text in the decoded lines, a valid NIK value, and the number of
// fields that reached "ok". Higher is better; the straight pass and every
// candidate are scored identically so a comparison is reproducible.
func orientationScore(result ktp.Result, lines []parser.TextLine) int {
	score := 0
	for _, line := range lines {
		score += 2 * ktpLabelHits(line.Text)
	}
	if nik, ok := result.Fields[ktp.FieldNIK]; ok && nik.Status == ktp.StatusOK {
		score += 6
	}
	for _, name := range ktp.AllFields {
		if field, ok := result.Fields[name]; ok && field.Status == ktp.StatusOK {
			score++
		}
	}
	return score
}

// okOrientationFields counts the fields that reached "ok" in a result. Unlike
// orientationScore it ignores label text entirely, so it is the honest signal
// that a candidate actually became readable instead of merely producing KTP
// label words (a wrong quarter turn can yield labels with no parsed field).
func okOrientationFields(result ktp.Result) int {
	count := 0
	for _, name := range ktp.AllFields {
		if field, ok := result.Fields[name]; ok && field.Status == ktp.StatusOK {
			count++
		}
	}
	return count
}

// ktpLabelHits counts recognized KTP field labels in one line, capped so a
// single noisy line cannot dominate the score.
func ktpLabelHits(text string) int {
	hits := 0
	for _, label := range []string{
		"nik", "nama", "tempat", "tanggal", "tgl", "lahir", "jenis kelamin",
		"alamat", "rt", "rw", "kel", "desa", "kecamatan", "agama",
		"perkawinan", "pekerjaan", "kewarganegaraan", "berlaku",
	} {
		hits += countSubstring(text, label)
	}
	return min(hits, 6)
}

// countSubstring returns the number of non-overlapping occurrences of sub in
// text, case-insensitively for ASCII.
func countSubstring(text, sub string) int {
	count := 0
	for i := 0; i+len(sub) <= len(text); i++ {
		if equalFoldASCII(text[i:i+len(sub)], sub) {
			count++
			i += len(sub) - 1
		}
	}
	return count
}

// equalFoldASCII compares a to b (b is already lowercase) with ASCII case
// folding, avoiding a Unicode dependency for label matching.
func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		c := a[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != b[i] {
			return false
		}
	}
	return true
}

// lowOrientationThreshold is the score below which the straight card is
// considered too weak to trust: fewer than a valid NIK and a couple of
// readable fields. Tuned on local samples 0-3; no accuracy claim is attached.
const lowOrientationThreshold = 8

// isLowOrientationScore reports whether a straight-card result is weak enough
// that bounded rotation candidates are worth trying. A strong result never
// pays the extra inference cost.
func isLowOrientationScore(score int) bool {
	return score < lowOrientationThreshold
}

// wantsRotation gates the whole rotation pass. Besides a weak score, the
// straight pass must have actually recognized readable text: a real card at a
// quarter turn usually still produces lines (garbled), so a straight pass that
// decoded no text at all is treated as "no card", not as "wrong orientation",
// and the straight path (and its warning order) is kept untouched.
func wantsRotation(score int, lines []parser.TextLine) bool {
	if !isLowOrientationScore(score) {
		return false
	}
	for _, line := range lines {
		if hasLetter(line.Text) {
			return true
		}
	}
	return false
}

// hasLetter reports whether text contains at least one ASCII letter.
func hasLetter(text string) bool {
	for i := 0; i < len(text); i++ {
		c := text[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			return true
		}
	}
	return false
}

// isReadableOrientation reports whether a candidate result actually parsed
// content: at least one ok field and a score above the low threshold. Label
// text alone is not enough, because a wrong quarter turn can emit KTP label
// words and score at the threshold while no field parses. Only a readable
// candidate ends the rotation search early.
func isReadableOrientation(result ktp.Result, score int) bool {
	return okOrientationFields(result) > 0 && !isLowOrientationScore(score)
}

// orientationCandidates returns the bounded, deterministic rotation schedule
// for a tensor: a portrait tensor tries 90, 180 and 270 (a rotated card is
// often portrait while the text is horizontal); a landscape tensor tries
// only 180 (90/270 would make a landscape card portrait, which the straight
// card was not). The order is fixed so ties resolve to the earliest angle.
func orientationCandidates(in Tensor) []int {
	h, w, ok := tensorHeightWidth(in)
	if !ok {
		return nil
	}
	if h > w {
		return []int{90, 180, 270}
	}
	return []int{180}
}

// tensorHeightWidth extracts (height, width) from a rank-2 or planar rank-3
// tensor, treating the last two dimensions as spatial.
func tensorHeightWidth(in Tensor) (int, int, bool) {
	switch len(in.Shape) {
	case 2:
		return in.Shape[0], in.Shape[1], true
	case 3:
		return in.Shape[1], in.Shape[2], true
	default:
		return 0, 0, false
	}
}

// rotateTensor rotates a CHW (rank-3) or HW (rank-2) tensor by degrees using
// the same exact mapping as image.Rotate, staying self-contained so the
// pipeline does not depend on the image package (which imports pipeline).
func rotateTensor(in Tensor, degrees int) (Tensor, error) {
	if degrees%90 != 0 {
		return Tensor{}, fmt.Errorf("pipeline: rotate degrees must be a multiple of 90, got %d", degrees)
	}
	quarter := ((degrees % 360) + 360) % 360 / 90

	switch len(in.Shape) {
	case 2:
		return rotatePlane(in, 0, quarter)
	case 3:
		return rotateChannels(in, quarter)
	default:
		return Tensor{}, fmt.Errorf("pipeline: rotate does not support rank-%d tensor", len(in.Shape))
	}
}

// rotateChannels rotates each channel plane of a [C,H,W] tensor in place in a
// new backing array.
func rotateChannels(in Tensor, quarter int) (Tensor, error) {
	if quarter == 0 {
		out := Tensor{Shape: append([]int(nil), in.Shape...), Data: append([]float32(nil), in.Data...)}
		return out, nil
	}
	c, h, w := in.Shape[0], in.Shape[1], in.Shape[2]
	dw, dh := h, w
	if quarter == 2 {
		dw, dh = w, h
	}
	if dw > math.MaxInt/dh || dw*dh > math.MaxInt/c {
		return Tensor{}, errors.New("pipeline: rotated tensor overflows")
	}
	out := Tensor{Shape: []int{c, dh, dw}, Data: make([]float32, c*dw*dh)}
	for ch := 0; ch < c; ch++ {
		src := in.Data[ch*h*w : (ch+1)*h*w]
		dst := out.Data[ch*dw*dh : (ch+1)*dw*dh]
		rotateInto(dst, src, h, w, dw, dh, quarter)
	}
	return out, nil
}

// rotatePlane rotates a rank-2 [H,W] tensor.
func rotatePlane(in Tensor, _ int, quarter int) (Tensor, error) {
	h, w := in.Shape[0], in.Shape[1]
	if quarter == 0 {
		out := Tensor{Shape: []int{h, w}, Data: append([]float32(nil), in.Data...)}
		return out, nil
	}
	dw, dh := h, w
	if quarter == 2 {
		dw, dh = w, h
	}
	out := Tensor{Shape: []int{dh, dw}, Data: make([]float32, dw*dh)}
	src := make([]float32, len(in.Data))
	copy(src, in.Data)
	rotateInto(out.Data, src, h, w, dw, dh, quarter)
	return out, nil
}

// rotateInto copies src (h x w) into dst (dh x dw) rotated clockwise by
// quarter turns, matching image.Rotate's exact pixel mapping.
func rotateInto(dst, src []float32, h, w, dw, dh, quarter int) {
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch quarter {
			case 1:
				sx, sy = y, h-1-x
			case 2:
				sx, sy = w-1-x, h-1-y
			case 3:
				sx, sy = w-1-y, x
			}
			dst[y*dw+x] = src[sy*w+sx]
		}
	}
}
