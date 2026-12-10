// THROWAWAY Phase 3 spike tests (plan Task 5). Native-only: exercises the
// pure memory-probe helpers without syscall/js. The js/wasm scenarios live in
// memory_js_wasm.go and run through the Node harness.
package main

import (
	"math"
	"testing"

	"ktp-ocr/internal/pipeline"
)

func TestSummarizeKnownSamples(t *testing.T) {
	ms := []float64{2, 1, 4, 3, 5}
	s := summarize(ms)
	if s.N != 5 {
		t.Fatalf("N = %d, want 5", s.N)
	}
	if s.MinMs != 1 || s.MaxMs != 5 {
		t.Fatalf("min/max = %v/%v, want 1/5", s.MinMs, s.MaxMs)
	}
	if s.MeanMs != 3 {
		t.Fatalf("mean = %v, want 3", s.MeanMs)
	}
	if s.MedianMs != 3 {
		t.Fatalf("median = %v, want 3", s.MedianMs)
	}
	// population stddev of 1..5 is sqrt(2)
	if math.Abs(s.StdDevMs-math.Sqrt2) > 1e-9 {
		t.Fatalf("stddev = %v, want %v", s.StdDevMs, math.Sqrt2)
	}
}

func TestSummarizeEvenCountMedian(t *testing.T) {
	s := summarize([]float64{4, 1, 2, 3})
	if s.MedianMs != 2.5 {
		t.Fatalf("median = %v, want 2.5", s.MedianMs)
	}
	if s.N != 4 {
		t.Fatalf("N = %d, want 4", s.N)
	}
}

func TestSummarizeEmptyPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("summarize of empty samples must panic (no invented statistics)")
		}
	}()
	summarize(nil)
}

func TestFillTensorDeterministic(t *testing.T) {
	a := fillTensor(7, 1000)
	b := fillTensor(7, 1000)
	if !equalFloat32Slice(a, b) {
		t.Fatal("same seed must produce identical tensors")
	}
	c := fillTensor(8, 1000)
	same := true
	for i := range a {
		if a[i] != c[i] {
			same = false
			break
		}
	}
	if same {
		t.Fatal("different seeds must produce different tensors")
	}
	for _, v := range a {
		if v != v || math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			t.Fatalf("fillTensor produced non-finite value %v", v)
		}
	}
}

func TestChecksum32StableAndSensitive(t *testing.T) {
	a := fillTensor(3, 512)
	ca := checksum32(a)
	if ca != checksum32(a) {
		t.Fatal("checksum must be deterministic")
	}
	b := append([]float32(nil), a...)
	b[5] += 1
	if ca == checksum32(b) {
		t.Fatal("checksum must change when one element changes")
	}
}

func TestProbeTensorsValidateAndMismatchFails(t *testing.T) {
	for _, n := range probeTensorSizes {
		in := pipeline.Tensor{Shape: []int{n}, Data: fillTensor(1, n)}
		if err := in.Validate(); err != nil {
			t.Fatalf("probe tensor size %d must validate: %v", n, err)
		}
	}
	bad := pipeline.Tensor{Shape: []int{1024}, Data: fillTensor(1, 512)}
	if err := bad.Validate(); err == nil {
		t.Fatal("shape/data mismatch must fail Validate")
	}
}

func TestPerMB(t *testing.T) {
	if got := perMB(10, 4<<20); math.Abs(got-2.5) > 1e-9 {
		t.Fatalf("perMB(10ms, 4MiB) = %v, want 2.5", got)
	}
}
