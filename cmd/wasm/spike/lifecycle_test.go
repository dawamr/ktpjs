// THROWAWAY Phase 3 spike tests (plan Task 3, native side): pure helper logic
// for the cancellation, AbortSignal and goroutine-accounting probes. Actual
// js/wasm behavior is exercised by the Node harness in
// packages/js/test/wasm-spike.
package main

import (
	"strings"
	"sync"
	"testing"
)

func TestGoroutineTrackerCountsSpawnAndExit(t *testing.T) {
	tr := newGoroutineTracker()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		tr.enter()
		go func() {
			defer wg.Done()
			tr.exit()
		}()
	}
	wg.Wait()
	if tr.spawnedCount() != 8 || tr.exitedCount() != 8 || tr.leakedCount() != 0 {
		t.Fatalf("spawned=%d exited=%d leaked=%d, want 8/8/0",
			tr.spawnedCount(), tr.exitedCount(), tr.leakedCount())
	}
}

func TestAccountingVerdictRejectsLeak(t *testing.T) {
	ok, msg := accountingVerdict(4, 3, 10, 12, 2)
	if ok {
		t.Fatal("leaked goroutine must fail the verdict")
	}
	if !strings.Contains(msg, "leak") {
		t.Fatalf("msg = %q, want leak mention", msg)
	}
}

func TestAccountingVerdictRejectsGrowth(t *testing.T) {
	ok, msg := accountingVerdict(4, 4, 10, 14, 2)
	if ok {
		t.Fatal("unexplained growth must fail the verdict")
	}
	if !strings.Contains(msg, "growth") {
		t.Fatalf("msg = %q, want growth mention", msg)
	}
}

func TestAccountingVerdictAcceptsCleanAccounting(t *testing.T) {
	ok, msg := accountingVerdict(16, 16, 12, 13, 2)
	if !ok || msg != "" {
		t.Fatalf("ok=%v msg=%q, want clean pass", ok, msg)
	}
}

func TestCancelOutcomeRequiresCancellationAndNoSettlement(t *testing.T) {
	if ok, msg := cancelOutcome(false, 0); ok || !strings.Contains(msg, "expected context cancellation") {
		t.Fatalf("completed call must fail: ok=%v msg=%q", ok, msg)
	}
	if ok, msg := cancelOutcome(true, 2); ok || !strings.Contains(msg, "after cancellation") {
		t.Fatalf("post-cancel settlement must fail: ok=%v msg=%q", ok, msg)
	}
	if ok, msg := cancelOutcome(true, 0); !ok || msg != "" {
		t.Fatalf("clean cancellation must pass: ok=%v msg=%q", ok, msg)
	}
}
