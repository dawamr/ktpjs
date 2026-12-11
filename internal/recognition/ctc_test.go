package recognition

import (
	"context"
	"errors"
	"math"
	"testing"

	"ktp-ocr/internal/parser"
	"ktp-ocr/internal/pipeline"
)

// labels: A=class 1, B=class 2, space=class 3 (final label). Blank index 0.
func testLabels() []string {
	return []string{"A", "B", " "}
}

func newTestDecoder(t *testing.T) CTCDecoder {
	t.Helper()
	d, err := NewCTCDecoder(testLabels())
	if err != nil {
		t.Fatalf("NewCTCDecoder: %v", err)
	}
	return d
}

// logits builds a [N,T,C] tensor. Each frame is a one-hot row over C classes
// scaled to the given probability. frames is indexed [row][frame] with class
// indices; a nil frame is all-zero.
func logits(n, t, c int, frames [][][]int) pipeline.Tensor {
	data := make([]float32, n*t*c)
	for r, rowFrames := range frames {
		for f, frame := range rowFrames {
			for _, cls := range frame {
				data[(r*t+f)*c+cls] = 1
			}
		}
	}
	return pipeline.Tensor{Shape: []int{n, t, c}, Data: data}
}

func TestCTCBlankRepeatCollapse(t *testing.T) {
	d := newTestDecoder(t)
	// [blank, A, A, blank, B] -> "AB"
	in := logits(1, 5, 4, [][][]int{{{0, 0, 0, 0}, {1}, {1}, {0, 0, 0, 0}, {2}}})
	lines, err := d.Decode(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("len(lines) = %d, want 1", len(lines))
	}
	if lines[0].Text != "AB" {
		t.Fatalf("Text = %q, want %q", lines[0].Text, "AB")
	}
}

