// THROWAWAY Phase 3 spike helpers (plan Task 5). Untagged so the native test
// file memory_test.go can exercise the pure logic without syscall/js.
package main

import (
	"encoding/binary"
	"math"
	"sort"
)

// probeTensorSizes are the representative float32 tensor sizes (bytes) used by
// the Task 5 integrity and benchmark probes.
var probeTensorSizes = []int{1 << 10, 1 << 20, 16 << 20, 64 << 20}

// sampleStats is the summary of one benchmark sample set. No pass threshold is
// derived from it; the owner judges the raw numbers.
type sampleStats struct {
	N        int     `json:"n"`
	MinMs    float64 `json:"minMs"`
	MaxMs    float64 `json:"maxMs"`
	MeanMs   float64 `json:"meanMs"`
	MedianMs float64 `json:"medianMs"`
	StdDevMs float64 `json:"stdDevMs"`
}

// summarize computes the sample summary. It panics on empty input: an empty
// sample set must never produce invented statistics.
func summarize(ms []float64) sampleStats {
	if len(ms) == 0 {
		panic("spike: summarize of empty sample set")
	}
	sorted := append([]float64(nil), ms...)
	sort.Float64s(sorted)
	sum := 0.0
	for _, v := range sorted {
		sum += v
	}
	mean := sum / float64(len(sorted))
	variance := 0.0
	for _, v := range sorted {
		variance += (v - mean) * (v - mean)
	}
	variance /= float64(len(sorted))
	median := sorted[len(sorted)/2]
	if len(sorted)%2 == 0 {
		median = (sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2
	}
	return sampleStats{
		N:        len(sorted),
		MinMs:    sorted[0],
		MaxMs:    sorted[len(sorted)-1],
		MeanMs:   mean,
		MedianMs: median,
		StdDevMs: math.Sqrt(variance),
	}
}

// perMB converts a milliseconds measurement over n bytes to ms per MiB.
func perMB(ms float64, n int) float64 {
	return ms / (float64(n) / (1 << 20))
}

// fillTensor produces a deterministic pseudo-random float32 tensor of n
// elements from a 32-bit xorshift seed. Values stay finite and normal so
// byte-for-byte round-trip comparison is well defined.
func fillTensor(seed uint32, n int) []float32 {
	out := make([]float32, n)
	x := seed
	if x == 0 {
		x = 1
	}
	for i := range out {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		out[i] = float32(int32(x)) / float32(math.MaxInt32)
	}
	return out
}

// equalFloat32Slice reports byte-for-byte value equality of two float32
// slices. (The js/wasm-tagged copy in bridge_js_wasm.go is named equalFloat32.)
func equalFloat32Slice(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// checksum32 is the FNV-1a checksum over the little-endian bytes of data, used
// as a cheap integrity witness between full byte-for-byte comparisons.
func checksum32(data []float32) uint32 {
	const offset32 = 2166136261
	const prime32 = 16777619
	var buf [4]byte
	h := uint32(offset32)
	for _, v := range data {
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(v))
		for _, b := range buf {
			h ^= uint32(b)
			h *= prime32
		}
	}
	return h
}
