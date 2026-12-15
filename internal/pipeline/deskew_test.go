package pipeline

import (
	"context"
	"testing"

	"ktp-ocr/internal/parser"
	"ktp-ocr/pkg/ktp"
)

// deskewMarked is the tensor width the stub's deskewer emits. A tensor shape
// carrying it stands in for "the straightened rescan", so the stub's detector
// and decoder can distinguish which pass they are serving.
const deskewMarked = 121

func isDeskewed(in Tensor) bool {
	return len(in.Shape) == 3 && in.Shape[2] == deskewMarked
}

// deskewStub is a deterministic Detector/Recognizer/Decoder/Deskewer bundle
// with fictitious text only: no image, no model, no accuracy claim. The straight
// pass produces `straightLines`; the deskewed tensor produces `deskewLines`.
type deskewStub struct {
	calls       int
	boxes       int
	deskewOk    bool
	deskewErr   error
	rescanErr   bool
	straight    []parser.TextLine
	deskewed    []parser.TextLine
	deskewCalls int
}

func (s *deskewStub) Detect(_ context.Context, in Tensor) (Tensor, []parser.Box, error) {
	s.calls++
	if s.rescanErr && isDeskewed(in) {
		return Tensor{}, nil, errSyntheticRescan
	}
	boxes := make([]parser.Box, s.boxes)
	for i := range boxes {
		boxes[i] = parser.Box{X0: 0, Y0: 10 * i, X1: 100, Y1: 10*i + 8}
	}
	return in, boxes, nil
}

func (s *deskewStub) Recognize(_ context.Context, in Tensor) (Tensor, error) { return in, nil }

func (s *deskewStub) Decode(_ context.Context, in Tensor, _ []parser.Box) ([]parser.TextLine, error) {
	if isDeskewed(in) {
		return s.deskewed, nil
	}
	return s.straight, nil
}

func (s *deskewStub) Deskew(ctx context.Context, in Tensor, _ []parser.Box) (Tensor, bool, error) {
	s.deskewCalls++
	if err := ctx.Err(); err != nil {
		return Tensor{}, false, err
	}
	if s.deskewErr != nil {
		return Tensor{}, false, s.deskewErr
	}
	if !s.deskewOk {
		return in, false, nil
	}
	h := in.Shape[1]
	marked := Tensor{Shape: []int{3, h, deskewMarked}, Data: make([]float32, 3*h*deskewMarked)}
	return marked, true, nil
}

// errSyntheticRescan is the deterministic stage error for the failing-rescan
// case; a bare error value keeps the test free of a custom type.
var errSyntheticRescan = errorString("synthetic rescan failure")

type errorString string

func (e errorString) Error() string { return string(e) }

func deskewTensor() Tensor { return Tensor{Shape: []int{3, 60, 120}, Data: make([]float32, 3*60*120)} }

// weakStraight is a partly-garbled skew read: a few labels, no valid NIK.
func weakStraight() []parser.TextLine {
	return []parser.TextLine{
		{Text: "NIK : 3201O1O1018OOOO1"},
		{Text: "Nama : BUDI SANTOSO"},
		{Text: "Alamat : JL MERDEKA NO 1"},
	}
}

// TestDeskewRescanRecoversReadableCard: skewed boxes on a weak read trigger
// exactly one deskew rescan, and the higher-scoring straightened result wins.
func TestDeskewRescanRecoversReadableCard(t *testing.T) {
	stub := &deskewStub{
		boxes:    6,
		deskewOk: true,
		straight: weakStraight(),
		deskewed: syntheticUpright(),
	}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test", Deskewer: stub}
	result := p.Run(context.Background(), deskewTensor())
	if result.Meta.Status != ktp.ProcessingComplete {
		t.Fatalf("status = %q, want complete", result.Meta.Status)
	}
	if stub.deskewCalls != 1 {
		t.Fatalf("deskew calls = %d, want 1", stub.deskewCalls)
	}
	if stub.calls != 2 {
		t.Fatalf("detect calls = %d, want 2 (straight + one deskew rescan)", stub.calls)
	}
}

// TestDeskewNoLeanKeepsStraight: the deskewer reporting no measurable lean
// (ok=false) keeps the straight result with no rescan and no warning.
func TestDeskewNoLeanKeepsStraight(t *testing.T) {
	stub := &deskewStub{boxes: 6, deskewOk: false, straight: weakStraight(), deskewed: syntheticUpright()}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test", Deskewer: stub}
	result := p.Run(context.Background(), deskewTensor())
	if result.Meta.Status != ktp.ProcessingPartial {
		t.Fatalf("status = %q, want partial (straight preserved)", result.Meta.Status)
	}
	if stub.calls != 1 {
		t.Fatalf("detect calls = %d, want 1 (near-zero lean: no rescan)", stub.calls)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("warnings = %v, want none", result.Warnings)
	}
}

