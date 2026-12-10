//go:build js && wasm

// THROWAWAY Phase 3 spike bridge (plan Task 2). Probes Go->JS Promise awaiting
// and js.Func lifecycle. Not the production adapter; see ADR-0001 (Proposed).
package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall/js"
	"time"

	"ktp-ocr/internal/pipeline"
)

// Compile-time proof the spike adapter satisfies the current unstable
// pipeline contracts without changing them (plan Task 2 interface note).
var (
	_ pipeline.Detector   = (*jsBridgeDetector)(nil)
	_ pipeline.Recognizer = (*jsBridgeRecognizer)(nil)
)

const bridgeCallTimeout = 5 * time.Second

// jsBridgeDetector implements pipeline.Detector over a JS Promise-returning
// runner. Detect never blocks the JS event loop: the settlement callback runs
// on a goroutine and Detect's goroutine parks on a channel, which yields to
// the wasm event loop.
type jsBridgeDetector struct{ runner js.Value }

func (d *jsBridgeDetector) Detect(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, error) {
	res := awaitRunner(ctx, d.runner, in.Data, newSettleGuard())
	if res.err != nil {
		return pipeline.Tensor{}, res.err
	}
	return pipeline.Tensor{Shape: in.Shape, Data: res.out}, nil
}

// jsBridgeRecognizer is the same pattern for the Recognizer boundary.
type jsBridgeRecognizer struct{ runner js.Value }

func (r *jsBridgeRecognizer) Recognize(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, error) {
	res := awaitRunner(ctx, r.runner, in.Data, newSettleGuard())
	if res.err != nil {
		return pipeline.Tensor{}, res.err
	}
	return pipeline.Tensor{Shape: in.Shape, Data: res.out}, nil
}

// bridgeCall is the measured outcome of one Go->JS runner call.
type bridgeCall struct {
	out      []float32
	err      error
	timedOut bool
}

var errBridgeAbandoned = errors.New("bridge: call abandoned after timeout (JS promise left pending)")

// awaitRunner invokes the fake JS runner with input, attaches exactly one
// onOK/onErr callback pair, parks the calling goroutine on a buffered channel
// (never the JS event-loop goroutine) and waits for settlement, ctx
// cancellation or a bounded timeout. Every terminal path releases both
// callbacks (deferred before any panic-recovery defer, so cleanup runs first).
func awaitRunner(ctx context.Context, runner js.Value, input []float32, guard *settleGuard) (bc bridgeCall) {
	defer func() {
		if r := recover(); r != nil {
			bc = bridgeCall{err: fmt.Errorf("bridge: recovered JS exception: %v", r)}
		}
	}()

	type settled struct {
		out []float32
		err error
	}
	done := make(chan settled, 2) // buffered: a late handler must never block

	onOK := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		guard.record(true)
		out := jsFloat32Array(args[0])
		done <- settled{out: out}
		return nil
	})
	onErr := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		guard.record(false)
		done <- settled{err: errors.New(describeReject(jsReasonKind(args[0]), jsReasonDetail(args[0])))}
		return nil
	})
	// Deferred functions run LIFO: both callbacks are released before the
	// recover defer registered at the top of the function handles any panic
	// from the synchronous Invoke below.
	defer onErr.Release()
	defer onOK.Release()

	inJS := make([]interface{}, len(input))
	for i, v := range input {
		inJS[i] = v
	}
	promise := runner.Invoke(js.ValueOf(inJS))
	promise.Call("then", onOK, onErr)

	select {
	case s := <-done:
		bc.out, bc.err = s.out, s.err
	case <-ctx.Done():
		bc.err = fmt.Errorf("bridge: context cancelled: %w", ctx.Err())
	case <-time.After(bridgeCallTimeout):
		bc.err = errBridgeAbandoned
		bc.timedOut = true
	}
	return bc
}

