# THROWAWAY — Phase 3 wasm spike harness

Task 1 only. This is an isolated Node 26 + Go 1.25 `js/wasm` harness, not an SDK API or production bridge. `main_js_wasm.go` has the required `js && wasm` tag; all `syscall/js` references remain under `cmd/wasm`. The Go probe installs callback handlers for a deterministic fake JS Promise runner and reports a structured result. It does not implement the later lifecycle, cancellation, safety, memory, or benchmark probes.

## Classification

- `main_js_wasm.go`, `report.go`, `main_test.go`, `doc.go`: **THROWAWAY** spike scaffolding. No production imports or contracts.
- Node runner/tests and this README: **THROWAWAY** Task 1 spike harness/contract tests.
- `dist/spike/*`: generated and ignored; **THROWAWAY**, never commit.
- Make target is spike-only and does not alter `build-wasm`, `make test`, or production entry point.

## Run

```sh
make test-wasm-spike
```

Verified environment (Task 1, 2026-12-10): Go `go1.25.1 darwin/arm64`, Node `v26.13.0`, macOS/arm64. Invocation: `make test-wasm-spike` (builds `dist/spike/ktp-spike.wasm` with `GOOS=js GOARCH=wasm`, copies `$(go env GOROOT)/lib/wasm/wasm_exec.js`, runs `node --test` in `packages/js/test/wasm-spike`). `GOOS=js GOARCH=wasm go test ./cmd/wasm/spike/` fails with `exec format error` (host exec, no Node runner), confirming the custom Node harness is the required test path.

The target builds `dist/spike/ktp-spike.wasm`, copies the active Go toolchain's `lib/wasm/wasm_exec.js`, then runs the Node test harness. `runner.mjs` accepts `success`, `js-reject`, `go-fail`, and `hang` scenarios; a timeout exits 124. No network, dependencies, identity data, models or external assets.

Node's `node:test` contract tests include missing WASM and runtime artifacts, bounded timeout, deterministic success, rejected JS Promise/Go-side failure, and forced Go-side failure. The native Go test checks the JSON report contract. `GOOS=js GOARCH=wasm go test` is not the execution path; use this explicit Node harness.

Task 1 does not establish that Go→JS Promise waiting is safe: later spike tasks must test event-loop progress, callback release across outcomes, cancellation, worker termination, hazardous goroutine behavior, and memory.