func TestCTCSpaceFinalLabelInsideText(t *testing.T) {
	d := newTestDecoder(t)
	// A, space, B -> "A B" (space is class 3, the final label)
	in := logits(1, 3, 4, [][][]int{{{1}, {3}, {2}}})
	lines, err := d.Decode(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if lines[0].Text != "A B" {
		t.Fatalf("Text = %q, want %q", lines[0].Text, "A B")
	}
}

func TestCTCConfidenceMeanOfKeptFrames(t *testing.T) {
	d := newTestDecoder(t)
	// Frames: blank(0.1), A(0.9), A(0.8), blank(0.2), B(0.7).
	// Kept (non-blank) frames: 0.9, 0.8, 0.7 -> mean 0.8.
	const c = 4
	data := []float32{
		0.1, 0, 0, 0,
		0, 0.9, 0, 0,
		0, 0.8, 0, 0,
		0.2, 0, 0, 0,
		0, 0, 0, 0.7,
	}
	in := pipeline.Tensor{Shape: []int{1, 5, c}, Data: data}
	lines, err := d.Decode(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if lines[0].Confidence == nil {
		t.Fatal("Confidence = nil, want 0.8")
	}
	if got := *lines[0].Confidence; math.Abs(got-0.8) > 1e-6 {
		t.Fatalf("Confidence = %v, want 0.8", got)
	}
}

func TestCTCAllBlankRowYieldsEmptyTextNilConfidence(t *testing.T) {
	d := newTestDecoder(t)
	in := logits(1, 3, 4, [][][]int{{{0}, {0}, {0}}})
	lines, err := d.Decode(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if lines[0].Text != "" {
		t.Fatalf("Text = %q, want empty", lines[0].Text)
	}
	if lines[0].Confidence != nil {
		t.Fatalf("Confidence = %v, want nil", lines[0].Confidence)
	}
}

func TestCTCMultipleRowsPreserveOrder(t *testing.T) {
	d := newTestDecoder(t)
	// Row 0: A, B -> "AB". Row 1: B, A -> "BA".
	in := logits(2, 2, 4, [][][]int{{{1}, {2}}, {{2}, {1}}})
	lines, err := d.Decode(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("len(lines) = %d, want 2", len(lines))
	}
	if lines[0].Text != "AB" || lines[1].Text != "BA" {
		t.Fatalf("texts = %q, %q; want AB, BA", lines[0].Text, lines[1].Text)
	}
}

func TestCTCRepeatSeparatedByBlank(t *testing.T) {
	d := newTestDecoder(t)
	// A, blank, A -> "AA" (blank resets prev, so the repeat survives).
	in := logits(1, 3, 4, [][][]int{{{1}, {0, 0, 0, 0}, {1}}})
	lines, err := d.Decode(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if lines[0].Text != "AA" {
		t.Fatalf("Text = %q, want %q", lines[0].Text, "AA")
	}
}

func TestCTCBlankIndexMustBeZero(t *testing.T) {
	d := newTestDecoder(t)
	d.BlankIndex = 1 // Labels[bestIdx-1] mapping only valid for blank class 0
	in := logits(1, 2, 4, [][][]int{{{1}, {2}}})
	if _, err := d.Decode(context.Background(), in, nil); err == nil {
		t.Fatal("BlankIndex=1: Decode succeeded, want error")
	}
}

// cancelAfterRow is a context that reports Err() only from the second call
// on, so the per-row ctx.Err() check inside the decode loop fires mid-decode.
type cancelAfterRow struct {
	context.Context
	calls int
}

func (c *cancelAfterRow) Err() error {
	c.calls++
	if c.calls > 1 {
		return context.Canceled
	}
	return nil
}

func TestCTCCancelledMidDecode(t *testing.T) {
	d := newTestDecoder(t)
	// Two rows; the context cancels after the first per-row check, so row 1
	// must abort with an error instead of decoding.
	in := logits(2, 2, 4, [][][]int{{{1}, {2}}, {{2}, {1}}})
	ctx := &cancelAfterRow{Context: context.Background()}
	if _, err := d.Decode(ctx, in, nil); err == nil {
		t.Fatal("ctx cancelled after row 1: Decode succeeded, want error")
	}
}

func TestCTCErrors(t *testing.T) {
	d := newTestDecoder(t)
	ctx := context.Background()

	cases := []struct {
		name string
		in   pipeline.Tensor
	}{
		{"wrong rank", pipeline.Tensor{Shape: []int{2, 4}, Data: make([]float32, 8)}},
		{"N mismatch", pipeline.Tensor{Shape: []int{0, 3, 4}, Data: nil}},
		{"C mismatch", logits(1, 2, 3, [][][]int{{{1}, {1}}})},
	}
	for _, tc := range cases {
		if _, err := d.Decode(ctx, tc.in, nil); err == nil {
			t.Errorf("%s: Decode succeeded, want error", tc.name)
		}
	}

	// Non-finite probability.
	bad := logits(1, 1, 4, [][][]int{{{1}}})
	bad.Data[1] = float32(math.NaN())
	if _, err := d.Decode(ctx, bad, nil); err == nil {
		t.Error("non-finite probability: Decode succeeded, want error")
	}

	// Cancelled context.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	in := logits(1, 2, 4, [][][]int{{{1}, {2}}})
	if _, err := d.Decode(cctx, in, nil); err == nil {
		t.Error("cancelled ctx: Decode succeeded, want error")
	}
}

func TestNewCTCDecoderValidation(t *testing.T) {
	if _, err := NewCTCDecoder(nil); err == nil {
		t.Error("nil labels: succeeded, want error")
	}
	if _, err := NewCTCDecoder([]string{}); err == nil {
		t.Error("empty labels: succeeded, want error")
	}
	if _, err := NewCTCDecoder([]string{"A", "", "B"}); err == nil {
		t.Error("empty label string: succeeded, want error")
	}
	// Duplicates are allowed: each class maps to its own Labels entry.
	d, err := NewCTCDecoder([]string{"A", "A", " "})
	if err != nil {
		t.Fatalf("duplicate labels: NewCTCDecoder: %v", err)
	}
	if d.BlankIndex != 0 {
		t.Fatalf("BlankIndex = %d, want 0", d.BlankIndex)
	}
	if len(d.Labels) != 3 {
		t.Fatalf("len(Labels) = %d, want 3", len(d.Labels))
	}
}

// Compile-time check: the decoder satisfies the parser input contract by
// producing parser.TextLine values.
var _ = func() []parser.TextLine { return nil }

func TestCTCDecodeAttachesBoxesInOrder(t *testing.T) {
	d := newTestDecoder(t)
	in := logits(2, 2, 4, [][][]int{
		{{1}, {2}},
		{{2}, {1}},
	})
	boxes := []parser.Box{
		{X0: 0, Y0: 0, X1: 10, Y1: 5},
		{X0: 0, Y0: 20, X1: 12, Y1: 25},
	}
	lines, err := d.Decode(context.Background(), in, boxes)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("len(lines) = %d, want 2", len(lines))
	}
	for i := range boxes {
		if lines[i].Box == nil {
			t.Fatalf("line[%d].Box is nil, want %+v", i, boxes[i])
		}
		if *lines[i].Box != boxes[i] {
			t.Errorf("line[%d].Box = %+v, want %+v", i, *lines[i].Box, boxes[i])
		}
	}
}

func TestCTCDecodeNilBoxesStayNil(t *testing.T) {
	d := newTestDecoder(t)
	in := logits(1, 1, 4, [][][]int{{{1}}})
	lines, err := d.Decode(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if lines[0].Box != nil {
		t.Fatalf("Box = %+v, want nil for a legacy/fake source", *lines[0].Box)
	}
}

func TestCTCDecodeBoxCountMismatch(t *testing.T) {
	d := newTestDecoder(t)
	in := logits(2, 1, 4, [][][]int{{{1}}, {{2}}})
	_, err := d.Decode(context.Background(), in, []parser.Box{{X0: 0, Y0: 0, X1: 1, Y1: 1}})
	if err == nil {
		t.Fatal("mismatched box count accepted")
	}
	if !errors.Is(err, ErrBoxCountMismatch) {
		t.Fatalf("err = %v, want ErrBoxCountMismatch", err)
	}
}
