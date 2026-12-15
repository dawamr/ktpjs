package pipeline

import (
	"context"
	"errors"
	"testing"
	"time"

	"ktp-ocr/internal/parser"
	"ktp-ocr/pkg/ktp"
)

// stageStub is a deterministic Detector/Recognizer/Decoder triple that returns
// synthetic text lines based on a per-call script. No model, no image: the
// fixtures are fictitious values only, and the script stands in for how many
// rotations a synthetic card needs before its text is readable.
type stageStub struct {
	// calls counts Detect invocations; linesFor decides the output per call.
	calls int
	// linesFor returns the decoded lines for call n (1-based).
	linesFor func(n int) []parser.TextLine
	// failFrom makes every Detect at or after this call return an error (0
	// disables it).
	failFrom int
	// cancelAfter, when non-zero, cancels the context after that many calls.
	cancelAfter int
	cancel      context.CancelFunc
}

func (s *stageStub) Detect(ctx context.Context, in Tensor) (Tensor, []parser.Box, error) {
	s.calls++
	if s.cancelAfter > 0 && s.calls == s.cancelAfter {
		s.cancel()
		<-ctx.Done()
		return Tensor{}, nil, ctx.Err()
	}
	if s.failFrom > 0 && s.calls >= s.failFrom {
		return Tensor{}, nil, errors.New("synthetic runner failure")
	}
	return in, nil, nil
}

func (s *stageStub) Recognize(_ context.Context, in Tensor) (Tensor, error) { return in, nil }

func (s *stageStub) Decode(_ context.Context, _ Tensor, _ []parser.Box) ([]parser.TextLine, error) {
	if s.linesFor == nil {
		return nil, nil
	}
	return s.linesFor(s.calls), nil
}

// syntheticUpright is a fictitious synthetic card's text, readable only when
// the card is upright: a valid NIK plus several readable fields.
func syntheticUpright() []parser.TextLine {
	return []parser.TextLine{
		{Text: "NIK : 3201010101800001"},
		{Text: "Nama : BUDI SANTOSO"},
		{Text: "Tempat/Tgl Lahir : BANDUNG, 01-01-1980"},
		{Text: "Jenis Kelamin : LAKI-LAKI"},
		{Text: "Alamat : JL. MERDEKA NO. 1"},
		{Text: "Rt/Rw : 001/002"},
		{Text: "Kel/Desa : SUKAMAJU"},
		{Text: "Kecamatan : CIBEUNYING"},
		{Text: "Agama : ISLAM"},
		{Text: "Status Perkawinan : BELUM MENIKAH"},
		{Text: "Pekerjaan : KARYAWAN"},
		{Text: "Kewarganegaraan : WNI"},
		{Text: "Berlaku Hingga : SEUMUR HIDUP"},
	}
}

// syntheticNoise stands in for a card read at the wrong orientation: real
// lettering (so it is not mistaken for a blank frame) that parses to no
// usable field.
func syntheticNoise() []parser.TextLine {
	return []parser.TextLine{{Text: "QZX VBN MKP"}, {Text: "WRT PLK JHD"}}
}

func portraitTensor() Tensor { return Tensor{Shape: []int{3, 40, 20}, Data: make([]float32, 3*40*20)} }

// TestOrientationStraightStrongSkipsRotation proves the straight path pays
// nothing extra: a strong upright card makes exactly one detect call.
func TestOrientationStraightStrongSkipsRotation(t *testing.T) {
	stub := &stageStub{linesFor: func(int) []parser.TextLine { return syntheticUpright() }}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test"}
	result := p.Run(context.Background(), portraitTensor())
	if result.Meta.Status != ktp.ProcessingComplete {
		t.Fatalf("status = %q, want complete", result.Meta.Status)
	}
	if stub.calls != 1 {
		t.Fatalf("detect calls = %d, want 1 (no rotation on a strong card)", stub.calls)
	}
}

