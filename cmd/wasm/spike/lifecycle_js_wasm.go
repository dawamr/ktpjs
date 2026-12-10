//go:build js && wasm

// THROWAWAY Phase 3 spike scenarios (plan Task 3): context cancellation,
// AbortSignal mapping, worker-termination observability and goroutine
// accounting. Not the production adapter; see ADR-0001 (Proposed) and
// cmd/wasm/spike/README.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall/js"
	"time"
)

// lifecycleWaitMs is how long race probes wait for a late JS settlement after
// Go has already returned from a cancelled call. The JS timer must fire and
// prove the pending Promise is untouched by cancellation.
const lifecycleWaitMs = 400

// cancelDelayMs / lateSettleMs / abortDelayMs shape the deterministic race:
// Go cancels at cancelDelayMs; the unabortable JS timer settles at
// lateSettleMs; the abortable fake runner would settle at abortDelayMs.
const (
	cancelDelayMs  = 50
	lateSettleMs   = 200
	abortDelayMs   = 1000
	runnerCallSpan = 5 * time.Second
)

// callCancellable adds the cancel-before-invoke guard that awaitRunner lacks:
// a pre-cancelled context must never reach the JS runner at all.
func callCancellable(ctx context.Context, runner js.Value, input []float32, guard *settleGuard) bridgeCall {
	if err := ctx.Err(); err != nil {
		return bridgeCall{err: fmt.Errorf("bridge: context cancelled: %w", err)}
	}
	return awaitRunner(ctx, runner, input, guard)
}

// awaitRunnerWithSignal mirrors awaitRunner but passes an AbortSignal to the
// runner as a second argument and aborts the controller when ctx is done.
// Cancellation only signals; it never interrupts the JS function unless the
// runner cooperates by observing the signal.
func awaitRunnerWithSignal(ctx context.Context, runner js.Value, controller js.Value, input []float32, guard *settleGuard) (bc bridgeCall) {
	defer func() {
		if r := recover(); r != nil {
			bc = bridgeCall{err: fmt.Errorf("bridge: recovered JS exception: %v", r)}
		}
	}()

	type settled struct {
		out []float32
		err error
	}
	done := make(chan settled, 2)

	onOK := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		guard.record(true)
		done <- settled{out: jsFloat32Array(args[0])}
		return nil
	})
	onErr := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		guard.record(false)
		done <- settled{err: errors.New(describeReject(jsReasonKind(args[0]), jsReasonDetail(args[0])))}
		return nil
	})
	defer onErr.Release()
	defer onOK.Release()

	inJS := make([]interface{}, len(input))
	for i, v := range input {
		inJS[i] = v
	}
	signal := controller.Get("signal")
	promise := runner.Invoke(js.ValueOf(inJS), signal)
	promise.Call("then", onOK, onErr)

	select {
	case s := <-done:
		bc.out, bc.err = s.out, s.err
	case <-ctx.Done():
		bc.err = fmt.Errorf("bridge: context cancelled: %w", ctx.Err())
	case <-time.After(runnerCallSpan):
		bc.err = errBridgeAbandoned
		bc.timedOut = true
	}
	return bc
}

// lifecycleCounts reads the JS-side probe counters installed by runner.mjs.
func lifecycleCounts() map[string]int {
	c := js.Global().Get("__ktpLifecycle")
	if c.Type() != js.TypeObject {
		return map[string]int{}
	}
	read := func(key string) int {
		v := c.Get(key)
		if v.Type() != js.TypeNumber {
			return 0
		}
		return v.Int()
	}
	return map[string]int{
		"runnerCalls":     read("runnerCalls"),
		"signalSeen":      read("signalSeen"),
		"abortedObserved": read("abortedObserved"),
		"lateSettles":     read("lateSettles"),
		"eventLoopTurns":  read("eventLoopTurns"),
	}
}

// microtaskTurnCounted is microtaskTurn with a JS counter incremented inside
// the microtask callback: probes can report eventLoopTurns as a measurement,
// not a hardcoded 1.
func microtaskTurnCounted() {
	ch := make(chan struct{}, 1)
	f := js.FuncOf(func(js.Value, []js.Value) interface{} {
		if c := js.Global().Get("__ktpLifecycle"); c.Type() == js.TypeObject {
			c.Set("eventLoopTurns", c.Get("eventLoopTurns").Int()+1)
		}
		ch <- struct{}{}
		return nil
	})
	defer f.Release()
	js.Global().Get("Promise").Call("resolve").Call("then", f)
	<-ch
}

