package pipeline

import (
	"context"
	"testing"

	"ktp-ocr/internal/parser"
	"ktp-ocr/pkg/ktp"
)

// syntheticLabelHitOnly stands in for a wrong-orientation candidate that still
// produces KTP label words: label hits push the score to exactly
// lowOrientationThreshold, yet no field parses to "ok". A card read this way is
// not upright; the search must keep trying later quarter turns.
func syntheticLabelHitOnly() []parser.TextLine {
	return []parser.TextLine{
		{Text: "NIK NAMA"},
		{Text: "ALAMAT AGAMA"},
	}
}

// TestOrientationLabelHitOnlyCandidateDoesNotStopTheSearch is the regression
// for the 90-degree card: rotating 90 (a quarter turn the wrong way) can yield
// a label-hit-only result scoring exactly 8. That must not end the search,
// because the correct 270 candidate scores only through ok fields, not through
// more label text. The best candidate is chosen across every tried angle.
func TestOrientationLabelHitOnlyCandidateDoesNotStopTheSearch(t *testing.T) {
	stub := &stageStub{linesFor: func(n int) []parser.TextLine {
		switch n {
		case 1:
			return syntheticNoise() // straight: wrong orientation
		case 2:
			return syntheticLabelHitOnly() // 90: labels only, score exactly 8, no ok field
		case 3:
			return syntheticNoise() // 180: still wrong
		default:
			return syntheticUpright() // 270: the readable card
		}
	}}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test"}
	result := p.Run(context.Background(), portraitTensor())
	if result.Meta.Status != ktp.ProcessingComplete {
		t.Fatalf("status = %q, want complete from the 270 candidate", result.Meta.Status)
	}
	if nik := result.Fields[ktp.FieldNIK]; nik.Status != ktp.StatusOK || nik.Value == nil || *nik.Value != "3201010101800001" {
		t.Fatalf("nik = %q %v, want ok 3201010101800001", nik.Status, nik.Value)
	}
	if stub.calls != 4 {
		t.Fatalf("detect calls = %d, want 4 (label-hit-only 90 must not stop the search)", stub.calls)
	}
}

// TestOrientationLabelHitOnlyScoreIsAtThreshold locks the premise of the
// regression above: label hits alone can reach the low-score threshold with no
// ok field, so the score gate alone cannot decide "readable".
func TestOrientationLabelHitOnlyScoreIsAtThreshold(t *testing.T) {
	lines := syntheticLabelHitOnly()
	result := parser.ParseLines(lines)
	score := orientationScore(result, lines)
	if score != lowOrientationThreshold {
		t.Fatalf("score = %d, want %d (label hits only)", score, lowOrientationThreshold)
	}
	if isLowOrientationScore(score) {
		t.Fatalf("score %d must not be low (premise: the old gate stopped here)", score)
	}
	if n := okOrientationFields(result); n != 0 {
		t.Fatalf("ok fields = %d, want 0 (labels alone parse nothing)", n)
	}
}
