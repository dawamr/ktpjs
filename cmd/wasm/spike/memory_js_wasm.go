//go:build js && wasm

// THROWAWAY Phase 3 spike memory probes (plan Task 5). Measures Tensor copy
// integrity, repeated-call memory behavior, and boundary-copy / call-overhead
// costs on Node 26. Not the production adapter; see ADR-0001 (Proposed).
package main

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"runtime"
	"strings"
	"syscall/js"
	"time"
)

// runMemoryScenario executes a Task 5 probe and reports whether the scenario
// name belongs to this file. Each probe runs in its own Node process.
func runMemoryScenario(scenario string) (map[string]any, bool) {
	switch scenario {
	case "memory-integrity":
		return scenarioMemoryIntegrity(), true
	case "memory-benchmark":
		return scenarioMemoryBenchmark(), true
	case "memory-repeat-growth":
		return scenarioMemoryRepeatGrowth(), true
	case "memory-repeat-retain":
		return scenarioMemoryRepeatRetain(), true
	}
	return nil, false
}

// rawCall is the settled outcome of one Go->JS runner call that passes a
// prepared js.Value (a Uint8Array view) instead of an element-wise []interface{}.
type rawCall struct {
	result js.Value
	err    error
}

// callRunnerRaw invokes the fake JS runner with a prepared js.Value input,
// attaches exactly one onOK/onErr callback pair, parks the calling goroutine
// on a buffered channel, and waits for settlement, ctx cancellation or the
// bounded bridge timeout. Every terminal path releases both callbacks.
// The raw result js.Value is returned unconverted so the probe can time the
// copy-out separately from the settlement itself.
func callRunnerRaw(ctx context.Context, runner, input js.Value) (rc rawCall) {
	defer func() {
		if r := recover(); r != nil {
			rc = rawCall{err: fmt.Errorf("bridge: recovered JS exception: %v", r)}
		}
	}()

	done := make(chan rawCall, 2)
	onOK := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		done <- rawCall{result: args[0]}
		return nil
	})
	onErr := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		done <- rawCall{err: fmt.Errorf("bridge: promise rejected: %s", jsReasonDetail(args[0]))}
		return nil
	})
	defer onErr.Release()
	defer onOK.Release()

	promise := runner.Invoke(input)
	if promise.Type() != js.TypeObject {
		return rawCall{err: fmt.Errorf("js: runner did not return a Promise-like value (type %v)", promise.Type())}
	}
	promise.Call("then", onOK, onErr)

	select {
	case r := <-done:
		return r
	case <-ctx.Done():
		return rawCall{err: fmt.Errorf("bridge: context cancelled: %w", ctx.Err())}
	case <-time.After(bridgeCallTimeout):
		return rawCall{err: errBridgeAbandoned}
	}
}

// copyInJS allocates a fresh JS Uint8Array and copies src into it with
// js.CopyBytesToJS. It returns the copy time in nanoseconds. This is the
// Go->JS boundary copy under measurement (no shared/zero-copy optimization).
func copyInJS(src []byte) (js.Value, int64) {
	t0 := time.Now()
	dest := js.Global().Get("Uint8Array").New(len(src))
	js.CopyBytesToJS(dest, src)
	return dest, time.Since(t0).Nanoseconds()
}

// copyOutJS copies a JS Uint8Array back into dst with js.CopyBytesFromJS and
// returns the copy time in nanoseconds.
func copyOutJS(src js.Value, dst []byte) int64 {
	t0 := time.Now()
	js.CopyBytesToGo(dst, src)
	return time.Since(t0).Nanoseconds()
}

// jsComputeMs reads the compute time the JS fake runner recorded for the most
// recent call (performance.now around the doubling loop).
func jsComputeMs() float64 {
	v := js.Global().Get("__ktpMemComputeMs")
	if v.Type() != js.TypeNumber {
		return -1
	}
	return v.Float()
}