// jsWait lets the JS event loop advance for ~ms (timers fire while the Go
// goroutine parks; wasm_exec pumps the event loop).
func jsWait(ms int) {
	ch := make(chan struct{}, 1)
	f := js.FuncOf(func(js.Value, []js.Value) interface{} {
		ch <- struct{}{}
		return nil
	})
	defer f.Release()
	js.Global().Call("setTimeout", f, ms)
	<-ch
}

// runLifecycleScenario executes a Task 3 probe and reports whether the
// scenario name belongs to this file. Each probe runs in its own Node process
// with a parent timeout (deadlock-safe).
func runLifecycleScenario(scenario string) (map[string]any, bool) {
	switch scenario {
	case "lifecycle-cancel-before":
		return scenarioLifecycleCancelBefore(), true
	case "lifecycle-cancel-pending":
		return scenarioLifecycleCancelPending(), true
	case "lifecycle-race-cancel-resolve":
		return scenarioLifecycleRaceCancel("resolve"), true
	case "lifecycle-race-cancel-reject":
		return scenarioLifecycleRaceCancel("reject"), true
	case "lifecycle-abort-signal":
		return scenarioLifecycleAbortSignal(), true
	case "lifecycle-goroutine-accounting":
		return scenarioLifecycleGoroutineAccounting(), true
	case "lifecycle-block":
		return scenarioLifecycleBlock(), true
	}
	return nil, false
}

func scenarioLifecycleCancelBefore() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("lifecycle-cancel-before", false, err.Error(), nil, nil, nil)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before the call is attempted
	guard := newSettleGuard()
	res := callCancellable(ctx, runner, []float32{1, 2, 3, 4}, guard)
	cancelled := res.err != nil && containsContextCanceled(res.err.Error())
	counts := lifecycleCounts()
	counts["guardAttempts"] = guard.attemptsCount()
	ok, msg := cancelOutcome(cancelled, counts["guardAttempts"])
	if ok && counts["runnerCalls"] != 0 {
		ok, msg = false, fmt.Sprintf("runner invoked %d times on a pre-cancelled context, want 0", counts["runnerCalls"])
	}
	if ok {
		msg = res.err.Error()
	}
	return bridgePayload("lifecycle-cancel-before", ok, msg, nil, counts, nil)
}

func scenarioLifecycleCancelPending() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("lifecycle-cancel-pending", false, err.Error(), nil, nil, nil)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(cancelDelayMs, cancel)

	guard := newSettleGuard()
	start := time.Now()
	res := callCancellable(ctx, runner, []float32{1, 2, 3, 4}, guard)
	elapsed := time.Since(start)

	// The JS function is unabortable: trigger its late settle now and prove
	// (a) it still fires and (b) Go no longer observes it.
	late := js.Global().Get("__ktpLateSettle")
	if late.Type() == js.TypeFunction {
		late.Invoke()
	}
	microtaskTurnCounted()
	counts := lifecycleCounts()
	counts["guardAttempts"] = guard.attemptsCount()
	counts["cancelElapsedMs"] = int(elapsed.Milliseconds())

	cancelled := res.err != nil && containsContextCanceled(res.err.Error())
	ok, msg := cancelOutcome(cancelled, counts["guardAttempts"])
	if ok && counts["lateSettles"] != 1 {
		ok, msg = false, fmt.Sprintf("lateSettles=%d, want 1 (JS function must be uninterrupted)", counts["lateSettles"])
	}
	if ok && elapsed > runnerCallSpan {
		ok, msg = false, fmt.Sprintf("cancel returned after %s, want bounded", elapsed)
	}
	if ok {
		msg = res.err.Error()
	}
	return bridgePayload("lifecycle-cancel-pending", ok, msg, nil, counts, nil)
}

// scenarioLifecycleRaceCancel cancels at 50ms while the fake runner settles
// (resolve or reject) at 200ms. Cancellation must win; the unabortable JS
// timer must still settle exactly once; Go must no longer observe it.
func scenarioLifecycleRaceCancel(mode string) map[string]any {
	name := "lifecycle-race-cancel-" + mode
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload(name, false, err.Error(), nil, nil, nil)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(cancelDelayMs, cancel)

	guard := newSettleGuard()
	res := callCancellable(ctx, runner, []float32{1, 2, 3, 4}, guard)
	jsWait(lifecycleWaitMs)
	microtaskTurn()

	counts := lifecycleCounts()
	counts["guardAttempts"] = guard.attemptsCount()
	cancelled := res.err != nil && containsContextCanceled(res.err.Error())
	ok, msg := cancelOutcome(cancelled, counts["guardAttempts"])
	if ok && counts["lateSettles"] != 1 {
		ok, msg = false, fmt.Sprintf("lateSettles=%d, want 1 (JS timer must still settle)", counts["lateSettles"])
	}
	if ok {
		msg = res.err.Error()
	}
	return bridgePayload(name, ok, msg, nil, counts, nil)
}

