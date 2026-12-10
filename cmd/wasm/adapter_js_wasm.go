//go:build js && wasm

// Production JS runner adapter (Phase 3, rewritten from the spike concept
// per the seven ADR-0001 addendum rules): implements pipeline.Detector and
// pipeline.Recognizer over JS-provided runner functions.
package main

import (
	"context"
	"errors"
	"fmt"
	"syscall/js"
	"time"

	"ktp-ocr/internal/parser"
	"ktp-ocr/internal/pipeline"
)

var (
	_ pipeline.Detector   = (*jsDetector)(nil)
	_ pipeline.Recognizer = (*jsRecognizer)(nil)
)

// jsRunnerConfig describes the JS-provided inference runner:
// (tensorPayload) => Promise<tensorPayload>, where a payload is
// {shape: number[], data: Uint8Array} with little-endian float32 bytes.
// A runner that accepts a second argument also receives an AbortSignal
// bound to the Go ctx (cooperative cancellation only: rule 6).
type jsRunnerConfig struct {
	DetectFn    js.Value
	RecognizeFn js.Value
	Timeout     time.Duration
}

// jsDetector implements pipeline.Detector over the JS detect runner.
type jsDetector struct {
	fn      js.Value
	timeout time.Duration
}

func (d *jsDetector) Detect(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, error) {
	return callRunner(ctx, d.fn, d.timeout, in)
}

// jsRecognizer implements pipeline.Recognizer over the JS recognize runner.
type jsRecognizer struct {
	fn      js.Value
	timeout time.Duration
}

func (r *jsRecognizer) Recognize(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, error) {
	return callRunner(ctx, r.fn, r.timeout, in)
}

// stubDecoder is the honest Phase 3 text decoder: it returns no lines, so
// every field is missing and the result is partial. PHASE 4 REPLACEMENT
// POINT: the neural CTC decode replaces this type.
type stubDecoder struct{}

func (stubDecoder) Decode(context.Context, pipeline.Tensor) ([]parser.TextLine, error) {
	return nil, nil
}

// callRunner converts the tensor to a JS payload, invokes the runner, awaits
// the promise through the bridge, validates the resolved payload shape
// BEFORE conversion (rule 3) and validates the resulting tensor with
// Validate() before it is handed on. Never blocks the event loop; recovers
// panics; releases every js.Func on every terminal path (rules 1, 2, 5).
func callRunner(ctx context.Context, fn js.Value, timeout time.Duration, in pipeline.Tensor) (out pipeline.Tensor, err error) {
	defer func() {
		if r := recover(); r != nil {
			out = pipeline.Tensor{}
			err = fmt.Errorf("%s", recoverMessage("calling the runner", r))
		}
	}()

	if fn.Type() != js.TypeFunction {
		return pipeline.Tensor{}, errors.New("bridge: runner is not a function")
	}

	payload, err := tensorToPayload(in)
	if err != nil {
		return pipeline.Tensor{}, err
	}

	// callCtx is cancelled on every terminal path of this call, so the
	// AbortSignal watcher goroutine always exits (bounded goroutine
	// lifecycle, spike checklist item 1).
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	promise := invokeRunner(callCtx, fn, payload)
	settled, err := awaitPromise(ctx, promise, timeout)
	if err != nil {
		return pipeline.Tensor{}, err
	}
	return tensorFromPayload(settled)
}

// invokeRunner calls the JS fn with the payload. Runners that declare a
// second parameter additionally receive an AbortSignal tied to the caller's
// cancel function; the signal aborts when ctx is cancelled or when the call
// returns. Cancellation still only signals (rule 6): the promise is
// abandoned by the bridge, not interrupted.
func invokeRunner(ctx context.Context, fn js.Value, payload js.Value) js.Value {
	if fn.Get("length").Int() < 2 {
		return fn.Invoke(payload)
	}
	controller := js.Global().Get("AbortController").New()
	go func() {
		<-ctx.Done()
		controller.Call("abort")
	}()
	return fn.Invoke(payload, controller.Get("signal"))
}

// tensorToPayload bulk-copies the tensor data into a fresh JS Uint8Array
// (rule 4) and wraps it with the shape as a plain JS array.
func tensorToPayload(in pipeline.Tensor) (js.Value, error) {
	if err := in.Validate(); err != nil {
		return js.Value{}, fmt.Errorf("bridge: invalid input tensor: %w", err)
	}
	raw := tensorDataBytes(in.Data)
	data := js.Global().Get("Uint8Array").New(len(raw))
	js.CopyBytesToJS(data, raw)
	shape := make([]interface{}, len(in.Shape))
	for i, d := range in.Shape {
		shape[i] = d
	}
	payload := js.Global().Get("Object").New()
	payload.Set("shape", js.ValueOf(shape))
	payload.Set("data", data)
	return payload, nil
}

// tensorFromPayload validates the resolved {shape, data} shape before
// conversion (rule 3) and decodes it into a validated pipeline.Tensor.
func tensorFromPayload(v js.Value) (pipeline.Tensor, error) {
	shapeV := v.Get("shape")
	if shapeV.Type() != js.TypeObject {
		return pipeline.Tensor{}, malformedResultError("missing shape")
	}
	nV := shapeV.Get("length")
	// A non-array-like shape (e.g. {shape: {}}) has no numeric length;
	// reading it as an array length would panic or allocate from a
	// runner-controlled value. Validate it before any use (review finding 1).
	if nV.Type() != js.TypeNumber {
		return pipeline.Tensor{}, malformedResultError("shape is not an array-like")
	}
	n := nV.Int()
	if n < 0 {
		return pipeline.Tensor{}, malformedResultError("shape has negative length")
	}
	// Cap the rank before allocating from the runner-controlled length
	// (review finding 2); tensor ranks are small, so anything larger is
	// malformed input, not a big tensor.
	if err := checkShapeRank(n); err != nil {
		return pipeline.Tensor{}, err
	}
	shape := make([]int, n)
	for i := 0; i < n; i++ {
		d := shapeV.Index(i)
		if d.Type() != js.TypeNumber {
			return pipeline.Tensor{}, malformedResultError("shape contains a non-number dimension")
		}
		shape[i] = d.Int()
	}

	dataV := v.Get("data")
	if dataV.Type() != js.TypeObject || !dataV.InstanceOf(js.Global().Get("Uint8Array")) {
		return pipeline.Tensor{}, malformedResultError("data is not a Uint8Array")
	}
	size := dataV.Get("length").Int()
	if err := validatePayloadDims(shape, size); err != nil {
		return pipeline.Tensor{}, err
	}
	raw := make([]byte, size)
	js.CopyBytesToGo(raw, dataV)
	return buildTensor(shape, raw)
}
