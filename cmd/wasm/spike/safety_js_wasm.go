//go:build js && wasm

// THROWAWAY Phase 3 spike safety probes (plan Task 4): wrong-goroutine
// syscall/js access, the classic re-entrancy deadlock, panic containment and
// JS-exception/error mapping. Not the production adapter; see ADR-0001
// (Proposed) and cmd/wasm/spike/README.md.
package main

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall/js"
	"time"
)

// runSafetyScenario executes a Task 4 probe and reports whether the scenario
// name belongs to this file. Hazardous probes (deadlock) run in their own Node
// process with a parent timeout, so a crash or hang cannot wedge the suite.
func runSafetyScenario(scenario string) (map[string]any, bool) {
	switch scenario {
	case "safety-wrong-goroutine":
		return scenarioSafetyWrongGoroutine(), true
	case "safety-deadlock":
		return scenarioSafetyDeadlock(), true
	case "safety-reject-error":
		return scenarioSafetyRejectError(), true
	case "safety-malformed":
		return scenarioSafetyMalformed(), true
	case "safety-panic-recovered":
		return scenarioSafetyPanicRecovered(), true
	case "safety-promise-callback":
		return scenarioSafetyPromiseCallback(), true
	}
	return nil, false
}

// scenarioSafetyWrongGoroutine exercises syscall/js access from non-main
// goroutines: batches of goroutines perform pure js.Value operations and full
// bridge calls concurrently while the main goroutine also calls the bridge.
// On GOOS=js all goroutines share one thread, so the probe records whether
// concurrent js access from arbitrary goroutines is safe in practice.
func scenarioSafetyWrongGoroutine() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("safety-wrong-goroutine", false, err.Error(), nil, nil, nil)
	}
	const batches = 8
	var failures int32
	var mu sync.Mutex
	firstErr := ""
	recordErr := func(op string, r any) {
		mu.Lock()
		defer mu.Unlock()
		if firstErr == "" {
			firstErr = fmt.Sprintf("%s: %v", op, r)
		}
		atomic.AddInt32(&failures, 1)
	}
	var wg sync.WaitGroup
	before := time.Now()
	for b := 0; b < batches; b++ {
		wg.Add(1)
		go func(b int) {
			defer wg.Done()
			// Pure js.Value operations from this goroutine.
			if got := js.Global().Get("Math").Call("max", 3, 7).Int(); got != 7 {
				recordErr("Math.max", got)
			}
			f := js.FuncOf(func(js.Value, []js.Value) interface{} { return nil })
			f.Invoke()
			f.Release()
			// A full bridge call driven from this goroutine.
			res := awaitRunner(context.Background(), runner, []float32{float32(b), float32(b), float32(b), float32(b)}, newSettleGuard())
			if res.err != nil {
				recordErr("bridge call", res.err)
				return
			}
			if !equalFloat32(res.out, doubled([]float32{float32(b), float32(b), float32(b), float32(b)})) {
				recordErr("bridge call", fmt.Sprintf("value mismatch: got %v", res.out))
			}
		}(b)
	}
	// Main goroutine keeps using the bridge concurrently.
	mainRes := awaitRunner(context.Background(), runner, []float32{9, 9, 9, 9}, newSettleGuard())
	wg.Wait()
	microtaskTurn()
	if mainRes.err != nil {
		recordErr("main goroutine bridge call", mainRes.err)
	}

	ops := batches * 2 // one pure js op + one bridge call per batch goroutine
	ok, msg := wrongGoroutineVerdict(int(atomic.LoadInt32(&failures)), ops, firstErr)
	if ok && !equalFloat32(mainRes.out, doubled([]float32{9, 9, 9, 9})) {
		ok, msg = false, fmt.Sprintf("main goroutine call value mismatch: got %v", mainRes.out)
	}
	if ok {
		msg = fmt.Sprintf("all batches ok in %s (js calls from goroutines are safe on wasm: single thread)", time.Since(before).Round(time.Millisecond))
	}
	return bridgePayload("safety-wrong-goroutine", ok, msg, mainRes.out, map[string]int{
		"batches":   batches,
		"ops":       ops,
		"failures":  int(atomic.LoadInt32(&failures)),
		"callerMix": 2, // goroutines + main goroutine, concurrent
	}, nil)
}

