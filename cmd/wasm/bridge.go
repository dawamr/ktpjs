// Promise-bridge pure helpers shared by the js && wasm machinery in
// bridge_js_wasm.go. This file is untagged so the native test file
// bridge_native_test.go can exercise the error mapping and classification
// logic without importing syscall/js.
package main

import (
	"errors"
	"fmt"
)

// errBridgeAbandoned is the sentinel for a JS Promise that never settled
// within the bounded bridge timeout; the call is abandoned (rule 6), not
// failed. The JS promise stays pending and its late settlement is ignored.
var errBridgeAbandoned = errors.New("bridge: abandoned after timeout")

// malformedResultError builds the controlled error for a resolved value that
// is not a usable result shape (null, string, wrong type, missing fields):
// rule 3 of the ADR-0001 addendum. The spike showed this is the one failure
// mode that otherwise panics or silently resolves empty.
func malformedResultError(reason string) error {
	return fmt.Errorf("bridge: malformed result: %s", reason)
}

// describeReject maps a JS Promise rejection reason to a categorized Go
// error without echoing arbitrary payloads beyond a short label.
func describeReject(kind, detail string) error {
	if kind == "" {
		kind = "value"
	}
	if detail == "" {
		return fmt.Errorf("bridge: promise rejected with %s reason", kind)
	}
	return fmt.Errorf("bridge: promise rejected with %s reason: %s", kind, detail)
}

// isAbandoned reports whether err is (or wraps) the abandonment sentinel.
func isAbandoned(err error) bool {
	return errors.Is(err, errBridgeAbandoned)
}

// recoverMessage builds the error text used when a panic is recovered inside
// a callback or a synchronous JS call (rule 2: contain, never die).
func recoverMessage(where string, r any) string {
	return fmt.Sprintf("bridge: recovered panic in %s: %v", where, r)
}