// microtaskTurn lets one JS microtask (Promise.resolve().then) run so probes
// can re-read a guard after the event loop had another turn.
func microtaskTurn() {
	ch := make(chan struct{}, 1)
	f := js.FuncOf(func(js.Value, []js.Value) interface{} {
		ch <- struct{}{}
		return nil
	})
	defer f.Release()
	js.Global().Get("Promise").Call("resolve").Call("then", f)
	<-ch
}

func jsFloat32Array(v js.Value) []float32 {
	if v.Type() != js.TypeObject {
		return nil
	}
	n := v.Get("length").Int()
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		out[i] = float32(v.Index(i).Float())
	}
	return out
}

func jsReasonKind(v js.Value) string {
	switch v.Type() {
	case js.TypeString:
		return "string"
	case js.TypeObject:
		if v.InstanceOf(js.Global().Get("Error")) {
			return "error"
		}
		return "object"
	default:
		return "value"
	}
}

func jsReasonDetail(v js.Value) string {
	switch v.Type() {
	case js.TypeString:
		return v.String()
	case js.TypeObject:
		if m := v.Get("message"); m.Type() == js.TypeString {
			return m.String()
		}
	}
	return ""
}

func requireRunner() (js.Value, error) {
	runner := js.Global().Get("__ktpFakeRunner")
	if runner.Type() != js.TypeFunction {
		return js.Value{}, errors.New("js: __ktpFakeRunner not installed")
	}
	return runner, nil
}

func equalFloat32(a, b []float32) bool {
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

func bridgePayload(scenario string, ok bool, errMsg string, out []float32, counts map[string]int, detail map[string]any) map[string]any {
	payload := map[string]any{
		"scenario": scenario,
		"ok":       ok,
		"error":    errMsg,
	}
	if out != nil {
		outJS := make([]interface{}, len(out))
		for i, v := range out {
			outJS[i] = v
		}
		payload["output"] = outJS
	}
	if len(counts) > 0 {
		countsJS := make(map[string]any, len(counts))
		for k, v := range counts {
			countsJS[k] = v
		}
		payload["counts"] = countsJS
	}
	if len(detail) > 0 {
		detailJS := make(map[string]any, len(detail))
		for k, v := range detail {
			if fs, ok := v.([]float32); ok {
				outJS := make([]interface{}, len(fs))
				for i, f := range fs {
					outJS[i] = f
				}
				detailJS[k] = outJS
				continue
			}
			detailJS[k] = v
		}
		payload["detail"] = detailJS
	}
	return payload
}

// runBridgeScenario executes a Task 2 probe and reports whether the scenario
// name belongs to this file. Hazardous probes run in their own Node process
// (runner.mjs spawns one process per scenario with a parent timeout).
func runBridgeScenario(scenario string) (map[string]any, bool) {
	switch scenario {
	case "bridge-resolve":
		return scenarioBridgeResolve(), true
	case "bridge-reject":
		return scenarioBridgeReject(), true
	case "bridge-sync-throw":
		return scenarioBridgeSyncThrow(), true
	case "bridge-concurrent":
		return scenarioBridgeConcurrent(), true
	case "bridge-nested":
		return scenarioBridgeNested(), true
	case "bridge-timeout":
		return scenarioBridgeTimeout(), true
	case "bridge-callback-release":
		return scenarioBridgeCallbackRelease(), true
	case "bridge-panic":
		return scenarioBridgePanic(), true
	}
	return nil, false
}

func scenarioBridgeResolve() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("bridge-resolve", false, err.Error(), nil, nil, nil)
	}
	guard := newSettleGuard()
	res := awaitRunner(context.Background(), runner, []float32{1, 2, 3, 4}, guard)
	if res.err != nil {
		return bridgePayload("bridge-resolve", false, res.err.Error(), nil, map[string]int{"settleAttempts": guard.attemptsCount()}, nil)
	}
	if !equalFloat32(res.out, doubled([]float32{1, 2, 3, 4})) {
		return bridgePayload("bridge-resolve", false, fmt.Sprintf("echo mismatch: got %v", res.out), nil, map[string]int{"settleAttempts": guard.attemptsCount()}, nil)
	}
	microtaskTurn()
	after := guard.attemptsCount()
	ok := after == 1
	msg := ""
	if !ok {
		msg = fmt.Sprintf("settlement observed %d times (want 1)", after)
	}
	return bridgePayload("bridge-resolve", ok, msg, res.out, map[string]int{
		"settleAttempts":   after,
		"microtaskChecks":  1,
		"settleSuccesses":  guard.successesCount(),
		"settleFailures":   guard.failuresCount(),
	}, nil)
}