// TestOrientationUpsideDownPortraitPicksRotated: a portrait card readable
// only after 180 is returned from the rotated candidate, not the straight
// noise, and every stage is deterministic.
func TestOrientationUpsideDownPortraitPicksRotated(t *testing.T) {
	stub := &stageStub{linesFor: func(n int) []parser.TextLine {
		if n == 1 {
			return syntheticNoise() // straight: wrong orientation
		}
		return syntheticUpright() // after a rotation the card is readable
	}}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test"}
	result := p.Run(context.Background(), portraitTensor())
	if result.Meta.Status != ktp.ProcessingComplete {
		t.Fatalf("status = %q, want complete from a rotated card", result.Meta.Status)
	}
	if nik := result.Fields[ktp.FieldNIK]; nik.Status != ktp.StatusOK || nik.Value == nil || *nik.Value != "3201010101800001" {
		t.Fatalf("nik = %q %v, want ok 3201010101800001", nik.Status, nik.Value)
	}
	if stub.calls != 2 {
		t.Fatalf("detect calls = %d, want 2 (straight + first candidate wins)", stub.calls)
	}
	if result.Meta.ModelVersion != "test" {
		t.Fatalf("modelVersion = %q, want test", result.Meta.ModelVersion)
	}
}

// TestOrientationLandscapeTries180Only asserts the candidate schedule: a
// landscape tensor is bounded to a single 180 candidate, a portrait tensor to
// the three quarter turns in a fixed order.
func TestOrientationLandscapeTries180Only(t *testing.T) {
	land := orientationCandidates(Tensor{Shape: []int{3, 20, 40}})
	if len(land) != 1 || land[0] != 180 {
		t.Fatalf("landscape candidates = %v, want [180]", land)
	}
	port := orientationCandidates(portraitTensor())
	want := []int{90, 180, 270}
	if len(port) != len(want) {
		t.Fatalf("portrait candidates = %v, want %v", port, want)
	}
	for i := range want {
		if port[i] != want[i] {
			t.Fatalf("portrait candidates = %v, want %v", port, want)
		}
	}
	// A rank it does not understand yields no candidates (straight result).
	if got := orientationCandidates(Tensor{Shape: []int{1, 2, 3, 4}}); got != nil {
		t.Fatalf("rank-4 candidates = %v, want nil", got)
	}
}

// TestOrientationTieKeepsStraight: when no rotated candidate beats the
// straight score, the straight result survives untouched (no new warning).
func TestOrientationTieKeepsStraight(t *testing.T) {
	stub := &stageStub{linesFor: func(int) []parser.TextLine { return syntheticNoise() }}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test"}
	result := p.Run(context.Background(), portraitTensor())
	if result.Meta.Status != ktp.ProcessingPartial {
		t.Fatalf("status = %q, want partial", result.Meta.Status)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("warnings = %v, want none (a tie keeps the straight result)", result.Warnings)
	}
	if stub.calls != 4 {
		t.Fatalf("detect calls = %d, want 4 (straight + 3 tied candidates)", stub.calls)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("tied run must not add a document warning")
	}
}

// TestOrientationCandidateRunnerFailureKeepsStraight: a rotated candidate
// whose runner fails must not fail the run; the straight result is returned.
func TestOrientationCandidateRunnerFailureKeepsStraight(t *testing.T) {
	stub := &stageStub{
		linesFor: func(int) []parser.TextLine { return syntheticNoise() },
		failFrom: 2, // straight succeeds; every candidate fails
	}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test"}
	result := p.Run(context.Background(), portraitTensor())
	if result.Meta.Status != ktp.ProcessingPartial {
		t.Fatalf("status = %q, want partial (straight preserved)", result.Meta.Status)
	}
	for _, w := range result.Warnings {
		if w.Code == ktp.WarningPipelineFailed {
			t.Fatalf("warnings = %v, want no PIPELINE_FAILED from a candidate", result.Warnings)
		}
	}
}