// wasmMemBytes reads the current WebAssembly.Memory buffer size through the
// runner-installed instrumentation callback. Returns -1 if unavailable.
func wasmMemBytes() int64 {
	f := js.Global().Get("__ktpWasmMemBytes")
	if f.Type() != js.TypeFunction {
		return -1
	}
	return int64(f.Invoke().Int())
}

// goHeapSnapshot records the Go heap counters available inside the wasm
// runtime. HeapAlloc/Sys are process-wide for the single-threaded runtime.
type goHeapSnapshot struct {
	HeapAlloc uint64 `json:"heapAlloc"`
	HeapSys   uint64 `json:"heapSys"`
	Sys       uint64 `json:"sys"`
}

func heapSnapshot() goHeapSnapshot {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return goHeapSnapshot{HeapAlloc: m.HeapAlloc, HeapSys: m.HeapSys, Sys: m.Sys}
}

// typedRoundTrip performs one full typed-array boundary round trip over data:
// copy in (Go->JS), fake runner compute (doubling, JS-timed), copy out
// (JS->Go), the Go-side byte->float32 conversion and the byte-for-byte
// verification. Each phase is timed separately; goConvertMs is the Go-side
// allocation + conversion + verification, which the boundary copies do not
// include.
func typedRoundTrip(ctx context.Context, runner js.Value, data []float32) (copyInMs, computeMs, copyOutMs, goConvertMs float64, err error) {
	src := float32Bytes(data)
	in, inNs := copyInJS(src)
	call := callRunnerRaw(ctx, runner, in)
	if call.err != nil {
		return 0, 0, 0, 0, call.err
	}
	tConvStart := time.Now()
	out := make([]byte, len(src))
	outNs := copyOutJS(call.result, out)
	got := bytesFloat32(out)
	equal := equalFloat32Slice(got, doubled(data))
	goConvertMs = float64(time.Since(tConvStart).Nanoseconds())/1e6 - float64(outNs)/1e6
	if !equal {
		return 0, 0, 0, 0, fmt.Errorf("round-trip mismatch: %d elements", len(data))
	}
	return float64(inNs) / 1e6, jsComputeMs(), float64(outNs) / 1e6, goConvertMs, nil
}

// elementwiseRoundTrip performs the same round trip through the Task 2
// element-wise path (js.ValueOf of a []interface{} and per-element reads) so
// the two copy strategies can be compared on identical data.
func elementwiseRoundTrip(ctx context.Context, runner js.Value, data []float32) (totalMs float64, err error) {
	t0 := time.Now()
	res := awaitRunner(context.Background(), runner, data, newSettleGuard())
	if res.err != nil {
		return 0, res.err
	}
	if !equalFloat32Slice(res.out, doubled(data)) {
		return 0, fmt.Errorf("element-wise round-trip mismatch: %d elements", len(data))
	}
	return float64(time.Since(t0).Nanoseconds()) / 1e6, nil
}

// float32Bytes reinterprets data as little-endian bytes (no copy of the
// payload values themselves; the copy happens in copyInJS).
func float32Bytes(data []float32) []byte {
	out := make([]byte, 4*len(data))
	for i, v := range data {
		bits := math.Float32bits(v)
		out[4*i] = byte(bits)
		out[4*i+1] = byte(bits >> 8)
		out[4*i+2] = byte(bits >> 16)
		out[4*i+3] = byte(bits >> 24)
	}
	return out
}

// bytesFloat32 reinterprets bytes as float32 values.
func bytesFloat32(b []byte) []float32 {
	out := make([]float32, len(b)/4)
	for i := range out {
		bits := uint32(b[4*i]) | uint32(b[4*i+1])<<8 | uint32(b[4*i+2])<<16 | uint32(b[4*i+3])<<24
		out[i] = math.Float32frombits(bits)
	}
	return out
}