func scenarioBridgeReject() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("bridge-reject", false, err.Error(), nil, nil, nil)
	}
	guard := newSettleGuard()
	res := awaitRunner(context.Background(), runner, []float32{1}, guard)
	return bridgePayload("bridge-reject", false, res.err.Error(), nil, map[string]int{
		"settleAttempts": guard.attemptsCount(),
	}, nil)
}

func scenarioBridgeSyncThrow() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("bridge-sync-throw", false, err.Error(), nil, nil, nil)
	}
	guard := newSettleGuard()
	res := awaitRunner(context.Background(), runner, []float32{1}, guard)
	return bridgePayload("bridge-sync-throw", false, res.err.Error(), nil, map[string]int{
		"settleAttempts": guard.attemptsCount(),
	}, nil)
}

func scenarioBridgeConcurrent() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("bridge-concurrent", false, err.Error(), nil, nil, nil)
	}
	const calls = 8
	results := make([]bridgeCall, calls)
	var wg sync.WaitGroup
	for i := 0; i < calls; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			in := []float32{float32(i + 1), float32(i + 1), float32(i + 1), float32(i + 1)}
			results[i] = awaitRunner(context.Background(), runner, in, newSettleGuard())
		}(i)
	}
	wg.Wait()
	settledOK := 0
	for i, res := range results {
		if res.err != nil {
			return bridgePayload("bridge-concurrent", false, fmt.Sprintf("call %d failed: %v", i, res.err), nil, map[string]int{"calls": calls, "settled": settledOK}, nil)
		}
		in := []float32{float32(i + 1), float32(i + 1), float32(i + 1), float32(i + 1)}
		if !equalFloat32(res.out, doubled(in)) {
			return bridgePayload("bridge-concurrent", false, fmt.Sprintf("call %d value mismatch: got %v", i, res.out), nil, map[string]int{"calls": calls, "settled": settledOK}, nil)
		}
		settledOK++
	}
	return bridgePayload("bridge-concurrent", true, "", nil, map[string]int{"calls": calls, "settled": settledOK}, nil)
}

func scenarioBridgeNested() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("bridge-nested", false, err.Error(), nil, nil, nil)
	}

	// Go callback invoked by the JS fake runner during the outer call. It must
	// return immediately: blocking here would block the JS event-loop thread.
	type nestedResult struct {
		call bridgeCall
	}
	nestedCh := make(chan nestedResult, 1)
	var nestedCalls int32
	probe := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		atomic.AddInt32(&nestedCalls, 1)
		go func() {
			nestedCh <- nestedResult{call: awaitRunner(context.Background(), runner, []float32{3, 3, 3, 3}, newSettleGuard())}
		}()
		return nil
	})
	defer probe.Release()
	js.Global().Set("__ktpGoProbe", probe)

	outer := awaitRunner(context.Background(), runner, []float32{7, 7, 7, 7}, newSettleGuard())
	if outer.err != nil {
		return bridgePayload("bridge-nested", false, "outer call failed: "+outer.err.Error(), nil, map[string]int{"nestedCalls": int(nestedCalls)}, nil)
	}
	var nested bridgeCall
	select {
	case r := <-nestedCh:
		nested = r.call
	case <-time.After(10 * time.Second):
		return bridgePayload("bridge-nested", false, "nested call never settled", nil, map[string]int{"nestedCalls": int(nestedCalls)}, nil)
	}
	if nested.err != nil {
		return bridgePayload("bridge-nested", false, "nested call failed: "+nested.err.Error(), nil, map[string]int{"nestedCalls": int(nestedCalls)}, nil)
	}
	if !equalFloat32(nested.out, doubled([]float32{3, 3, 3, 3})) {
		return bridgePayload("bridge-nested", false, fmt.Sprintf("nested value mismatch: got %v", nested.out), nil, map[string]int{"nestedCalls": int(nestedCalls)}, nil)
	}
	return bridgePayload("bridge-nested", true, "", outer.out, map[string]int{"nestedCalls": int(nestedCalls)}, map[string]any{"nestedOutput": nested.out})
}

