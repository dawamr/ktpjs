# THROWAWAY — Phase 3 wasm spike harness

Task 1 only. This is an isolated Node 26 + Go 1.25 `js/wasm` harness, not an SDK API or production bridge. `main_js_wasm.go` has the required `js && wasm` tag; all `syscall/js` references remain under `cmd/wasm`. The Go probe installs callback handlers for a deterministic fake JS Promise runner and reports a structured result. It does not implement the later lifecycle, cancellation, safety, memory, or benchmark probes.

## Classification

- `main_js_wasm.go`, `report.go`, `main_test.go`, `doc.go`: **THROWAWAY** spike scaffolding. No production imports or contracts.
- `bridge.go`, `bridge_js_wasm.go`, `bridge_js_wasm_test.go`: **THROWAWAY** Task 2 spike bridge and probes.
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

## Task 2 — Promise bridge and callback lifecycle probes (2026-12-10)

Added `bridge.go` (untagged pure helpers), `bridge_js_wasm.go` (tagged scenarios + a spike adapter implementing `pipeline.Detector`/`Recognizer` unchanged), and native tests `bridge_js_wasm_test.go`. `runner.mjs` grows the matching fake-runner behaviors. Each probe runs in its own Node process with a parent timeout (deadlock-safe).

Environment: Go `go1.25.1 darwin/arm64`, Node `v26.13.0`. Command: `make test-wasm-spike`. Raw outputs (one JSON line per scenario, `exit` = runner exit code):

- `bridge-resolve` exit 0: `{"output":[2,4,6,8],"counts":{"settleAttempts":1,"settleSuccesses":1,"settleFailures":0,"microtaskChecks":1},"ok":true}` — resolve exactly once, value intact, no second settlement after a microtask turn.
- `bridge-reject` exit 1: `{"error":"bridge: promise rejected with string reason: fake runner: string rejection","counts":{"settleAttempts":1}}` — non-Error rejection mapped, settled exactly once.
- `bridge-sync-throw` exit 1: `{"error":"bridge: recovered JS exception: JavaScript error: fake runner: sync throw","counts":{"settleAttempts":0}}` — synchronous JS exception surfaces as a Go panic from `Invoke`, recovered and mapped; no settlement attempted.
- `bridge-concurrent` exit 0: `{"counts":{"calls":8,"settled":8}}` — 8 goroutines awaiting separate Promises, all correct values.
- `bridge-nested` exit 0: outer `[14,14,14,14]`, `nestedCalls:1`, `nestedOutput:[6,6,6,6]` — re-entrant Go→JS call started from inside a `js.FuncOf` callback (spawned on a goroutine; the callback itself returns immediately, blocking it would wedge the JS thread).
- `bridge-timeout` exit 0: `{"error":"call abandoned after timeout (JS promise left pending)","counts":{"timeouts":1,"microtaskChecks":1}}` — never-settling Promise abandoned after the 5s bounded timeout; event loop still progresses afterwards (microtask ran).
- `bridge-callback-release` exit 0: `{"counts":{"reuseCalls":5,"reuseCallsAfterReinvocation":5},"detail":{"releasedReinvocation":"returned normally"},"ok":true}` — callback used 5 times, released, then invoked from JS again: **silent no-op** (stderr logs `call to released function`, no JS exception thrown, Go body never re-executes). Release does not revoke the JS handle; use-after-release is undetectable by exception.
- `bridge-panic` exit 1, no report: `panic: bridge: deliberate probe panic inside settlement callback` with a Go stack trace; **the panic escapes the `js.FuncOf` callback and terminates the Go instance**. There is no panic→Promise-rejection conversion. Consequence: settlement callbacks must never panic; contain user code with a `recover` inside the callback if panic isolation is required. The runner contains the blast radius to one Node process.

Conclusions so far (owner-review evidence, not a decision): the promise-bridge pattern (buffered channel + exactly one callback pair + deferred `Release` on every terminal path + bounded timeout) settles reliably under resolve, reject, sync-throw, concurrency (8), nesting, and timeout in Node 26 / Go 1.25. Two runtime findings: (1) panics inside settlement callbacks are fatal to the instance; (2) `js.Func.Release` does not invalidate the JS-side handle, so released functions can be re-invoked harmlessly (no-op with a stderr warning) — callers must treat release as "stop calling", not "revoke".

Not covered here: context/AbortSignal cancellation, worker termination, wrong-goroutine/re-entrancy hazards beyond the nested pattern, tensor copies and memory measurement (later tasks).
