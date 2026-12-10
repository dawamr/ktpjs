# THROWAWAY — Phase 3 wasm spike harness

Throwaway Phase 3 spike harness (plan Tasks 1-5): an isolated Node 26 + Go 1.25 `js/wasm` test driver, not an SDK API or production bridge. `main_js_wasm.go` has the required `js && wasm` tag; all `syscall/js` references remain under `cmd/wasm`. The Go probes install callback handlers for a deterministic fake JS Promise runner and report one structured result per scenario; the full scenario list is maintained in the `runner.mjs` header comment. It does not implement production lifecycle, cancellation, or memory behavior.

## Classification

- `main_js_wasm.go`, `report.go`, `main_test.go`, `doc.go`: **THROWAWAY** spike scaffolding. No production imports or contracts.
- `bridge.go`, `bridge_js_wasm.go`, `bridge_test.go`: **THROWAWAY** Task 2 spike bridge and probes.
- `lifecycle.go`, `lifecycle_js_wasm.go`, `lifecycle_test.go`: **THROWAWAY** Task 3 cancellation/termination/goroutine probes (Task 3 also adds a one-line lifecycle dispatch to `main_js_wasm.go`).
- `safety.go`, `safety_js_wasm.go`, `safety_test.go`: **THROWAWAY** Task 4 wrong-goroutine/deadlock/error-containment probes (Task 4 also adds a one-line safety dispatch to `main_js_wasm.go`).
- `memory.go`, `memory_js_wasm.go`, `memory_test.go`: **THROWAWAY** Task 5 tensor-copy integrity, benchmark and memory-growth probes (Task 5 also adds a one-line memory dispatch to `main_js_wasm.go`).
- Node runner/tests and this README: **THROWAWAY** Task 1 spike harness/contract tests.
- `dist/spike/*`: generated and ignored; **THROWAWAY**, never commit.
- Make target is spike-only and does not alter `build-wasm`, `make test`, or production entry point.

## Run

```sh
make test-wasm-spike
```

Verified environment (Task 1, 2026-12-10): Go `go1.25.1 darwin/arm64`, Node `v26.13.0`, macOS/arm64. Invocation: `make test-wasm-spike` (builds `dist/spike/ktp-spike.wasm` with `GOOS=js GOARCH=wasm`, copies `$(go env GOROOT)/lib/wasm/wasm_exec.js`, runs `node --test` in `packages/js/test/wasm-spike`). `GOOS=js GOARCH=wasm go test ./cmd/wasm/spike/` fails with `exec format error` (host exec, no Node runner), confirming the custom Node harness is the required test path.

The target builds `dist/spike/ktp-spike.wasm`, copies the active Go toolchain's `lib/wasm/wasm_exec.js`, then runs the Node test harness. `runner.mjs` dispatches the scenario named by `--scenario`; the list (Task 1 harness contract, bridge, lifecycle, safety, memory) is at the top of `runner.mjs`; a timeout exits 124. No network, dependencies, identity data, models or external assets.

Node's `node:test` contract tests include missing WASM and runtime artifacts, bounded timeout, deterministic success, rejected JS Promise/Go-side failure, and forced Go-side failure. The native Go test checks the JSON report contract. `GOOS=js GOARCH=wasm go test` is not the execution path; use this explicit Node harness.

Task 1 does not establish that Go→JS Promise waiting is safe: later spike tasks must test event-loop progress, callback release across outcomes, cancellation, worker termination, hazardous goroutine behavior, and memory.

## Task 2 — Promise bridge and callback lifecycle probes (2026-12-10)

Added `bridge.go` (untagged pure helpers), `bridge_js_wasm.go` (tagged scenarios + a spike adapter implementing `pipeline.Detector`/`Recognizer` unchanged), and native tests `bridge_test.go`. `runner.mjs` grows the matching fake-runner behaviors. Each probe runs in its own Node process with a parent timeout (deadlock-safe).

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

