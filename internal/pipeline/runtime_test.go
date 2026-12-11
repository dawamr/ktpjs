// Package pipeline holds the OCR orchestration types. Phase 1 defines only
// the inference interface contracts; no pipeline logic exists yet.
package pipeline

import (
	"context"
	"testing"

	"ktp-ocr/internal/parser"
)

var _ Detector = fakeDetector{}
var _ Recognizer = fakeRecognizer{}

type fakeDetector struct{}

func (fakeDetector) Detect(_ context.Context, in Tensor) (Tensor, []parser.Box, error) {
	return in, nil, nil
}

type fakeRecognizer struct{}

func (fakeRecognizer) Recognize(_ context.Context, in Tensor) (Tensor, error) {
	return in, nil
}

func ones(n, v int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = v
	}
	return s
}

func TestTensorValidate(t *testing.T) {
	tests := []struct {
		name    string
		tensor  Tensor
		wantErr bool
	}{
		{"valid 2x3", Tensor{Shape: []int{2, 3}, Data: make([]float32, 6)}, false},
		{"zero dim", Tensor{Shape: []int{0}, Data: nil}, true},
		{"negative dim", Tensor{Shape: []int{2, -1}, Data: nil}, true},
		{"empty shape", Tensor{Shape: nil, Data: nil}, true},
		{"length mismatch", Tensor{Shape: []int{2, 3}, Data: make([]float32, 5)}, true},
		{"length mismatch too many", Tensor{Shape: []int{2, 3}, Data: make([]float32, 7)}, true},
		{"shape overflow", Tensor{Shape: ones(64, 2), Data: nil}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.tensor.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
