// THROWAWAY Phase 3 spike tests (plan Task 4, native side): pure helper logic
// for the wrong-goroutine, re-entrancy deadlock, panic containment and error
// mapping probes. Actual js/wasm behavior is exercised by the Node harness in
// packages/js/test/wasm-spike.
package main

import "testing"

func TestClassifyMalformedResultClasses(t *testing.T) {
	if got := classifyMalformedResult(nil, nil); got != "undetected-empty" {
		t.Fatalf("nil out/nil err classified %q, want undetected-empty", got)
	}
	if got := classifyMalformedResult([]float32{}, nil); got != "undetected-empty" {
		t.Fatalf("empty out classified %q, want undetected-empty", got)
	}
	if got := classifyMalformedResult(nil, errBridgeAbandoned); got != "controlled-error" {
		t.Fatalf("err classified %q, want controlled-error", got)
	}
	if got := classifyMalformedResult([]float32{1}, nil); got != "resolved-values" {
		t.Fatalf("values classified %q, want resolved-values", got)
	}
}

func TestMalformedVerdictRejectsUndetected(t *testing.T) {
	ok, msg := malformedVerdict(map[string]string{
		"null":   "undetected-empty",
		"object": "controlled-error",
	})
	if ok {
		t.Fatal("undetected malformed result must fail the verdict")
	}
	if msg == "" {
		t.Fatal("verdict must carry a message")
	}
}

func TestMalformedVerdictAcceptsControlledErrors(t *testing.T) {
	ok, msg := malformedVerdict(map[string]string{
		"null":   "controlled-error",
		"object": "controlled-error",
		"string": "controlled-error",
	})
	if !ok || msg == "" {
		t.Fatalf("ok=%v msg=%q, want pass with message", ok, msg)
	}
}

func TestWrongGoroutineVerdictRejectsFailures(t *testing.T) {
	ok, msg := wrongGoroutineVerdict(2, 16, "goroutine 3: js call failed")
	if ok {
		t.Fatal("failed js access must fail the verdict")
	}
	if msg == "" {
		t.Fatal("verdict must carry the first error")
	}
}

func TestWrongGoroutineVerdictRejectsNoOps(t *testing.T) {
	if ok, _ := wrongGoroutineVerdict(0, 0, ""); ok {
		t.Fatal("zero operations must fail the verdict")
	}
}

func TestWrongGoroutineVerdictAcceptsCleanRun(t *testing.T) {
	ok, msg := wrongGoroutineVerdict(0, 16, "")
	if !ok || msg == "" {
		t.Fatalf("ok=%v msg=%q, want pass with message", ok, msg)
	}
}