// TestOrientationCancellationMidRotation: cancelling while the straight pass
// is weak returns CANCELLED for the next candidate, never a rotated result.
func TestOrientationCancellationMidRotation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stub := &stageStub{
		linesFor:    func(int) []parser.TextLine { return syntheticNoise() },
		cancelAfter: 1,
		cancel:      cancel,
	}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test"}
	// Give the cancel a moment so the straight pass completes before the
	// next iteration's ctx check.
	go func() {
		time.Sleep(2 * time.Millisecond)
	}()
	result := p.Run(ctx, portraitTensor())
	if result.Meta.Status != ktp.ProcessingFailed {
		t.Fatalf("status = %q, want failed (cancelled)", result.Meta.Status)
	}
	found := false
	for _, w := range result.Warnings {
		if w.Code == ktp.WarningCancelled {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v, want CANCELLED", result.Warnings)
	}
}

// TestOrientationStrongResultNotOverridden: when the straight pass already
// scores high, even a "better" candidate is never run, so the result and its
// warning order are byte-for-byte the straight path's.
func TestOrientationStrongResultNotOverridden(t *testing.T) {
	stub := &stageStub{linesFor: func(int) []parser.TextLine { return syntheticUpright() }}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test"}
	got := p.Run(context.Background(), portraitTensor())
	if got.Meta.Status != ktp.ProcessingComplete {
		t.Fatalf("status = %q, want complete", got.Meta.Status)
	}
	if stub.calls != 1 {
		t.Fatalf("detect calls = %d, want 1 (strong straight card is never rotated)", stub.calls)
	}
}

// TestRotateTensorMapsExactly verifies the pipeline's internal rotation
// matches image.Rotate for a small rank-3 tensor and rejects bad angles.
func TestRotateTensorMapsExactly(t *testing.T) {
	in := Tensor{Shape: []int{1, 2, 3}, Data: []float32{1, 2, 3, 4, 5, 6}}
	cw, err := rotateTensor(in, 90)
	if err != nil {
		t.Fatalf("rotate 90: %v", err)
	}
	if cw.Shape[0] != 1 || cw.Shape[1] != 3 || cw.Shape[2] != 2 {
		t.Fatalf("cw shape = %v, want [1 3 2]", cw.Shape)
	}
	wantCW := []float32{4, 1, 5, 2, 6, 3}
	for i := range wantCW {
		if cw.Data[i] != wantCW[i] {
			t.Fatalf("cw.Data[%d] = %v, want %v", i, cw.Data[i], wantCW[i])
		}
	}
	back, err := rotateTensor(cw, 270)
	if err != nil {
		t.Fatalf("rotate 270: %v", err)
	}
	for i := range in.Data {
		if back.Data[i] != in.Data[i] {
			t.Fatalf("round trip Data[%d] = %v, want %v", i, back.Data[i], in.Data[i])
		}
	}
	if _, err := rotateTensor(in, 45); err == nil {
		t.Fatalf("rotate 45 = nil error, want rejection")
	}
	if _, err := rotateTensor(Tensor{Shape: []int{1, 1, 1, 1, 1}, Data: []float32{0}}, 90); err == nil {
		t.Fatalf("rank-5 rotate = nil error, want rejection")
	}
}

// TestOrientationScoreBeatsNoise checks the score's inputs deterministically:
// label text, a valid NIK and ok fields raise the score above pure noise, and
// the low-score gate matches.
func TestOrientationScoreBeatsNoise(t *testing.T) {
	noise := ktp.Result{Fields: map[ktp.FieldName]ktp.FieldResult{}}
	weak := orientationScore(noise, syntheticNoise())
	strongResult := runLayoutRows(syntheticUpright())
	strong := orientationScore(strongResult, syntheticUpright())
	if strong <= weak {
		t.Fatalf("strong score %d must exceed noise score %d", strong, weak)
	}
	if !isLowOrientationScore(weak) {
		t.Fatalf("noise score %d must be below the low threshold", weak)
	}
	if isLowOrientationScore(strong) {
		t.Fatalf("strong score %d must not be low", strong)
	}
}
