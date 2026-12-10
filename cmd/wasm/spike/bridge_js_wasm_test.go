// THROWAWAY Phase 3 spike tests (plan Task 2, native side): pure helper logic
// for the Promise-bridge probes. Actual js/wasm behavior is exercised by the
// Node harness in packages/js/test/wasm-spike.
package main

import (
	"errors"
	"strings"
	"testing"
)

func TestSettleGuardFirstSettlementWins(t *testing.T) {
	g := newSettleGuard()
	if !g.record(true) {
		t.Fatal("first record should report first=true")
	}
	if g.record(false) || g.record(true) {
		t.Fatal("subsequent records must not report first")
	}
	if g.attemptsCount() != 3 {
		t.Fatalf("attempts = %d, want 3", g.attemptsCount())
	}
	if g.successesCount() != 2 || g.failuresCount() != 1 {
		t.Fatalf("successes = %d, failures = %d, want 2/1", g.successesCount(), g.failuresCount())
	}
}

func TestSettleGuardConcurrentRecords(t *testing.T) {
	g := newSettleGuard()
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			g.record(true)
			done <- struct{}{}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	if g.attemptsCount() != 8 || g.successesCount() != 8 {
		t.Fatalf("attempts = %d, successes = %d, want 8/8", g.attemptsCount(), g.successesCount())
	}
}

func TestDoubledMatchesFakeRunnerRule(t *testing.T) {
	got := doubled([]float32{1, 2, 3, 4})
	want := []float32{2, 4, 6, 8}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("doubled[%d] = %v, want %v", i, got, want)
		}
	}
}

func TestDescribeRejectCategorisesReasons(t *testing.T) {
	cases := []struct {
		kind, detail, wantSub string
	}{
		{"string", "fake runner: string rejection", "bridge: promise rejected with string reason: fake runner: string rejection"},
		{"error", "boom", "bridge: promise rejected with error reason: boom"},
		{"object", "", "bridge: promise rejected with object reason"},
		{"", "", "bridge: promise rejected with value reason"},
	}
	for _, c := range cases {
		got := describeReject(c.kind, c.detail)
		if got != c.wantSub {
			t.Errorf("describeReject(%q, %q) = %q, want %q", c.kind, c.detail, got, c.wantSub)
		}
	}
}

func TestErrBridgeAbandonedIsDistinctError(t *testing.T) {
	if !errors.Is(errBridgeAbandoned, errBridgeAbandoned) || errBridgeAbandoned == nil {
		t.Fatal("errBridgeAbandoned must be a usable sentinel")
	}
	if !strings.Contains(errBridgeAbandoned.Error(), "abandoned") {
		t.Fatalf("sentinel text = %q", errBridgeAbandoned.Error())
	}
}

func TestBridgePayloadOmitsEmptyOptionalFields(t *testing.T) {
	p := bridgePayload("s", true, "", nil, nil, nil)
	if _, ok := p["output"]; ok {
		t.Error("output must be omitted when nil")
	}
	if _, ok := p["counts"]; ok {
		t.Error("counts must be omitted when empty")
	}
	if _, ok := p["detail"]; ok {
		t.Error("detail must be omitted when empty")
	}
	p = bridgePayload("s", false, "boom", []float32{1}, map[string]int{"k": 1}, map[string]any{"d": 2})
	for _, key := range []string{"output", "counts", "detail"} {
		if _, ok := p[key]; !ok {
			t.Errorf("payload missing key %q: %v", key, p)
		}
	}
}