// toJSAny converts Go values (including structs and slices of structs) into
// the plain maps/slices js.ValueOf accepts. Structs are converted field by
// field with their json names via reflection.
func toJSAny(v any) any {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Struct:
		out := map[string]any{}
		t := rv.Type()
		for i := 0; i < t.NumField(); i++ {
			if !t.Field(i).IsExported() {
				continue
			}
			name := t.Field(i).Name
			if tag, ok := t.Field(i).Tag.Lookup("json"); ok {
				if comma := strings.Index(tag, ","); comma >= 0 {
					tag = tag[:comma]
				}
				if tag != "" {
					name = tag
				}
			}
			out[name] = toJSAny(rv.Field(i).Interface())
		}
		return out
	case reflect.Map:
		out := map[string]any{}
		iter := rv.MapRange()
		for iter.Next() {
			out[iter.Key().String()] = toJSAny(iter.Value().Interface())
		}
		return out
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = toJSAny(rv.Index(i).Interface())
		}
		return out
	case reflect.Ptr:
		if rv.IsNil() {
			return nil
		}
		return toJSAny(rv.Elem().Interface())
	default:
		return v
	}
}

func memoryPayload(scenario string, ok bool, errMsg string, counts map[string]any, detail map[string]any) map[string]any {
	payload := map[string]any{"scenario": scenario, "ok": ok, "error": errMsg}
	if len(counts) > 0 {
		payload["counts"] = toJSAny(counts)
	}
	if len(detail) > 0 {
		payload["detail"] = toJSAny(detail)
	}
	return payload
}

// scenarioMemoryIntegrity round-trips deterministic float32 tensors of every
// probe size through the typed-array path and byte-for-byte verifies the echo.
// The element-wise path is also verified for the two smaller sizes: it is
// retained only as a correctness cross-check, its cost is measured separately.
func scenarioMemoryIntegrity() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return memoryPayload("memory-integrity", false, err.Error(), nil, nil)
	}
	type sizeResult struct {
		Bytes              int     `json:"bytes"`
		Elements           int     `json:"elements"`
		TypedOK            bool    `json:"typedOk"`
		TypedMs            float64 `json:"typedMs"`
		Checksum           uint32  `json:"checksum"`
		ElementwiseOK      bool    `json:"elementwiseOk"`
		ElementwiseMs      float64 `json:"elementwiseMs"`
		ElementwiseSkipped bool    `json:"elementwiseSkipped"`
	}
	results := make([]sizeResult, 0, len(probeTensorSizes))
	ok := true
	for _, size := range probeTensorSizes {
		n := size / 4
		data := fillTensor(uint32(size)^0x9e3779b9, n)
		r := sizeResult{Bytes: size, Elements: n, Checksum: checksum32(data)}
		t0 := time.Now()
		copyInMs, _, copyOutMs, _, err := typedRoundTrip(context.Background(), runner, data)
		r.TypedMs = float64(time.Since(t0).Nanoseconds()) / 1e6
		if err != nil {
			ok = false
			return memoryPayload("memory-integrity", false, fmt.Sprintf("size %d typed: %v", size, err), nil, map[string]any{
				"copyInMs": copyInMs, "copyOutMs": copyOutMs, "sizes": results,
			})
		}
		r.TypedOK = true
		// Element-wise cross-check only for the small sizes: 16 MB and 64 MB
		// through 4M/16M individual js.Value conversions is prohibitively slow.
		if size <= 1<<20 {
			elMs, err := elementwiseRoundTrip(context.Background(), runner, data)
			if err != nil {
				ok = false
				return memoryPayload("memory-integrity", false, fmt.Sprintf("size %d element-wise: %v", size, err), nil, map[string]any{
					"copyInMs": copyInMs, "copyOutMs": copyOutMs, "sizes": results,
				})
			}
			r.ElementwiseOK = true
			r.ElementwiseMs = elMs
		} else {
			r.ElementwiseSkipped = true
		}
		results = append(results, r)
	}
	return memoryPayload("memory-integrity", ok, "", map[string]any{
		"tensors": len(probeTensorSizes),
	}, map[string]any{"sizes": results})
}

// benchmarkSpec fixes the measurement parameters for one tensor size. Warmup
// calls are discarded; every recorded sample is a full round trip.
type benchmarkSpec struct {
	Bytes          int
	Warmup         int
	Samples        int
	ElementWise    bool
	ElementWarmup  int
	ElementSamples int
}

