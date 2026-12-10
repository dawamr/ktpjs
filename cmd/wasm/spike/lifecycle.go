// THROWAWAY Phase 3 spike helpers (plan Task 3). Pure cancellation and
// goroutine-accounting logic, untagged so the native test file
// lifecycle_js_wasm_test.go can exercise it without syscall/js.
package main

import (
	"fmt"
	"sync/atomic"
)

// goroutineTracker counts goroutines spawned per probe call so the lifecycle
// probe can prove "spawned == exited" after completion or cancellation. It is
// evidence accounting, not a synchronisation primitive.
type goroutineTracker struct {
	spawned int64
	exited  int64
}

func newGoroutineTracker() *goroutineTracker { return &goroutineTracker{} }

func (t *goroutineTracker) enter() { atomic.AddInt64(&t.spawned, 1) }

func (t *goroutineTracker) exit() { atomic.AddInt64(&t.exited, 1) }

func (t *goroutineTracker) spawnedCount() int { return int(atomic.LoadInt64(&t.spawned)) }
func (t *goroutineTracker) exitedCount() int  { return int(atomic.LoadInt64(&t.exited)) }
func (t *goroutineTracker) leakedCount() int {
	return int(atomic.LoadInt64(&t.spawned) - atomic.LoadInt64(&t.exited))
}

// accountingVerdict judges goroutine accounting: every spawned goroutine must
// exit, and the runtime goroutine count must not grow beyond a small
// tolerance (event-loop and runtime goroutines are not attributable to calls).
func accountingVerdict(spawned, exited, before, after, tolerance int) (bool, string) {
	leaked := spawned - exited
	if leaked != 0 {
		return false, fmt.Sprintf("goroutine leak: spawned=%d exited=%d leaked=%d", spawned, exited, leaked)
	}
	if after > before+tolerance {
		return false, fmt.Sprintf("goroutine growth: before=%d after=%d tolerance=%d", before, after, tolerance)
	}
	return true, ""
}

// cancelOutcome judges one cancellation probe: Go must report cancellation and
// no settlement callback may have run after cancellation (the callbacks are
// released on the terminal path; a post-cancel settlement would mean a leak).
func cancelOutcome(cancelled bool, guardAttempts int) (bool, string) {
	if !cancelled {
		return false, "expected context cancellation, call completed instead"
	}
	if guardAttempts != 0 {
		return false, fmt.Sprintf("settlement observed after cancellation: guardAttempts=%d", guardAttempts)
	}
	return true, ""
}
