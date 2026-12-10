# THROWAWAY — Phase 3 wasm spike harness

Task 1 only. This is an isolated Node 26 + Go 1.25 `js/wasm` harness, not an SDK API or production bridge. `main_js_wasm.go` has the required `js && wasm` tag; all `syscall/js` references remain under `cmd/wasm`. The Go probe installs callback handlers for a deterministic fake JS Promise runner and reports a structured result. It does not implement the later lifecycle, cancellation, safety, memory, or benchmark probes.

## Classification

- `main_js_wasm.go`, `report.go`, `main_test.go`, `doc.go`: **THROWAWAY** spike scaffolding. No production imports or contracts.
- `bridge.go`, `bridge_js_wasm.go`, `bridge_js_wasm_test.go`: **THROWAWAY** Task 2 spike bridge and probes.
- `lifecycle.go`, `lifecycle_js_wasm.go`, `lifecycle_js_wasm_test.go`: **THROWAWAY** Task 3 cancellation/termination/goroutine probes (Task 3 also adds a one-line lifecycle dispatch to `main_js_wasm.go`).
- `safety.go`, `safety_js_wasm.go`, `safety_js_wasm_test.go`: **THROWAWAY** Task 4 wrong-goroutine/deadlock/error-containment probes (Task 4 also adds a one-line safety dispatch to `main_js_wasm.go`).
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

## Task 3 — Context cancellation, AbortSignal, termination, goroutine lifecycle (2026-12-10)

Added `lifecycle.go` (untagged pure helpers), `lifecycle_js_wasm.go` (tagged scenarios; the plan listed only `lifecycle_js_wasm_test.go`, but probe code must compile into the `go build` artifact, so the implementation file is required for the Node harness to dispatch scenarios), native tests `lifecycle_js_wasm_test.go`, a one-line scenario dispatch in `main_js_wasm.go`, and runner.mjs lifecycle behaviors plus a `worker_threads` mode (`--scenario` unchanged; Worker constructor path). Environment: Go `go1.25.1 darwin/arm64`, Node `v26.13.0`, macOS/arm64. Command: `make test-wasm-spike` (27/27 pass, repeated 3x). Raw outputs (one JSON line per scenario, `exit` = runner exit code):

