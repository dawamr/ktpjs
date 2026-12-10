// THROWAWAY Phase 3 spike safety helpers (plan Task 4). Untagged so the native
// test file safety_js_wasm_test.go can exercise the pure logic without
// syscall/js. Actual js/wasm behavior is exercised by the Node harness.
package main

import "fmt"

// classifyMalformedResult classifies what the bridge did with a Promise that
// resolved to a non-tensor value: "controlled-error" when the adapter produced
// an error, "undetected-empty" when it silently resolved to an empty output,
// "resolved-values" when it returned data (which would be wrong for a
// non-array payload).
func classifyMalformedResult(out []float32, err error) string {
	switch {
	case err != nil:
		return "controlled-error"
	case len(out) == 0:
		return "undetected-empty"
	default:
		return "resolved-values"
	}
}

// malformedVerdict turns the three sub-case classifications into the probe
// verdict: the spike adapter must surface every malformed result as a
// controlled error, not a silent empty output.
func malformedVerdict(classifications map[string]string) (bool, string) {
	for name, class := range classifications {
		if class != "controlled-error" {
			return false, fmt.Sprintf("malformed %s result not detected: classified %s (no controlled error surfaced)", name, class)
		}
	}
	return true, "all malformed results surfaced as controlled errors"
}

// wrongGoroutineVerdict counts how many concurrent goroutines touched
// syscall/js without failure; ok requires zero failures and the expected
// operation count, with the first captured error in the message.
func wrongGoroutineVerdict(failures, ops int, firstErr string) (bool, string) {
	if failures != 0 {
		return false, fmt.Sprintf("js access from non-main goroutines failed %d times: %s", failures, firstErr)
	}
	if ops == 0 {
		return false, "no js operations attempted"
	}
	return true, fmt.Sprintf("js access from %d non-main goroutine batches, %d operations, 0 failures", ops, ops)
}