Added `lifecycle.go` (untagged pure helpers), `lifecycle_js_wasm.go` (tagged scenarios; the plan listed only `lifecycle_js_wasm_test.go`, but probe code must compile into the `go build` artifact, so the implementation file is required for the Node harness to dispatch scenarios), native tests `lifecycle_test.go`, a one-line scenario dispatch in `main_js_wasm.go`, and runner.mjs lifecycle behaviors plus a `worker_threads` mode (`--scenario` unchanged; Worker constructor path). Environment: Go `go1.25.1 darwin/arm64`, Node `v26.13.0`, macOS/arm64. Command: `make test-wasm-spike` (27/27 pass, repeated 3x). Raw outputs (one JSON line per scenario, `exit` = runner exit code):

- `lifecycle-cancel-before` exit 0: `{"counts":{"guardAttempts":0,"runnerCalls":0,...}}` — a pre-cancelled context returns `bridge: context cancelled: context canceled` without ever invoking the JS runner. `callCancellable` adds the cancel-before-invoke guard `awaitRunner` lacks.
- `lifecycle-cancel-pending` exit 0: `{"counts":{"guardAttempts":0,"lateSettles":1,"cancelElapsedMs":3,"eventLoopTurns":1}}` — cancel returns in 3ms while the JS Promise is still pending; the JS function is unabortable: its late settle still fires (`lateSettles=1`) but Go observes nothing (`guardAttempts=0`, callbacks already released, stderr shows the known `call to released function` no-op); the event loop keeps turning after cancel. `eventLoopTurns` is measured: a JS counter incremented inside the microtask callback (Task 3 review fix; no longer hardcoded).
- `lifecycle-race-cancel-resolve` / `lifecycle-race-cancel-reject` exit 0: cancel at 50ms beats a JS timer settling at 200ms; late settle fires exactly once (`lateSettles=1`), Go no longer observes it (`guardAttempts=0`). Race margin is 50ms vs 200ms (margin-based, not deterministic); explicit ordering is available via the `__ktpLateSettle` pattern.
- `lifecycle-abort-signal` exit 0: `{"counts":{"signalSeen":1,"abortedObserved":1,"guardAttempts":0}}` — Go maps ctx to a JS `AbortController`/`AbortSignal` and passes the signal to the runner; the abortable fake runner observes the abort and settles early. **Race finding:** ctx.Done and the abort rejection race for Go's select; on this run ctx.Done won, so callbacks were released before the abort rejection landed (`guardAttempts=0`). Either terminal path is legitimate; the probe accepts both and records which occurred. Cooperative cancellation is demonstrated end to end (runner saw the signal, aborted, and settled); non-cooperative (unabortable) runners are only abandoned, never interrupted.
- `lifecycle-goroutine-accounting` exit 0: `{"counts":{"spawned":16,"exited":16,"leaked":0,"runnerCalls":8,"numGoroutineBefore":1,"numGoroutineAfter":2}}` — 16 tracked call goroutines (8 normal + 8 pre-cancelled) all exit; no leak. `runtime.NumGoroutine` went 1 → 2 (+1, inside the probe's tolerance of 2): wasm runtime goroutines (timer/event-loop management) are not attributable to calls; the method counts only explicitly tracked goroutines for leak accounting.
- `lifecycle-worker-terminate` (Node `worker_threads` + browser Web Worker, Task 6): Go starts a call on a never-settling Promise, reports `blocked:true`, and parks (`select{}`); the parent terminates the worker mid-call, survives, and a fresh worker runs a clean call (`ok:true`) afterwards. **Node 26 / Chrome 159 finding:** `postMessage` to a terminated worker neither throws nor emits an `error` event — it is silently dropped. There is no resurrection path; a new call requires a new worker/Go instance. The terminated instance cannot report its own goroutine/memory state; reclamation is observable only from the parent (worker thread gone), which is the documented limitation.

Conclusions so far (owner-review evidence, not a decision): cancellation is signalling only. `ctx.Done()` returns promptly, releases callbacks, and leaves unabortable JS Promises pending with no leak of tracked goroutines. Cooperative cancellation via AbortSignal works when the runner observes the signal, but Go's ctx.Done path can win the race and release callbacks before the cooperative settlement lands. Worker termination cleanly kills the Go instance; only a fresh instance can serve later calls.

Not covered here: tensor copies and memory measurement (Task 5), wrong-goroutine/re-entrancy hazards (Task 4).

## Task 4 — Deadlock/re-entrancy and error containment probes (2026-12-10)

Added `safety.go` (untagged pure helpers), `safety_js_wasm.go` (tagged scenarios; same rationale as Task 3: probe code must compile into the `go build` artifact for the Node harness), native tests `safety_test.go`, a one-line scenario dispatch in `main_js_wasm.go`, and runner.mjs/runner.test.mjs safety behaviors and contract tests. Environment: Go `go1.25.1 darwin/arm64`, Node `v26.13.0`, macOS/arm64. Command: `make test-wasm-spike` (27/27 pass, repeated 3x; `make ci` and `gofmt -l cmd/wasm` clean). Raw outputs (one JSON line per scenario, `exit` = runner exit code):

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

Not covered here: tensor copies and memory measurement (Task 5); browser/Worker verification is Task 6 (run: see below).

## Task 5 — Tensor copy and repeated-call measurements (2026-12-10)

Added `memory.go` (untagged pure helpers: deterministic fill, FNV-1a checksum, sample statistics), `memory_js_wasm.go` (tagged scenarios: `memory-integrity`, `memory-benchmark`, `memory-repeat-growth`, `memory-repeat-retain`, plus the typed-array round-trip path using `js.CopyBytesToJS`/`js.CopyBytesToGo`), native tests `memory_test.go`, a one-line memory dispatch in `main_js_wasm.go`, and runner.mjs/runner.test.mjs memory behaviors and contract tests. No new dependencies; `syscall/js` stays under `cmd/wasm` behind `js && wasm`.

**Naming note (fixed under review):** the Go toolchain applies an implicit `GOARCH=wasm` build constraint to any file named `*_wasm_test.go`, so the Task 2-4 test files originally named `bridge_js_wasm_test.go`, `lifecycle_js_wasm_test.go` and `safety_js_wasm_test.go` never compiled in a native `go test` run (17 test functions dead). The pure helpers they exercise (`errBridgeAbandoned`, `bridgePayload`) were moved from the `js && wasm`-tagged `bridge_js_wasm.go` into the untagged `bridge.go`, and the three test files were renamed `bridge_test.go`, `lifecycle_test.go`, `safety_test.go` (no `syscall/js` imports). `go test ./cmd/wasm/spike/` now runs all 26 native tests, and the wasm build still compiles (`GOOS=js GOARCH=wasm go build/test -c`). The plan's `memory_js_wasm_test.go` became `memory_test.go` for the same reason.

Environment: Go `go1.25.1 darwin/arm64`, Node `v26.13.0`, macOS/arm64. Command: `make test-wasm-spike` (31/31 pass, repeated 5x under review; growth scenario now 25 calls, bounded by a 90 s test timeout and an 85 s runner `--timeout`), `make ci` pass, `gofmt -l cmd/wasm` empty, `go test ./...` pass. Timing sources: `time.Now()` inside Go js/wasm for copy-in/copy-out/total, `performance.now()` inside the JS fake runner for compute. Each scenario runs in its own Node process; all measurements are Node-only (no browser evidence).

### Integrity (`memory-integrity`)

Deterministic xorshift-filled float32 tensors round-tripped through the typed-array path (Go allocates a JS `Uint8Array`, `js.CopyBytesToJS`, fake runner doubles into a fresh `Float32Array`, Go `js.CopyBytesToGo` back) and verified byte-for-byte. All four sizes PASS: 1 KiB, 1 MiB, 16 MiB, 64 MiB (256 to 16,777,216 elements). The element-wise path (Task 2 `awaitRunner`, `js.ValueOf` of `[]interface{}` and per-element `Index(i).Float()` reads) is also byte-for-byte correct for 1 KiB and 1 MiB. Raw single-run totals: 1 KiB 3.19 ms, 1 MiB 25.81 ms, 16 MiB 268.11 ms, 64 MiB 1116.39 ms (includes conversion and verification). 16/64 MiB element-wise was skipped, not measured: 4M/16M individual js.Value conversions are prohibitively slow and risk wedging the 60 s harness timeout.

### Benchmark (`memory-benchmark`)

Fixed parameters: warm-up discarded before each sample set; 1 KiB 10 warmup/100 samples, 1 MiB 5/50, 16 MiB 3/20, 64 MiB 2/15; call-overhead phase 10 warmup/100 samples on a 4-byte tensor; element-wise 1 KiB 5/50, 1 MiB 2/20. Statistic: median of recorded samples (min/max/mean/stddev also in the JSON report). Fake compute is a deterministic doubling loop. Raw medians, one run:

| size   | copy-in (Go→JS) | compute (JS) | copy-out (JS→Go) | go convert+verify | total      | boundary ms/MiB | element-wise total     |
| ------ | --------------- | ------------ | ---------------- | ----------------- | ---------- | --------------- | ---------------------- |
| 1 KiB  | 0.005 ms        | 0.001 ms     | 0.001 ms         | 0.002 ms          | 0.046 ms   | 5.24            | 0.072 ms (73.3 ms/MiB) |
| 1 MiB  | 0.064 ms        | 0.217 ms     | 0.020 ms         | 1.044 ms          | 14.01 ms   | 0.084           | 39.47 ms (39.5 ms/MiB) |
| 16 MiB | 0.616 ms        | 3.290 ms     | 0.435 ms         | 16.304 ms         | 270.64 ms  | 0.066           | not measured           |
| 64 MiB | 2.646 ms        | 13.255 ms    | 1.648 ms         | 64.085 ms         | 1008.40 ms | 0.067           | not measured           |

Fixed call overhead (promise + callback machinery + 4-byte copies): median 0.047 ms (min 0.019, max 7.513, n=100).

Honest interpretation, no threshold derived: the typed-array boundary copy itself is cheap (~0.07 ms/MiB combined copy-in+copy-out at 16-64 MiB); the fake compute dominates the phases; and total exceeds the sum of the measured phases by roughly 13-16 ms/MiB at large sizes (12.7 ms/MiB at 1 MiB, 15.6 at 16 MiB, 14.5 at 64 MiB), attributable to untimed allocations (the source byte buffer, the doubled reference tensor) and Go GC activity during the loop, each round trip allocating about four tensor-sized buffers. Total is reported as measured; the unattributed remainder is not claimed as copy cost. Element-wise conversion is ~2 orders of magnitude slower per MiB than the typed-array path (39.5 vs 0.084 ms/MiB at 1 MiB). All figures are Node-only; no browser behavior is inferred.

### Repeated calls and memory behavior (`memory-repeat-growth`)

25 repeated 64 MiB float32 round trips, each verified byte-for-byte (25/25 OK, 0 failures). WebAssembly.Memory buffer (read via `instance.exports.mem.buffer.byteLength` in the runner) and Go `runtime.MemStats` at checkpoints:

- call 1: wasm 276,824,064 bytes; heapAlloc 268,461,912; heapSys 272,433,152
- call 5 / 15 / 25: identical (wasm 276,824,064; heapAlloc 268,461,928; flat)
- start of scenario (before first tensor): wasm 75,497,472 bytes
- after `runtime.GC()` twice: heapAlloc drops to 26,368 bytes, but wasm memory stays at 276,824,064 (`wasmShrank: false`)

Observation: Go's wasm memory grows once for the working set (75 MiB → 264 MiB) and never shrinks afterward, even with an empty Go heap after GC. Go heap counters return to baseline after GC, so no Go-side leak is observed across 25 large calls; the wasm memory floor is set by the largest prior working set. This is a short run; no claim of bounded growth beyond 25 calls is made.

### Retained references (`memory-repeat-retain`)

50 repeated 16 MiB round trips where the JS fake runner retains every returned Float32Array in a global array (`retainedInJS: 50`). Go/WASM memory stays flat: wasm 75,497,472 bytes at calls 1/10/25/50 (one initial growth from 25,165,824), Go heapAlloc flat at 67,135,144 (the source tensor stays alive in the scenario), post-GC heapAlloc 26,048. Node process RSS grew to ~1480 MB, consistent with ~800 MB of retained JS arrays plus runtime overhead. Limitation: JS-heap growth is not observable from inside the wasm instance; RSS is process-wide, not per-heap evidence. The finding: JS-side retention of boundary results is invisible to Go instrumentation and must be managed on the JS side.

### Task 5 conclusions (owner-review evidence, not a decision)

Typed-array copies via `js.CopyBytesToJS`/`js.CopyBytesToGo` are byte-for-byte correct at all probe sizes and ~2 orders of magnitude cheaper per MiB than element-wise conversion. Fixed call overhead is tens of microseconds. 25 repeated large calls show no Go-side growth and full verification; Go's wasm memory never shrinks after large tensors within a process lifetime. Largest measured gap to production: these are synthetic tensors and a fake runner on Node; no browser, no real model, no real KTP input, no extrapolation made.

## Task 6 — Browser/Worker smoke test: RUN (2026-12-10)

Re-ran the spike probes in a real browser engine with the Go WASM inside a real
Web Worker (plan Task 6, owner-required before approving approach B). No new
dependency: a static page plus a Node built-ins HTTP server bound to
127.0.0.1; the driving browser is an already-installed Chrome for Testing
headless shell located on disk (override with `SPIKE_BROWSER_BIN`). Nothing
leaves 127.0.0.1; no CDN, model, or real OCR; `dummy-sample-ktp/` unused.

**Environment (recorded from the page):** HeadlessChrome/159.0.8154.6 (Chrome
for Testing headless shell, ms-playwright cache build 1255), macOS/arm64, 10
cores; Go `go1.25.1` spike wasm; `wasm_exec.js` copied from the Go toolchain.
**Command:** `make test-wasm-browser` (unattended; server + browser + result
collection). Three full runs, all 27/27 probes passing. Raw per-probe output:
`dist/spike/browser-results.jsonl` (one JSON line per probe; truncated at the
start of each run by `browser-server.mjs`, so the file always contains exactly
one run; a copy of the canonical run is `dist/spike/browser-results-run2.jsonl`);
browser console (Go stderr, fatal texts) in `dist/spike/browser-console.log`.

Files (all **THROWAWAY**): `packages/js/test/wasm-spike/browser-worker.html`
(static page, runs every probe in a fresh Web Worker, POSTs JSON results),
`browser-worker.mjs` (worker entry: `importScripts("wasm_exec.js")`, installs
the same fake-runner behaviors as `runner.mjs`, loads
`/spike/ktp-spike.wasm`, runs one scenario, reports via `postMessage`),
`browser-server.mjs` (Node built-ins only: static routes with explicit MIME
types, `application/wasm` for the wasm; collects POSTed JSON into
`dist/spike/browser-results.jsonl`; manual mode: `node
packages/js/test/wasm-spike/browser-server.mjs` then open the printed URL),
`browser-run.mjs` (unattended driver: starts the server, launches the
headless shell, waits for the page's `done` report, exits nonzero on any
failure). Make target: `test-wasm-browser`.

Per-probe results (one fresh Web Worker per scenario; same Go probes and fake
runner semantics as the Node harness; status counts PASS /
EXPECTED-FAIL / EXPECTED-FATAL):

| Probe                                       | Result         | Raw outcome (browser)                                                                                                                                                                                                                                                                 |
| ------------------------------------------- | -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `bridge-resolve`                            | PASS           | `output:[2,4,6,8]`, settleAttempts 1, microtaskChecks 1                                                                                                                                                                                                                               |
| `bridge-reject`                             | EXPECTED-FAIL  | `bridge: promise rejected with string reason: fake runner: string rejection`, settleAttempts 1                                                                                                                                                                                        |
| `bridge-sync-throw`                         | EXPECTED-FAIL  | `bridge: recovered JS exception: JavaScript error: fake runner: sync throw`, settleAttempts 0                                                                                                                                                                                         |
| `bridge-concurrent`                         | PASS           | calls 8, settled 8                                                                                                                                                                                                                                                                    |
| `bridge-nested`                             | PASS           | outer `[14,14,14,14]`, nestedCalls 1, nested `[6,6,6,6]`                                                                                                                                                                                                                              |
| `bridge-timeout`                            | PASS           | 5s bounded abandonment, event loop progressed                                                                                                                                                                                                                                         |
| `bridge-callback-release`                   | PASS           | reuseCalls 5; released re-invocation returned normally (silent no-op)                                                                                                                                                                                                                 |
| `lifecycle-cancel-before`                   | PASS           | runner never invoked on pre-cancelled ctx                                                                                                                                                                                                                                             |
| `lifecycle-cancel-pending`                  | PASS           | cancel returned in 2 ms; lateSettles 1, guardAttempts 0                                                                                                                                                                                                                               |
| `lifecycle-race-cancel-resolve` / `-reject` | PASS           | cancel at 50 ms wins vs 200 ms timer; lateSettles 1, guardAttempts 0                                                                                                                                                                                                                  |
| `lifecycle-abort-signal`                    | PASS           | signalSeen 1, abortedObserved 1, cooperative cancellation                                                                                                                                                                                                                             |
| `lifecycle-goroutine-accounting`            | PASS           | spawned 16, exited 16, leaked 0                                                                                                                                                                                                                                                       |
| `safety-wrong-goroutine`                    | PASS           | 8 batches / 16 ops, failures 0, all in 4 ms                                                                                                                                                                                                                                           |
| `safety-reject-error`                       | PASS           | Error reason keeps category + message                                                                                                                                                                                                                                                 |
| `safety-malformed`                          | EXPECTED-FAIL  | same adapter gap as Node: null/string → `undetected-empty`, object → panic (`Value.Int on undefined`)                                                                                                                                                                                 |
| `safety-panic-recovered`                    | PASS           | recover inside callback body; instance alive and serving                                                                                                                                                                                                                              |
| `safety-promise-callback`                   | PASS           | JS→Go→JS nested await works                                                                                                                                                                                                                                                           |
| `memory-integrity`                          | PASS           | byte-for-byte at 1 KiB / 1 MiB / 16 MiB / 64 MiB (typedMs 2.0 / 19.7 / 216.7 / 874.7 ms)                                                                                                                                                                                              |
| `memory-benchmark`                          | PASS           | fixed overhead mean 0.036 ms (n=100; medians 0: ms-resolution timer); boundary copies ~0.100-0.106 ms/MiB at 1-64 MiB; element-wise 36.0-102.2 ms/MiB                                                                                                                                 |
| `memory-repeat-growth`                      | PASS           | 25/25 × 64 MiB verified; wasm 75,497,472 → 276,824,064 bytes, flat after call 1, never shrinks after GC                                                                                                                                                                               |
| `memory-repeat-retain`                      | PASS           | 50 × 16 MiB, 50 retained in JS; wasm/Go flat                                                                                                                                                                                                                                          |
| `bridge-panic` (worker)                     | EXPECTED-FATAL | Go instance exits (`panic: bridge: deliberate probe panic inside settlement callback`, exit code 2 in console); **worker thread stays alive until the parent terminates it**                                                                                                          |
| `safety-deadlock` (worker)                  | EXPECTED-FATAL | `fatal error: all goroutines are asleep - deadlock!` in console, exit code 2; same worker-thread behavior                                                                                                                                                                             |
| `lifecycle-block-terminate`                 | PASS           | worker terminated mid-call; `postMessage` to terminated worker silently dropped (no throw, no error event); page loop lag 0 ms; fresh worker served a clean call                                                                                                                      |
| `safety-deadlock-page-survives`             | PASS           | after the fatal deadlock the page stayed responsive (loop lag 0 ms) and a fresh worker settled a call                                                                                                                                                                                 |
| `main-thread-responsiveness`                | PASS           | 10 s window while the worker ran the full memory-benchmark: 602 rAF frames, max gap 23.2 ms, p95 20.2 ms, max setTimeout drift 5.2 ms (399 samples); bound: max gap ≤ 200 ms, rAF alive, benchmark PASS (status derived from the measured report; a frozen main thread fails the run) |

Browser vs Node differences observed (single browser; nothing extrapolated):

1. **Fatal Go errors do not kill a browser worker thread.** In Node the
   process exits with code 2; in a Web Worker `go.exit` only warns
   (`console.warn("exit code:", 2)`) and `go.run()` resolves. The parent must
   terminate the worker itself. The Go instance is dead either way; the
   "one instance per worker, no resurrection" rule is unchanged, but a
   production adapter cannot rely on worker-thread death as the failure
   signal — it must watch the Go instance (e.g. an exit hook) instead.
2. **Worker termination mid-call behaves like Node `worker_threads`:** the
   page survives, posting to the terminated worker is silently dropped, and a
   fresh worker serves later calls.
3. **Main-thread responsiveness is unaffected by heavy Go work in a worker**
   (max frame gap 23.2 ms during the 64 MiB benchmark; the 19-23 ms gaps match
   the 60 Hz frame budget, and event-loop timer drift stayed ≤ 5.2 ms).
4. **Copy costs differ by path between Node and browser, in opposite
   directions** (browser vs Node, same run sizes): boundary typed-array copies
   are higher in the browser (~0.10 vs ~0.07 ms/MiB) but element-wise
   conversion is lower in the browser (~36.0 vs ~39.5 ms/MiB at 1 MiB). Same
   order of magnitude and same conclusion: typed-array copies, not element-wise.
5. Everything else (settlement semantics, release semantics, cancellation
   races, goroutine accounting, malformed-result gap) matched the Node
   outcomes exactly.

Limitations: one browser, one version, one machine (HeadlessChrome 159,
macOS/arm64); headless shell, not a headed browser; fake runner and synthetic
tensors; timing uses the same `time.Now()`/`performance.now()` clocks with
sub-millisecond medians reported as 0. No claim about any other browser,
browser version, or headed mode.

## Task 7 — ADR-0001 evidence addendum, classification, stop gate (2026-12-10)

The evidence table, per-item PASS/FAIL/INCONCLUSIVE results, production-adapter design rules, recommendation (**B, conditional, pending owner review**), unmeasured revisit criteria (browser behavior, real ONNX runtime latency), and the stop statement are recorded in the addendum to `docs/adr/0001-go-onnx-integration-and-pipeline-ownership.md`. ADR status remains **Proposed** until the owner reviews. This spike did not freeze any `Detector`/`Recognizer` signature or Tensor contract.
Proof run for the stop gate: `node scripts/check-docs.mjs`, `go vet ./...`, `go test ./...`, `make ci` — all exit 0. No commit made by this task; the coordinator commits path-scoped. No production integration code exists; starting it requires owner review of the ADR addendum.