- `lifecycle-cancel-before` exit 0: `{"counts":{"guardAttempts":0,"runnerCalls":0,...}}` — a pre-cancelled context returns `bridge: context cancelled: context canceled` without ever invoking the JS runner. `callCancellable` adds the cancel-before-invoke guard `awaitRunner` lacks.
- `lifecycle-cancel-pending` exit 0: `{"counts":{"guardAttempts":0,"lateSettles":1,"cancelElapsedMs":3,"eventLoopTurns":1}}` — cancel returns in 3ms while the JS Promise is still pending; the JS function is unabortable: its late settle still fires (`lateSettles=1`) but Go observes nothing (`guardAttempts=0`, callbacks already released, stderr shows the known `call to released function` no-op); the event loop keeps turning after cancel. `eventLoopTurns` is measured: a JS counter incremented inside the microtask callback (Task 3 review fix; no longer hardcoded).
- `lifecycle-race-cancel-resolve` / `lifecycle-race-cancel-reject` exit 0: cancel at 50ms beats a JS timer settling at 200ms; late settle fires exactly once (`lateSettles=1`), Go no longer observes it (`guardAttempts=0`). Race margin is 50ms vs 200ms (margin-based, not deterministic); explicit ordering is available via the `__ktpLateSettle` pattern.
- `lifecycle-abort-signal` exit 0: `{"counts":{"signalSeen":1,"abortedObserved":1,"guardAttempts":0}}` — Go maps ctx to a JS `AbortController`/`AbortSignal` and passes the signal to the runner; the abortable fake runner observes the abort and settles early. **Race finding:** ctx.Done and the abort rejection race for Go's select; on this run ctx.Done won, so callbacks were released before the abort rejection landed (`guardAttempts=0`). Either terminal path is legitimate; the probe accepts both and records which occurred. Cooperative cancellation is demonstrated end to end (runner saw the signal, aborted, and settled); non-cooperative (unabortable) runners are only abandoned, never interrupted.
- `lifecycle-goroutine-accounting` exit 0: `{"counts":{"spawned":16,"exited":16,"leaked":0,"runnerCalls":8,"numGoroutineBefore":1,"numGoroutineAfter":2}}` — 16 tracked call goroutines (8 normal + 8 pre-cancelled) all exit; no leak. `runtime.NumGoroutine` went 1 → 2 (+1, inside the probe's tolerance of 2): wasm runtime goroutines (timer/event-loop management) are not attributable to calls; the method counts only explicitly tracked goroutines for leak accounting.
- `lifecycle-worker-terminate` (Node-only, `worker_threads`; the browser analog is a real Web Worker, Task 6): Go starts a call on a never-settling Promise, reports `blocked:true`, and parks (`select{}`); the parent terminates the worker mid-call, survives, and a fresh worker runs a clean call (`ok:true`) afterwards. **Node 26 finding:** `postMessage` to a terminated worker neither throws nor emits an `error` event — it is silently dropped. There is no resurrection path; a new call requires a new worker/Go instance. The terminated instance cannot report its own goroutine/memory state; reclamation is observable only from the parent (worker thread gone), which is the documented limitation.

Conclusions so far (owner-review evidence, not a decision): cancellation is signalling only. `ctx.Done()` returns promptly, releases callbacks, and leaves unabortable JS Promises pending with no leak of tracked goroutines. Cooperative cancellation via AbortSignal works when the runner observes the signal, but Go's ctx.Done path can win the race and release callbacks before the cooperative settlement lands. Worker termination cleanly kills the Go instance; only a fresh instance can serve later calls.

Not covered here: tensor copies and memory measurement (Task 5), wrong-goroutine/re-entrancy hazards (Task 4).

## Task 4 — Deadlock/re-entrancy and error containment probes (2026-12-10)

Added `safety.go` (untagged pure helpers), `safety_js_wasm.go` (tagged scenarios; same rationale as Task 3: probe code must compile into the `go build` artifact for the Node harness), native tests `safety_js_wasm_test.go`, a one-line scenario dispatch in `main_js_wasm.go`, and runner.mjs/runner.test.mjs safety behaviors and contract tests. Environment: Go `go1.25.1 darwin/arm64`, Node `v26.13.0`, macOS/arm64. Command: `make test-wasm-spike` (27/27 pass, repeated 3x; `make ci` and `gofmt -l cmd/wasm` clean). Raw outputs (one JSON line per scenario, `exit` = runner exit code):

- `safety-wrong-goroutine` exit 0: `{"counts":{"batches":8,"ops":16,"failures":0,"callerMix":2},"ok":true}` — 8 goroutines concurrently performed pure `js.Value` operations (read, call, `FuncOf` invoke/release) and full bridge calls while the main goroutine also called the bridge; all 16 operations succeeded. On `GOOS=js` all goroutines share one thread, so "wrong goroutine" access is safe in practice; the probe records this as an observation, not a guarantee for multi-threaded runtimes.
- `safety-deadlock` exit 1, no report — the classic re-entrancy deadlock reproduced exactly: a `js.FuncOf` callback blocks on a channel that only a JS event-loop settlement can close. Go's runtime detects it and crashes the instance:

  ```
  fatal error: all goroutines are asleep - deadlock!
  goroutine 1 [select (no cases)]:
  main.scenarioSafetyDeadlock()
  goroutine 7 [chan receive]:
  main.scenarioSafetyDeadlock.func1(...)
  syscall/js.handleEvent()
  exit code: 2
  ```

  Consequence (same as the bridge-panic finding): never block inside a `js.FuncOf` callback; spawn a goroutine and return (the bridge-nested pattern). The crash is contained to one Node process by the runner's per-scenario design; the parent timeout (124) covers any hang variant.
- `safety-reject-error` exit 0: `{"error":"bridge: promise rejected with error reason: fake runner: error rejection","counts":{"rejectKind":1,"settleAttempts":1},"ok":true}` — an `Error` rejection keeps both the category (`error` reason) and the message; complements Task 2's non-Error (string) rejection.
- `safety-malformed` exit 1, `ok:false`: `{"detail":{"classifications":{"null":"undetected-empty","object":"panic","string":"undetected-empty"},"details":{"object":"syscall/js: call of Value.Int on undefined"}},...}` — **adapter gap finding:** the bridge does not surface malformed results as controlled errors. `resolve(null)` and `resolve("text")` silently resolve to an empty output (`jsFloat32Array` returns nil, no error); `resolve({not:"an array"})` panics inside the settlement callback (`Value.Int` on the missing `length`) and, without a recover in the callback body, would be fatal like bridge-panic. The probe contains the panic with a recover in the callback body to classify it. Consequence for the production adapter: validate the resolved shape before conversion and map every non-tensor resolution to an error.
- `safety-panic-recovered` exit 0: `{"error":"panic contained by recover (\"safety: deliberate contained panic\"); instance alive and serving","counts":{"recoveredPanics":1,"laterCallOk":1},"ok":true}` — a panic inside a `js.FuncOf` callback recovered by a defer inside that same body does not terminate the instance; a subsequent bridge call settles correctly. Containment is possible, but only if the adapter wraps callback bodies itself.
- `safety-promise-callback` exit 0: `{"output":[10,10,10,10],"counts":{"probeRuns":1,"settleAttempts":1},"ok":true}` — a Go `js.FuncOf` returned a JS `Promise` (`Promise.New(executor)`), the JS fake runner `await`ed it, and Go settled it from another goroutine: the JS→Go→JS nested-await direction works. Two probe bugs were found and fixed while building this probe (they are not bridge findings): `js.ValueOf` rejects `float32` and `map[string]string` payloads (`panic: ValueOf: invalid value`), and `Value.Call("new", ...)` is not the constructor API (`Value.New` is).

Conclusions so far (owner-review evidence, not a decision): wrong-goroutine `syscall/js` access is safe on the single-threaded wasm runtime. Blocking inside a callback awaiting the event loop is a fatal, runtime-detected deadlock (crash, not hang). Panic containment requires a recover inside the callback body. Error mapping keeps cause and category for both `Error` and non-Error rejections. Malformed resolutions are the one uncontrolled gap: silent empty output or a panic instead of a controlled error.

Not covered here: tensor copies and memory measurement (Task 5); browser/Worker verification is Task 6 (optional, not run).
