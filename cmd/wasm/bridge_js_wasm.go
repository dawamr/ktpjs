//go:build js && wasm

// Production promise bridge (Phase 3, rewritten from the spike pattern per
// ADR-0001 addendum design rules): await a JS Promise from Go without ever
// blocking the event loop, with exactly-once settlement, panic containment
// in every callback, pre-conversion shape validation, bounded timeout and
// release of every js.Func on every terminal path.
package main

import (
	"context"
	"fmt"
	"syscall/js"
	"time"
)

// awaitPromise waits for a JS Promise to settle and returns the resolved
// value. The calling goroutine parks on a buffered channel, so the JS event
// loop keeps running (rule 1). Behavior:
//   - resolved value is validated to be a usable object BEFORE any
//     conversion (rule 3): null/string/number/bool/function resolve to the
//     controlled "bridge: malformed result" error;
//   - JS rejection (Error or non-Error reason) maps to a Go error;
//   - a synchronous throw while attaching the handlers maps to a Go error;
//   - ctx cancellation abandons the promise (rule 6) with ctx.Err();
//   - timeout abandons the promise with errBridgeAbandoned.
//
// Every terminal path releases the then/catch handlers (rule 5), and each
// handler body recovers its own panics (rule 2).
func awaitPromise(ctx context.Context, promise js.Value, timeout time.Duration) (value js.Value, err error) {
	type settled struct {
		value js.Value
		err   error
	}
	done := make(chan settled, 2) // buffered: a late handler must never block

	onOK := js.FuncOf(func(this js.Value, args []js.Value) (result interface{}) {
		defer func() {
			if r := recover(); r != nil {
				done <- settled{err: fmt.Errorf("%s", recoverMessage("then handler", r))}
			}
		}()
		if len(args) == 0 {
			done <- settled{err: malformedResultError("resolved with no value")}
			return nil
		}
		v := args[0]
		switch v.Type() {
		case js.TypeObject:
			done <- settled{value: v}
		default:
			done <- settled{err: malformedResultError("resolved with " + valueTypeName(v))}
		}
		return nil
	})
	onErr := js.FuncOf(func(this js.Value, args []js.Value) (result interface{}) {
		defer func() {
			if r := recover(); r != nil {
				done <- settled{err: fmt.Errorf("%s", recoverMessage("catch handler", r))}
			}
		}()
		done <- settled{err: describeReject(rejectKind(args), rejectDetail(args))}
		return nil
	})
	// LIFO order: the recover defer below runs first, then onOK.Release,
	// then onErr.Release. The handlers stay attached while promise.Call runs,
	// so a synchronous throw inside it is still caught by the recover defer
	// before either handler is released.
	defer onErr.Release()
	defer onOK.Release()
	defer func() {
		if r := recover(); r != nil {
			value = js.Value{}
			err = fmt.Errorf("%s", recoverMessage("attaching promise handlers", r))
		}
	}()

	promise.Call("then", onOK, onErr)

	select {
	case s := <-done:
		return s.value, s.err
	case <-ctx.Done():
		return js.Value{}, fmt.Errorf("bridge: context cancelled: %w", ctx.Err())
	case <-time.After(timeout):
		return js.Value{}, errBridgeAbandoned
	}
}

// valueTypeName names a js.Value type for controlled error messages.
func valueTypeName(v js.Value) string {
	switch v.Type() {
	case js.TypeUndefined:
		return "undefined"
	case js.TypeNull:
		return "null"
	case js.TypeBoolean:
		return "boolean"
	case js.TypeNumber:
		return "number"
	case js.TypeString:
		return "string"
	case js.TypeSymbol:
		return "symbol"
	case js.TypeFunction:
		return "function"
	default:
		return "value"
	}
}

// rejectKind classifies a rejection reason: "error" for Error instances,
// "string", "object", or "value".
func rejectKind(args []js.Value) string {
	if len(args) == 0 {
		return "value"
	}
	v := args[0]
	switch v.Type() {
	case js.TypeString:
		return "string"
	case js.TypeObject:
		if v.InstanceOf(js.Global().Get("Error")) {
			return "error"
		}
		return "object"
	default:
		return "value"
	}
}

// rejectDetail extracts a short message from a rejection reason.
func rejectDetail(args []js.Value) string {
	if len(args) == 0 {
		return ""
	}
	v := args[0]
	switch v.Type() {
	case js.TypeString:
		return v.String()
	case js.TypeObject:
		if m := v.Get("message"); m.Type() == js.TypeString {
			return m.String()
		}
	}
	return ""
}
