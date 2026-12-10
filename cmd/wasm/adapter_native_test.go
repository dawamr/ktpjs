// Native tests for the pure tensor-payload helpers (no syscall/js import;
// this file never compiles under GOOS=js). Plan Task 3 Step 1. Includes the
// reviewer-note gate: the detector's output tensor is validated before it
// is passed on in the adapter path.
package main

import (
	"math"
	"strings"
	"testing"

	"ktp-ocr/internal/pipeline"
)

func TestTensorDataBytesRoundTrip(t *testing.T) {
	in := []float32{0, 0.5, -1.25, math.MaxFloat32, 1234.5678}
	raw := tensorDataBytes(in)
	if len(raw) != 4*len(in) {
		t.Fatalf("encoded %d bytes, want %d", len(raw), 4*len(in))
	}
	out, err := tensorDataFromBytes(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	for i := range in {
		if math.Float32bits(in[i]) != math.Float32bits(out[i]) {
			t.Fatalf("element %d: got %v, want %v", i, out[i], in[i])
		}
	}
}

func TestTensorDataFromBytesRejectsBadLength(t *testing.T) {
	if _, err := tensorDataFromBytes([]byte{1, 2, 3}); err == nil {
		t.Fatal("non-multiple-of-4 length must be rejected")
	}
}

func TestBuildTensorValidatesOutput(t *testing.T) {
	shape := []int{2, 3}
	raw := tensorDataBytes(make([]float32, 6))
	tsr, err := buildTensor(shape, raw)
	if err != nil {
		t.Fatalf("valid payload rejected: %v", err)
	}
	if err := tsr.Validate(); err != nil {
		t.Fatalf("built tensor invalid: %v", err)
	}
	if len(tsr.Data) != 6 {
		t.Fatalf("data length %d, want 6", len(tsr.Data))
	}
}

func TestBuildTensorRejectsInvalidOutput(t *testing.T) {
	// Reviewer note: the detector's output tensor must be validated before
	// it is passed on. Each of these malformed payloads must become a
	// controlled error, never a panic.
	cases := []struct {
		name  string
		shape []int
		data  []float32
	}{
		{"empty shape", nil, nil},
		{"data length mismatch", []int{2, 3}, make([]float32, 5)},
		{"non-positive dimension", []int{0, 3}, make([]float32, 0)},
		{"negative dimension", []int{-2, 3}, make([]float32, 0)},
	}
	for _, c := range cases {
		if _, err := buildTensor(c.shape, tensorDataBytes(c.data)); err == nil {
			t.Errorf("%s: malformed detector output accepted", c.name)
		}
	}
}

func TestBuildTensorRejectsBadByteLength(t *testing.T) {
	if _, err := buildTensor([]int{2}, []byte{1, 2, 3}); err == nil {
		t.Fatal("byte length not a multiple of 4 must be rejected")
	}
	if _, err := buildTensor([]int{2}, make([]byte, 4)); err == nil {
		t.Fatal("byte length must match prod(shape)*4")
	}
}

func TestCheckShapeRank(t *testing.T) {
	if err := checkShapeRank(1); err != nil {
		t.Fatalf("rank 1 rejected: %v", err)
	}
	if err := checkShapeRank(maxTensorRank); err != nil {
		t.Fatalf("rank %d rejected: %v", maxTensorRank, err)
	}
	err := checkShapeRank(maxTensorRank + 1)
	if err == nil {
		t.Fatalf("rank %d must be rejected as malformed", maxTensorRank+1)
	}
	if s := err.Error(); !strings.Contains(s, "bridge: malformed result") {
		t.Fatalf("error %q must contain \"bridge: malformed result\"", s)
	}
}

func TestValidatePayloadDims(t *testing.T) {
	if err := validatePayloadDims([]int{2, 3}, 24); err != nil {
		t.Fatalf("valid dims rejected: %v", err)
	}
	cases := []struct {
		name    string
		shape   []int
		dataLen int
	}{
		{"no shape", nil, 0},
		{"non-positive dim", []int{2, 0}, 8},
		{"length mismatch", []int{2, 3}, 20},
		{"overflow", []int{math.MaxInt, math.MaxInt}, 4},
	}
	for _, c := range cases {
		if err := validatePayloadDims(c.shape, c.dataLen); err == nil {
			t.Errorf("%s: malformed payload dims accepted", c.name)
		}
	}
}

// Compile-time guard: the adapter helpers work on pipeline.Tensor, the
// unstable Phase 3 contract type.
var _ = pipeline.Tensor{}