func scenarioBridgeTimeout() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("bridge-timeout", false, err.Error(), nil, nil, nil)
	}
	guard := newSettleGuard()
	res := awaitRunner(context.Background(), runner, []float32{1}, guard)
	if !res.timedOut {
		return bridgePayload("bridge-timeout", false, fmt.Sprintf("expected abandonment, got err=%v out=%v", res.err, res.out), nil, map[string]int{"timeouts": 0}, nil)
	}
	// Prove the event loop still progresses after an abandoned call.
	microtaskTurn()
	return bridgePayload("bridge-timeout", true, "call abandoned after timeout (JS promise left pending)", nil, map[string]int{"timeouts": 1, "microtaskChecks": 1}, nil)
}

func scenarioBridgeCallbackRelease() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("bridge-callback-release", false, err.Error(), nil, nil, nil)
	}
	var reuseCalls int32
	reuse := js.FuncOf(func(js.Value, []js.Value) interface{} {
		atomic.AddInt32(&reuseCalls, 1)
		return nil
	})
	js.Global().Set("__ktpReuseProbe", reuse)

	res := awaitRunner(context.Background(), runner, []float32{5, 5, 5, 5}, newSettleGuard())
	beforeRelease := int(reuseCalls)
	reuse.Release() // terminal path: callback must not stay registered after use

	// Ask JS to invoke the released function and capture the controlled result.
	var reinvocation string
	func() {
		defer func() {
			if r := recover(); r != nil {
				reinvocation = fmt.Sprintf("panic: %v", r)
			}
		}()
		reinvocation = js.Global().Call("__ktpInvokeReleased").String()
	}()
	afterReinvocation := int(atomic.LoadInt32(&reuseCalls))
	if res.err != nil {
		return bridgePayload("bridge-callback-release", false, res.err.Error(), nil, map[string]int{"reuseCalls": beforeRelease}, map[string]any{"releasedReinvocation": reinvocation})
	}
	if beforeRelease != 5 {
		return bridgePayload("bridge-callback-release", false, fmt.Sprintf("callback used %d times, want 5", beforeRelease), nil, map[string]int{"reuseCalls": beforeRelease}, map[string]any{"releasedReinvocation": reinvocation})
	}
	return bridgePayload("bridge-callback-release", true, fmt.Sprintf("released callback re-invocation captured: %s", reinvocation), res.out, map[string]int{"reuseCalls": beforeRelease, "reuseCallsAfterReinvocation": afterReinvocation}, map[string]any{"releasedReinvocation": reinvocation})
}

// scenarioBridgePanic deliberately panics inside a settlement callback and
// never reports: the point is to observe what the runtime does with a Go
// panic raised from a js.FuncOf callback (crash, JS exception, or hang).
func scenarioBridgePanic() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("bridge-panic", false, err.Error(), nil, nil, nil)
	}
	onOK := js.FuncOf(func(js.Value, []js.Value) interface{} {
		panic("bridge: deliberate probe panic inside settlement callback")
	})
	promise := runner.Invoke(js.ValueOf([]interface{}{1.0}))
	promise.Call("then", onOK)
	select {} // if the runtime survives the panic, the runner timeout fires
}
