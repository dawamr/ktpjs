//go:build js && wasm

// Command wasm is the browser adapter entry point built with
// GOOS=js GOARCH=wasm. Phase 1: a stub that signals readiness to JS and
// blocks. The WASM bridge (Promise-returning entry point, JS-provided
// Detector/Recognizer runner) arrives in Phase 3.
package main

import "syscall/js"

func main() {
	js.Global().Set("__ktpGoReady", js.ValueOf(true))
	select {} // block forever; JS drives the adapter
}
