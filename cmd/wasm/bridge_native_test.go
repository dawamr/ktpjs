// Native tests for the pure promise-bridge helpers (no syscall/js import;
// this file never compiles under GOOS=js). Plan Task 3 Step 1.
package main

import (
	"errors"
	"fmt"
	"testing"
)

func TestMalformedResultError(t *testing.T) {
	err := malformedResultError("resolved with null")
	if err.Error() != "bridge: malformed result: resolved with null" {
		t.Fatalf("unexpected message: %q", err.Error())
	}
}

func TestDescribeReject(t *testing.T) {
	cases := []struct {
		kind, detail, want string
	}{
		{"error", "boom", "bridge: promise rejected with error reason: boom"},
		{"string", "", "bridge: promise rejected with string reason"},
		{"object", "no field", "bridge: promise rejected with object reason: no field"},
		{"", "x", "bridge: promise rejected with value reason: x"},
		{"", "", "bridge: promise rejected with value reason"},
	}
	for _, c := range cases {
		got := describeReject(c.kind, c.detail).Error()
		if got != c.want {
			t.Errorf("describeReject(%q, %q) = %q, want %q", c.kind, c.detail, got, c.want)
		}
	}
}

func TestRecoverMessage(t *testing.T) {
	got := recoverMessage("then handler", "boom")
	want := "bridge: recovered panic in then handler: boom"
	if got != want {
		t.Fatalf("recoverMessage = %q, want %q", got, want)
	}
}

func TestIsAbandoned(t *testing.T) {
	if !isAbandoned(errBridgeAbandoned) {
		t.Fatal("sentinel must match itself")
	}
	wrapped := fmt.Errorf("call failed: %w", errBridgeAbandoned)
	if !isAbandoned(wrapped) {
		t.Fatal("wrapped sentinel must match")
	}
	if isAbandoned(errors.New("other")) {
		t.Fatal("unrelated error must not match")
	}
	if errBridgeAbandoned.Error() != "bridge: abandoned after timeout" {
		t.Fatalf("sentinel message drifted: %q", errBridgeAbandoned.Error())
	}
}
