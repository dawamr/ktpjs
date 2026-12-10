// Tensor payload conversion helpers for the JS runner adapter. Untagged so
// the native test file adapter_native_test.go can exercise the conversion
// and validation logic (including the detector-output Validate() gate)
// without importing syscall/js.
package main

import (
	"encoding/binary"
	"fmt"
	"math"

	"ktp-ocr/internal/pipeline"
)

// tensorDataBytes encodes float32 tensor data as little-endian bytes for the
// bulk copy across the WASM boundary (rule 4: bulk typed-array copies, never
// element-wise js.Value conversion).
func tensorDataBytes(data []float32) []byte {
	raw := make([]byte, 4*len(data))
	for i, v := range data {
		binary.LittleEndian.PutUint32(raw[4*i:], math.Float32bits(v))
	}
	return raw
}

// tensorDataFromBytes decodes little-endian bytes back into float32 data.
func tensorDataFromBytes(raw []byte) ([]float32, error) {
	if len(raw)%4 != 0 {
		return nil, fmt.Errorf("adapter: payload data length %d is not a multiple of 4", len(raw))
	}
	out := make([]float32, len(raw)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
	}
	return out, nil
}

// buildTensor assembles a pipeline.Tensor from a decoded payload shape and
// data, and validates it before it is handed on. This is the gate the spike
// missed: an invalid tensor (shape/data mismatch, non-positive dimension)
// becomes a controlled error instead of panicking deeper in the pipeline.
func buildTensor(shape []int, raw []byte) (pipeline.Tensor, error) {
	if len(shape) == 0 {
		return pipeline.Tensor{}, fmt.Errorf("adapter: payload shape is empty")
	}
	data, err := tensorDataFromBytes(raw)
	if err != nil {
		return pipeline.Tensor{}, err
	}
	tsr := pipeline.Tensor{Shape: shape, Data: data}
	if err := tsr.Validate(); err != nil {
		return pipeline.Tensor{}, fmt.Errorf("adapter: payload tensor invalid: %w", err)
	}
	return tsr, nil
}

// maxTensorRank caps the accepted tensor rank. Real tensor ranks are small
// (1-4); a longer shape array is malformed runner output, and rejecting it
// before make([]int, n) stops a runner-controlled length from driving the
// allocation.
const maxTensorRank = 8

// checkShapeRank validates a payload shape rank before it is used to
// allocate. Kept pure so the native tests can exercise it without
// syscall/js.
func checkShapeRank(n int) error {
	if n > maxTensorRank {
		return malformedResultError(fmt.Sprintf("shape rank %d exceeds maximum %d", n, maxTensorRank))
	}
	return nil
}

// tensorPayload validates the decoded shape/data pair before the JS-side
// result value is converted. Shape and data must exist and agree.
func validatePayloadDims(shape []int, dataLen int) error {
	if len(shape) == 0 {
		return fmt.Errorf("adapter: payload has no shape")
	}
	size := 1
	for _, d := range shape {
		if d <= 0 {
			return fmt.Errorf("adapter: payload has non-positive dimension %d", d)
		}
		if size > math.MaxInt/d {
			return fmt.Errorf("adapter: payload shape overflows")
		}
		size *= d
	}
	if dataLen != 4*size {
		return fmt.Errorf("adapter: payload data length %d does not match shape %v", dataLen, shape)
	}
	return nil
}