// scenarioLifecycleAbortSignal maps Go ctx cancellation to a JS AbortSignal:
// Go creates the controller, passes the signal, and aborts on ctx.Done. The
// fake runner observes the signal and settles early: cooperative
// cancellation. Cancellation cannot interrupt an unabortable function.
func scenarioLifecycleAbortSignal() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("lifecycle-abort-signal", false, err.Error(), nil, nil, nil)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	controller := js.Global().Get("AbortController").New()
	time.AfterFunc(cancelDelayMs, func() {
		cancel()
		controller.Call("abort")
	})

	guard := newSettleGuard()
	res := awaitRunnerWithSignal(ctx, runner, controller, []float32{1, 2, 3, 4}, guard)
	microtaskTurn()

	counts := lifecycleCounts()
	counts["guardAttempts"] = guard.attemptsCount()
	// PASS: the runner saw the signal and settled because of the abort.
	// Which Go terminal path wins is a race between ctx.Done and the abort
	// rejection: if ctx.Done wins, callbacks are released before the
	// rejection lands and guardAttempts stays 0 (observed on Node 26). Both
	// outcomes are legitimate; the probe records which one occurred.
	cooperative := counts["signalSeen"] == 1 && counts["abortedObserved"] == 1 && counts["guardAttempts"] <= 1
	settled := res.err != nil && (strings.Contains(res.err.Error(), "cancelled") || strings.Contains(res.err.Error(), "aborted"))
	ok := cooperative && settled
	msg := ""
	if !ok {
		msg = fmt.Sprintf("signalSeen=%d abortedObserved=%d guardAttempts=%d err=%v",
			counts["signalSeen"], counts["abortedObserved"], counts["guardAttempts"], res.err)
	} else {
		msg = res.err.Error()
	}
	return bridgePayload("lifecycle-abort-signal", ok, msg, nil, counts, nil)
}

// scenarioLifecycleGoroutineAccounting tracks 16 call goroutines (8 normal,
// 8 pre-cancelled) and verifies spawned == exited with no runtime growth.
func scenarioLifecycleGoroutineAccounting() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("lifecycle-goroutine-accounting", false, err.Error(), nil, nil, nil)
	}
	const calls = 16
	tracker := newGoroutineTracker()
	var wg sync.WaitGroup
	before := runtime.NumGoroutine()
	for i := 0; i < calls; i++ {
		wg.Add(1)
		tracker.enter()
		go func(i int) {
			defer wg.Done()
			defer tracker.exit()
			ctx := context.Background()
			if i%2 == 1 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel() // half the calls are cancelled before invocation
				defer cancel()
			}
			_ = callCancellable(ctx, runner, []float32{1, 2, 3, 4}, newSettleGuard())
		}(i)
	}
	wg.Wait()
	microtaskTurn()
	jsWait(20)
	microtaskTurn()
	after := runtime.NumGoroutine()

	counts := lifecycleCounts()
	counts["spawned"] = tracker.spawnedCount()
	counts["exited"] = tracker.exitedCount()
	counts["leaked"] = tracker.leakedCount()
	counts["numGoroutineBefore"] = before
	counts["numGoroutineAfter"] = after
	ok, msg := accountingVerdict(counts["spawned"], counts["exited"], before, after, 2)
	if ok && counts["runnerCalls"] != calls/2 {
		ok, msg = false, fmt.Sprintf("runnerCalls=%d, want %d", counts["runnerCalls"], calls/2)
	}
	if ok {
		msg = fmt.Sprintf("goroutines before=%d after=%d", before, after)
	}
	return bridgePayload("lifecycle-goroutine-accounting", ok, msg, nil, counts, nil)
}

// scenarioLifecycleBlock starts a call on a never-settling Promise and then
// parks forever. It runs inside a dedicated Node worker thread; the parent
// terminates the worker mid-call and proves the parent survives. This probe
// never reports ok:true; it reports "blocked" first.
func scenarioLifecycleBlock() map[string]any {
	runner, err := requireRunner()
	if err != nil {
		return bridgePayload("lifecycle-block", false, err.Error(), nil, nil, nil)
	}
	go func() {
		_ = awaitRunner(context.Background(), runner, []float32{1, 2, 3, 4}, newSettleGuard())
	}()
	return bridgePayload("lifecycle-block", true, "", nil, nil, map[string]any{
		"blocked": true,
		"note":    "call parked on never-settling JS Promise; awaiting worker terminate",
	})
}

func containsContextCanceled(msg string) bool {
	return strings.Contains(msg, "context canceled")
}