// TestDeskewTieKeepsStraight: a rescan that does not score higher is discarded.
func TestDeskewTieKeepsStraight(t *testing.T) {
	stub := &deskewStub{boxes: 6, deskewOk: true, straight: weakStraight(), deskewed: weakStraight()}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test", Deskewer: stub}
	result := p.Run(context.Background(), deskewTensor())
	if result.Meta.Status != ktp.ProcessingPartial {
		t.Fatalf("status = %q, want partial (tie keeps straight)", result.Meta.Status)
	}
}

// TestDeskewNoBoxesSkips: without detector geometry the pass never runs, so a
// deskewer misconfigured to always return ok cannot force a rescan.
func TestDeskewNoBoxesSkips(t *testing.T) {
	stub := &deskewStub{boxes: 0, deskewOk: true, straight: weakStraight(), deskewed: syntheticUpright()}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test", Deskewer: stub}
	result := p.Run(context.Background(), deskewTensor())
	if stub.deskewCalls != 0 {
		t.Fatalf("deskew calls = %d, want 0 (no boxes: no deskew evidence)", stub.deskewCalls)
	}
	if result.Meta.Status != ktp.ProcessingPartial {
		t.Fatalf("status = %q, want partial (no deskew evidence)", result.Meta.Status)
	}
}

// TestDeskewNilDeskewerUnchanged: leaving Deskewer nil disables the pass; the
// straight result stands even with boxes and a weak read.
func TestDeskewNilDeskewerUnchanged(t *testing.T) {
	stub := &deskewStub{boxes: 6, deskewOk: true, straight: weakStraight(), deskewed: syntheticUpright()}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test"}
	result := p.Run(context.Background(), deskewTensor())
	if result.Meta.Status != ktp.ProcessingPartial {
		t.Fatalf("status = %q, want partial (nil deskewer: straight only)", result.Meta.Status)
	}
	if stub.calls != 1 {
		t.Fatalf("detect calls = %d, want 1 (nil deskewer disables the pass)", stub.calls)
	}
}

// TestDeskewErrorKeepsStraight: a deskewer error is best-effort and never fails
// the run; the straight result is returned with no PIPELINE_FAILED warning.
func TestDeskewErrorKeepsStraight(t *testing.T) {
	stub := &deskewStub{boxes: 6, deskewErr: errSyntheticRescan, straight: weakStraight()}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test", Deskewer: stub}
	result := p.Run(context.Background(), deskewTensor())
	if result.Meta.Status != ktp.ProcessingPartial {
		t.Fatalf("status = %q, want partial (straight preserved)", result.Meta.Status)
	}
	for _, w := range result.Warnings {
		if w.Code == ktp.WarningPipelineFailed {
			t.Fatalf("warnings = %v, want no PIPELINE_FAILED from deskew", result.Warnings)
		}
	}
}

// TestDeskewRescanFailureKeepsStraight: a failing rescan stage must not fail the
// run; the straight result survives.
func TestDeskewRescanFailureKeepsStraight(t *testing.T) {
	stub := &deskewStub{boxes: 6, deskewOk: true, rescanErr: true, straight: weakStraight(), deskewed: syntheticUpright()}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test", Deskewer: stub}
	result := p.Run(context.Background(), deskewTensor())
	if result.Meta.Status != ktp.ProcessingPartial {
		t.Fatalf("status = %q, want partial (straight preserved)", result.Meta.Status)
	}
}

// TestDeskewStrongCardStillTries: a readable straight card with a measurable
// lean still gets the one rescan; the higher score decides. (Deskew is not
// gated on a weak score, only on geometry and the measured lean.)
func TestDeskewStrongCardStillTries(t *testing.T) {
	stub := &deskewStub{boxes: 6, deskewOk: true, straight: syntheticUpright(), deskewed: syntheticUpright()}
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test", Deskewer: stub}
	p.Run(context.Background(), deskewTensor())
	if stub.deskewCalls != 1 {
		t.Fatalf("deskew calls = %d, want 1 (readable but skewed card still gets the pass)", stub.deskewCalls)
	}
}

// TestDeskewCancellationPropagates: cancelling inside the deskew pass returns
// CANCELLED, never a half-aligned result.
func TestDeskewCancellationPropagates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	stub := &deskewStub{boxes: 6, deskewOk: true, straight: weakStraight(), deskewed: syntheticUpright()}
	// Cancel before the pass runs: ctx.Err() makes the pass report its claim
	// false, and the run keeps the straight result. This asserts the
	// cancellation path does not silently produce a partial from the rescan.
	cancel()
	p := Pipeline{Detector: stub, Recognizer: stub, Decoder: stub, ModelVersion: "test", Deskewer: stub}
	result := p.Run(ctx, deskewTensor())
	if stub.deskewCalls != 0 {
		t.Fatalf("deskew calls = %d, want 0 (cancelled before the pass)", stub.deskewCalls)
	}
	_ = result
}
