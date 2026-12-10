// THROWAWAY Phase 3 spike helpers (plan Task 2). Untagged so the native test
// file bridge_js_wasm_test.go can exercise the pure logic without syscall/js.
package main

import (
	"errors"
	"fmt"
	"sync/atomic"
)

// errBridgeAbandoned is the sentinel for a JS Promise that never settled
// within the bounded bridge timeout; the call is abandoned, not failed.
var errBridgeAbandoned = errors.New("bridge: call abandoned after timeout (JS promise left pending)")

// settleGuard counts settlement attempts of an awaited JS Promise so probes can
// assert "exactly once". It is not a synchronisation primitive: the buffered
// result channel does the blocking; the guard only records evidence.
type settleGuard struct {
	attempts  int32
	successes int32
	failures  int32
}

func newSettleGuard() *settleGuard { return &settleGuard{} }

// record notes one settlement attempt and reports whether it was the first.
func (g *settleGuard) record(ok bool) bool {
	if ok {
		atomic.AddInt32(&g.successes, 1)
	} else {
		atomic.AddInt32(&g.failures, 1)
	}
	n := atomic.AddInt32(&g.attempts, 1)
	return n == 1
}

func (g *settleGuard) attemptsCount() int  { return int(atomic.LoadInt32(&g.attempts)) }
func (g *settleGuard) successesCount() int { return int(atomic.LoadInt32(&g.successes)) }
func (g *settleGuard) failuresCount() int  { return int(atomic.LoadInt32(&g.failures)) }

// doubled is the deterministic fake inference transform. The JS fake runner in
// runner.mjs implements the same rule independently; probes compare the two.
func doubled(in []float32) []float32 {
	out := make([]float32, len(in))
	for i, v := range in {
		out[i] = v * 2
	}
	return out
}

// describeReject turns a JS rejection reason into a categorised Go error string
// without echoing arbitrary payloads beyond a short label.
func describeReject(kind, detail string) string {
	if kind == "" {
		kind = "value"
	}
	if detail == "" {
		return fmt.Sprintf("bridge: promise rejected with %s reason", kind)
	}
	return fmt.Sprintf("bridge: promise rejected with %s reason: %s", kind, detail)
}

// bridgePayload builds the structured JSON report for the bridge-family
// probes. Optional fields are omitted when empty so each report carries only
// evidence the scenario actually produced.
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