// scenarioMemoryBenchmark measures, separately and on real numbers only:
//   - fixed call overhead: tiny tensor (4 bytes) through the same typed path;
//   - typed-array boundary cost per size: Go->JS copy (js.CopyBytesToJS),
//     JS compute (performance.now, fake doubling), JS->Go copy
//     (js.CopyBytesFromJS);
//   - element-wise conversion cost for 1 KB and 1 MB (the Task 2 path).
//
// Reported statistics are min/max/mean/median/stddev over recorded samples.
// No threshold is derived and no browser behavior is inferred.
func scenarioMemoryBenchmark() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return memoryPayload("memory-benchmark", false, err.Error(), nil, nil)
	}
	ctx := context.Background()

	meta := map[string]any{
		"goVersion":    runtime.Version(),
		"timingSource": "time.Now() inside Go js/wasm (performance.now clock); compute timed in JS with performance.now",
		"statistic":    "min/max/mean/median/stddev over recorded samples; warmup discarded",
		"nodeOnly":     true,
	}

	// Warm the runtime and the JS runner before any measurement.
	warm := fillTensor(1, 1024)
	for i := 0; i < 10; i++ {
		if _, _, _, _, err := typedRoundTrip(ctx, runner, warm); err != nil {
			return memoryPayload("memory-benchmark", false, "warmup: "+err.Error(), nil, map[string]any{"meta": meta})
		}
	}

	// Phase A: fixed call overhead (promise machinery + 4-byte copies).
	const overheadSamples = 100
	const overheadWarmup = 10
	tiny := []float32{1.5}
	overheadSamplesMs := make([]float64, 0, overheadSamples)
	for i := 0; i < overheadWarmup; i++ {
		if _, _, _, _, err := typedRoundTrip(ctx, runner, tiny); err != nil {
			return memoryPayload("memory-benchmark", false, "overhead warmup: "+err.Error(), nil, map[string]any{"meta": meta})
		}
	}
	for i := 0; i < overheadSamples; i++ {
		t0 := time.Now()
		if _, _, _, _, err := typedRoundTrip(ctx, runner, tiny); err != nil {
			return memoryPayload("memory-benchmark", false, "overhead sample: "+err.Error(), nil, map[string]any{"meta": meta})
		}
		overheadSamplesMs = append(overheadSamplesMs, float64(time.Since(t0).Nanoseconds())/1e6)
	}

	specs := []benchmarkSpec{
		{Bytes: 1 << 10, Warmup: 10, Samples: 100, ElementWise: true, ElementWarmup: 5, ElementSamples: 50},
		{Bytes: 1 << 20, Warmup: 5, Samples: 50, ElementWise: true, ElementWarmup: 2, ElementSamples: 20},
		{Bytes: 16 << 20, Warmup: 3, Samples: 20},
		{Bytes: 64 << 20, Warmup: 2, Samples: 15},
	}

	type sizeBench struct {
		Bytes         int         `json:"bytes"`
		Elements      int         `json:"elements"`
		Warmup        int         `json:"warmup"`
		Samples       int         `json:"samples"`
		CopyIn        sampleStats `json:"copyInMs"`
		Compute       sampleStats `json:"computeMs"`
		CopyOut       sampleStats `json:"copyOutMs"`
		GoConvert     sampleStats `json:"goConvertMs"`
		Total         sampleStats `json:"totalMs"`
		CopyInPerMB   float64     `json:"copyInMsPerMiB"`
		CopyOutPerMB  float64     `json:"copyOutMsPerMiB"`
		BoundaryPerMB float64     `json:"boundaryMsPerMiB"`
		ElementWise   *struct {
			Warmup  int         `json:"warmup"`
			Samples int         `json:"samples"`
			Total   sampleStats `json:"totalMs"`
			PerMB   float64     `json:"perMiB"`
		} `json:"elementWise,omitempty"`
	}
	benches := make([]sizeBench, 0, len(specs))
	for _, spec := range specs {
		n := spec.Bytes / 4
		data := fillTensor(uint32(spec.Bytes)^0x9e3779b9, n)
		b := sizeBench{Bytes: spec.Bytes, Elements: n, Warmup: spec.Warmup, Samples: spec.Samples}
		for i := 0; i < spec.Warmup; i++ {
			if _, _, _, _, err := typedRoundTrip(ctx, runner, data); err != nil {
				return memoryPayload("memory-benchmark", false, fmt.Sprintf("size %d warmup: %v", spec.Bytes, err), nil, map[string]any{"meta": meta})
			}
		}
		copyIn := make([]float64, 0, spec.Samples)
		compute := make([]float64, 0, spec.Samples)
		copyOut := make([]float64, 0, spec.Samples)
		goConvert := make([]float64, 0, spec.Samples)
		total := make([]float64, 0, spec.Samples)
		for i := 0; i < spec.Samples; i++ {
			t0 := time.Now()
			ci, cmp, co, cv, err := typedRoundTrip(ctx, runner, data)
			if err != nil {
				return memoryPayload("memory-benchmark", false, fmt.Sprintf("size %d sample: %v", spec.Bytes, err), nil, map[string]any{"meta": meta})
			}
			total = append(total, float64(time.Since(t0).Nanoseconds())/1e6)
			copyIn = append(copyIn, ci)
			compute = append(compute, cmp)
			copyOut = append(copyOut, co)
			goConvert = append(goConvert, cv)
		}
		b.CopyIn = summarize(copyIn)
		b.Compute = summarize(compute)
		b.CopyOut = summarize(copyOut)
		b.GoConvert = summarize(goConvert)
		b.Total = summarize(total)
		b.CopyInPerMB = perMB(b.CopyIn.MedianMs, spec.Bytes)
		b.CopyOutPerMB = perMB(b.CopyOut.MedianMs, spec.Bytes)
		b.BoundaryPerMB = perMB(b.CopyIn.MedianMs+b.CopyOut.MedianMs, spec.Bytes)
		if spec.ElementWise {
			eb := &struct {
				Warmup  int         `json:"warmup"`
				Samples int         `json:"samples"`
				Total   sampleStats `json:"totalMs"`
				PerMB   float64     `json:"perMiB"`
			}{Warmup: spec.ElementWarmup, Samples: spec.ElementSamples}
			for i := 0; i < spec.ElementWarmup; i++ {
				if _, err := elementwiseRoundTrip(ctx, runner, data); err != nil {
					return memoryPayload("memory-benchmark", false, fmt.Sprintf("size %d element warmup: %v", spec.Bytes, err), nil, map[string]any{"meta": meta})
				}
			}
			el := make([]float64, 0, spec.ElementSamples)
			for i := 0; i < spec.ElementSamples; i++ {
				ms, err := elementwiseRoundTrip(ctx, runner, data)
				if err != nil {
					return memoryPayload("memory-benchmark", false, fmt.Sprintf("size %d element sample: %v", spec.Bytes, err), nil, map[string]any{"meta": meta})
				}
				el = append(el, ms)
			}
			eb.Total = summarize(el)
			eb.PerMB = perMB(eb.Total.MedianMs, spec.Bytes)
			b.ElementWise = eb
		}
		benches = append(benches, b)
	}

	return memoryPayload("memory-benchmark", true, "", map[string]any{
		"overheadSamples": overheadSamples,
		"overheadWarmup":  overheadWarmup,
	}, map[string]any{
		"meta":     meta,
		"overhead": map[string]any{"bytes": 4, "warmup": overheadWarmup, "samples": overheadSamples, "totalMs": summarize(overheadSamplesMs)},
		"sizes":    benches,
	})
}

