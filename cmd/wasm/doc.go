// Package main documentation for the wasm entry point. This file is
// intentionally untagged so `go vet ./...` and godoc work on native hosts;
// the actual entry point (main.go) and the bridge/adapter machinery
// (bridge_js_wasm.go, adapter_js_wasm.go) carry the js && wasm build tag,
// while the pure helpers they use (bridge.go, adapter.go) and their native
// tests (bridge_native_test.go, adapter_native_test.go) are untagged.
//
// Go owns the pipeline (approach B, ADR-0001): this package exposes
// __ktpInit and __ktpRecognize to JS and implements the pipeline's
// Detector/Recognizer over a JS-provided inference runner following the
// seven ADR-0001 addendum design rules.
package main