// scenarioSafetyDeadlock is the classic re-entrancy deadlock: block inside a
// js.FuncOf callback while the only thing that can unblock it (a setTimeout
// settlement) needs the JS event loop the callback is blocking. It never
// reports: the expected outcomes are a Go runtime fatal error or the parent
// timeout. It runs in its own Node process, so either outcome is contained.
func scenarioSafetyDeadlock() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("safety-deadlock", false, err.Error(), nil, nil, nil)
	}
	gate := make(chan struct{}) // closed by no one: unblocking needs the event loop
	onSettled := js.FuncOf(func(js.Value, []js.Value) interface{} {
		<-gate // blocks the JS thread: timer callbacks can never run
		return nil
	})
	defer onSettled.Release()
	promise := runner.Invoke(js.ValueOf([]interface{}{float64(1), float64(2)}))
	promise.Call("then", onSettled)
	select {} // if the runtime survives the blocked callback, the parent timeout fires
}

// scenarioSafetyRejectError maps a Promise rejected with a JS Error object:
// the mapped Go error must retain the cause (message) and category (error
// kind). Complements Task 2's non-Error (string) rejection probe.
func scenarioSafetyRejectError() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("safety-reject-error", false, err.Error(), nil, nil, nil)
	}
	guard := newSettleGuard()
	res := awaitRunner(context.Background(), runner, []float32{1}, guard)
	want := "bridge: promise rejected with error reason: fake runner: error rejection"
	ok := res.err != nil && res.err.Error() == want
	msg := ""
	if !ok {
		msg = fmt.Sprintf("error mapping mismatch: got %q, want %q", res.err, want)
	} else {
		msg = res.err.Error()
	}
	return bridgePayload("safety-reject-error", ok, msg, nil, map[string]int{
		"settleAttempts": guard.attemptsCount(),
		"rejectKind":     1, // jsReasonKind: error
	}, nil)
}

// scenarioSafetyMalformed resolves the Promise with non-tensor values (null,
// plain object, string) and classifies what the adapter does: a controlled
// error, a silent empty output (undetected), or a panic inside the settlement
// callback. A silent resolution or a panic is an adapter gap, so the probe
// fails on it. The probe uses its own settlement callbacks with a recover
// inside the callback body: unlike awaitRunner, it must survive (and classify)
// the panic that jsFloat32Array raises on a length-less object.
func scenarioSafetyMalformed() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("safety-malformed", false, err.Error(), nil, nil, nil)
	}
	cases := []struct {
		name string
		in   float32
	}{
		{"null", 0},
		{"object", 1},
		{"string", 2},
	}
	classifications := map[string]string{}
	details := map[string]any{}
	for _, c := range cases {
		classifications[c.name], details[c.name] = awaitMalformed(runner, c.in)
	}
	ok, msg := malformedVerdict(classifications)
	classificationsJS := make(map[string]any, len(classifications))
	for name, class := range classifications {
		classificationsJS[name] = class
	}
	return bridgePayload("safety-malformed", ok, msg, nil, map[string]int{
		"classified": len(classifications),
	}, map[string]any{
		"classifications": classificationsJS,
		"details":         details,
	})
}

// awaitMalformed invokes the runner with a single-float marker and classifies
// how the malformed settlement surfaces in Go. Classification is one of:
// "controlled-error", "undetected-empty", "resolved-values", "panic",
// "timeout". The recover inside the onOK body contains a panic from
// jsFloat32Array so the probe can record it instead of dying.
func awaitMalformed(runner js.Value, marker float32) (classification string, detail string) {
	type outcome struct {
		class, detail string
	}
	done := make(chan outcome, 1)
	onOK := js.FuncOf(func(_ js.Value, args []js.Value) (result interface{}) {
		defer func() {
			if r := recover(); r != nil {
				done <- outcome{class: "panic", detail: fmt.Sprintf("%v", r)}
			}
		}()
		out := jsFloat32Array(args[0])
		done <- outcome{class: classifyMalformedResult(out, nil)}
		return nil
	})
	onErr := js.FuncOf(func(_ js.Value, args []js.Value) interface{} {
		done <- outcome{class: "controlled-error", detail: describeReject(jsReasonKind(args[0]), jsReasonDetail(args[0]))}
		return nil
	})
	defer onErr.Release()
	defer onOK.Release()

	promise := runner.Invoke(js.ValueOf([]interface{}{float64(marker)}))
	promise.Call("then", onOK, onErr)
	select {
	case o := <-done:
		return o.class, o.detail
	case <-time.After(bridgeCallTimeout):
		return "timeout", ""
	}
}