// scenarioMemoryRepeatGrowth makes N repeated 64 MiB round trips and records
// WebAssembly.Memory size and Go heap counters at checkpoints, then forces
// runtime.GC and records whether either ever shrinks. Every iteration is
// verified byte-for-byte, so growth cannot be attributed to silent corruption.
func scenarioMemoryRepeatGrowth() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return memoryPayload("memory-repeat-growth", false, err.Error(), nil, nil)
	}
	const calls = 50
	const size = 64 << 20
	n := size / 4
	data := fillTensor(0x51ed, n)

	type memSample struct {
		Call      int    `json:"call"`
		WasmBytes int64  `json:"wasmBytes"`
		HeapAlloc uint64 `json:"heapAlloc"`
		HeapSys   uint64 `json:"heapSys"`
		Sys       uint64 `json:"sys"`
	}
	samples := make([]memSample, 0, 8)
	sampleAt := map[int]bool{1: true, 5: true, 25: true, 50: true}
	startWasm := wasmMemBytes()
	failures := 0
	var failureMsg string
	ctx := context.Background()
	for i := 1; i <= calls; i++ {
		if _, _, _, _, err := typedRoundTrip(ctx, runner, data); err != nil {
			failures++
			failureMsg = fmt.Sprintf("call %d: %v", i, err)
			break
		}
		if sampleAt[i] {
			h := heapSnapshot()
			samples = append(samples, memSample{Call: i, WasmBytes: wasmMemBytes(), HeapAlloc: h.HeapAlloc, HeapSys: h.HeapSys, Sys: h.Sys})
		}
	}
	preGCWasm := wasmMemBytes()
	preGCH := heapSnapshot()
	runtime.GC()
	runtime.GC()
	microtaskTurn()
	postGCH := heapSnapshot()
	postGCWasm := wasmMemBytes()

	return memoryPayload("memory-repeat-growth", failures == 0, failureMsg, map[string]any{
		"callsRequested": calls,
		"callsCompleted": calls - failures,
		"failures":       failures,
		"tensorBytes":    size,
	}, map[string]any{
		"samples":    samples,
		"startWasm":  startWasm,
		"preGcWasm":  preGCWasm,
		"postGcWasm": postGCWasm,
		"wasmShrank": postGCWasm < preGCWasm,
		"preGcHeap":  preGCH,
		"postGcHeap": postGCH,
	})
}