// scenarioSafetyPanicRecovered proves panic containment: a panic raised inside
// a js.FuncOf callback body but recovered by a defer inside that same body
// must not terminate the Go instance, which then keeps serving bridge calls.
// Complements the bridge-panic fatality probe (no recover = instance dies).
func scenarioSafetyPanicRecovered() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("safety-panic-recovered", false, err.Error(), nil, nil, nil)
	}
	var recovered string
	probe := js.FuncOf(func(js.Value, []js.Value) interface{} {
		defer func() {
			if r := recover(); r != nil {
				recovered = fmt.Sprintf("%v", r)
			}
		}()
		panic("safety: deliberate contained panic")
	})
	defer probe.Release()
	probe.Invoke()

	guard := newSettleGuard()
	res := awaitRunner(context.Background(), runner, []float32{3, 3, 3, 3}, guard)
	ok := recovered != "" && res.err == nil && equalFloat32(res.out, doubled([]float32{3, 3, 3, 3}))
	msg := ""
	if recovered == "" {
		msg = "panic was not recovered inside the callback body"
	} else if res.err != nil {
		msg = fmt.Sprintf("instance did not survive the recovered panic: %v", res.err)
	} else if !ok {
		msg = fmt.Sprintf("post-panic call value mismatch: got %v", res.out)
	} else {
		msg = fmt.Sprintf("panic contained by recover (%q); instance alive and serving", recovered)
	}
	return bridgePayload("safety-panic-recovered", ok, msg, res.out, map[string]int{
		"recoveredPanics": 1,
		"laterCallOk":     boolToInt(res.err == nil),
	}, nil)
}

// scenarioSafetyPromiseCallback probes the JS->Go nested-await direction: a
// Go js.FuncOf returns a JS Promise that Go settles from another goroutine,
// and the JS fake runner awaits it before settling its own Promise.
func scenarioSafetyPromiseCallback() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("safety-promise-callback", false, err.Error(), nil, nil, nil)
	}
	var probeRuns int32
	probe := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		atomic.AddInt32(&probeRuns, 1)
		xs := jsFloat32Array(args[0])
		// Task 4 review fix: the Promise executor must be released like any
		// other js.Func. Promise.New invokes it synchronously, so a deferred
		// release at scenario scope runs after settlement.
		executor := js.FuncOf(func(_ js.Value, pargs []js.Value) interface{} {
			resolve := pargs[0]
			go func() {
				jsWait(30) // settle from another goroutine, off the JS thread
				resolve.Invoke(js.ValueOf(toJSFloats(xs)))
			}()
			return nil
		})
		defer executor.Release()
		return js.Global().Get("Promise").New(executor)
	})
	defer probe.Release()
	js.Global().Set("__ktpPromiseProbe", probe)

	guard := newSettleGuard()
	res := awaitRunner(context.Background(), runner, []float32{5, 5, 5, 5}, guard)
	want := doubled([]float32{5, 5, 5, 5})
	ok := res.err == nil && int(atomic.LoadInt32(&probeRuns)) == 1 && equalFloat32(res.out, want)
	msg := ""
	if !ok {
		msg = fmt.Sprintf("probeRuns=%d err=%v out=%v want=%v", atomic.LoadInt32(&probeRuns), res.err, res.out, want)
	} else {
		msg = "Go callback returned a Promise, JS awaited it, Go settled it from another goroutine"
	}
	return bridgePayload("safety-promise-callback", ok, msg, res.out, map[string]int{
		"probeRuns":      int(atomic.LoadInt32(&probeRuns)),
		"settleAttempts": guard.attemptsCount(),
	}, nil)
}

func toJSFloats(xs []float32) js.Value {
	in := make([]interface{}, len(xs))
	for i, v := range xs {
		in[i] = float64(v)
	}
	return js.ValueOf(in)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