// scenarioMemoryRepeatRetain is the retained-reference variant: the JS fake
// runner keeps every returned Float32Array in a global array for the whole
// run. Go/WASM memory is expected to stay flat (each call's copies are
// discarded by Go); the JS-heap growth from retained arrays is NOT observable
// from inside the wasm instance and is only partially visible as process RSS.
func scenarioMemoryRepeatRetain() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return memoryPayload("memory-repeat-retain", false, err.Error(), nil, nil)
	}
	const calls = 50
	const size = 16 << 20
	n := size / 4
	data := fillTensor(0x7e7a, n)

	type memSample struct {
		Call      int    `json:"call"`
		WasmBytes int64  `json:"wasmBytes"`
		HeapAlloc uint64 `json:"heapAlloc"`
	}
	samples := make([]memSample, 0, 5)
	sampleAt := map[int]bool{1: true, 10: true, 25: true, 50: true}
	startWasm := wasmMemBytes()
	failures := 0
	var failureMsg string
	ctx := context.Background()
	for i := 1; i <= calls; i++ {
		if _, _, _, _, err := typedRoundTrip(ctx, runner, data); err != nil {
			failures++
			failureMsg = fmt.Sprintf("call %d: %v", i, err)
			break
		}
		if sampleAt[i] {
			h := heapSnapshot()
			samples = append(samples, memSample{Call: i, WasmBytes: wasmMemBytes(), HeapAlloc: h.HeapAlloc})
		}
	}
	retained := 0
	if v := js.Global().Get("__ktpRetained"); v.Type() == js.TypeObject {
		if l := v.Get("length"); l.Type() == js.TypeNumber {
			retained = l.Int()
		}
	}
	runtime.GC()
	postGCH := heapSnapshot()
	return memoryPayload("memory-repeat-retain", failures == 0, failureMsg, map[string]any{
		"callsRequested": calls,
		"callsCompleted": calls - failures,
		"retainedInJS":   retained,
		"tensorBytes":    size,
	}, map[string]any{
		"samples":    samples,
		"startWasm":  startWasm,
		"endWasm":    wasmMemBytes(),
		"postGcHeap": postGCH,
	})
}
