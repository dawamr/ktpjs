# ADR-0001: Go↔ONNX Runtime Web integration and pipeline ownership

## Status

Accepted (2026-12-10)

## Context

The engine needs neural inference (detection, recognition) inside the browser.
ONNX Runtime Web is the inference runtime; the core is written in Go and
compiled to WASM (`GOOS=js GOARCH=wasm`). Someone must own the pipeline
orchestration: preprocess → detect → recognize → parse → validate. Three
options were considered (spec §4):

- **B (chosen):** Go owns the pipeline. Inference sits behind Go
  `Detector`/`Recognizer` interfaces; a thin browser adapter in `cmd/wasm`
  implements them by calling a JS-provided runner backed by ONNX Runtime Web.
- **A (fallback):** JS orchestrates; Go is a stateless function library
  (preprocess/postprocess/parse) called across the WASM boundary.
- **C (rejected):** TS does image work and pipeline; Go parses text only.

B keeps pipeline logic in one language, natively testable via `cmd/native`,
and native builds run end-to-end. The cost: Go-WASM must await JS Promises,
which means an async bridge between `syscall/js` callbacks and Go goroutines.
That bridge is the main risk and is spiked first in Phase 3 before any
integration code is written. The exact `Detector`/`Recognizer` signatures,
tensor type and batching are contracts only; they are not frozen until the
spike and a first benchmark. `Tensor{Shape []int; Data []float32}` is an
unstable placeholder until then.

## Decision

Choose **B**. Go owns the pipeline; inference is behind the
`Detector`/`Recognizer` interfaces; `cmd/wasm` is the only package importing
`syscall/js` and exposes one Promise-returning entry point to JS.

Before B is confirmed, run the Phase 3 **async-bridge spike** covering every
item on this checklist:

1. **Goroutine lifecycle:** goroutines started per call are bounded, tracked
   and exit when the call completes or the context is cancelled.
2. **Promise resolve/reject:** the Go side can both resolve and reject the
   JS Promise it returns, exactly once, with the right value or error.
3. **Callbacks:** JS→Go callbacks (the inference runner) work under load,
   including re-entrant calls and errors propagated back to Go.
4. **Worker termination:** terminating the Web Worker mid-call leaves no
   hanging goroutine or leaked WASM memory; a later call fails cleanly.
5. **Deadlocks:** no interleaving of the event loop and blocked goroutines
   deadlocks, including nested awaits and concurrent calls.

Spike outcome is recorded as an addendum to this ADR (B confirmed, or A
invoked per the fallback rule below).

**Fallback rule (A):** if the spike shows a deadlock/leak that is not
resolvable, or the boundary overhead or adapter complexity is unacceptably
high (see Revisit criteria), the project falls back to A. Under fallback A,
**domain contracts and inference interfaces do not change**: `pkg/ktp`
result types, the `Detector`/`Recognizer` interface shapes and the TS
`KtpResult` contract stay exactly as they are; only `internal/pipeline`
shrinks and orchestration moves to TypeScript.

## Alternatives

- **A (fallback, documented):** JS owns orchestration; Go is a stateless
  function library. Simplest bridge, but pipeline order lives in TS, the
  native build cannot run end-to-end, and every stage crossing adds boundary
  overhead.
- **C (rejected):** TS does image work and pipeline; Go parses text only.
  Smallest WASM, but abandons the Go core, the native target, and duplicates
  parsing logic in two languages.

## Consequences

- Pipeline logic is testable natively with fake runtimes (`cmd/native`).
- `syscall/js` stays confined to `cmd/wasm` behind the `js && wasm` build
  tag; native code never imports it.
- The async bridge must exist and be solid before any OCR integration work.
- If A is invoked later, the domain contracts survive unchanged by design.

## Unresolved risks

- The Go↔JS async bridge is the least-proven part of the design; a
  fundamental deadlock or leak there forces fallback A.
- Boundary overhead (tensor conversion, memory copies) may be larger than
  expected; the no-premature-optimization rule (spec §5) forbids copying
  optimisations until benchmarks show a cost.
- ORT Web execution-provider behaviour (WASM-SIMD/threads need cross-origin
  isolation) may constrain the adapter design.

## Revisit criteria

- Spike shows a deadlock or goroutine/memory leak that is not resolvable:
  fallback A is invoked immediately.
- Boundary overhead exceeds `TBD after first benchmark` (metric: adapter
  share of end-to-end `recognize()` latency, measured in Phase 4) of
  end-to-end latency: re-evaluate B vs A.
- Adapter complexity exceeds JS orchestration (metric: adapter code size and
  defect count vs a JS-orchestrated equivalent, judged at the Phase 3
  stop-and-review gate): re-evaluate B vs A.
## Phase 3 async-bridge spike addendum (2026-12-10, Accepted by the project owner, 2026-12-10: approach B approved; A stays the documented fallback.)

Evidence from the Phase 3 async-bridge spike (plan
`docs/superpowers/plans/2026-12-10-phase3-bridge-spike.md`, Tasks 1–6; full
raw numbers and scenario outputs in `cmd/wasm/spike/README.md`). Node
evidence: Go `go1.25.1 darwin/arm64`, Node `v26.13.0`, macOS/arm64, via
`make test-wasm-spike` (checked-in Go toolchain `wasm_exec.js`). Browser
evidence (Task 6): HeadlessChrome/159.0.8154.6 (Chrome for Testing headless
shell), macOS/arm64, same spike wasm in a real Web Worker, unattended via
`make test-wasm-browser` (static page + Node built-ins server on
127.0.0.1); 27/27 probes passed across three runs. No evidence is
generalized beyond these environments.

Owner decision (2026-12-10): approach B is approved for Phase 3
integration; fallback A remains documented.

Evidence boundary (owner-set, verbatim): Node plus HeadlessChrome Worker
only; Safari/Firefox untested. The revisit criteria below (broader browser
matrix, real ONNX Runtime Web latency) remain unmeasured and stay listed.

### Evidence table

| Spike item                                         | Result                                    | Evidence (probe, README section)                                                                                                                                 | Notes / limitation                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| -------------------------------------------------- | ----------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Goroutine lifecycle                                | PASS                                      | `lifecycle-goroutine-accounting` (README Task 3)                                                                                                                 | 16 tracked goroutines spawned, 16 exited, `leaked:0` across 8 normal + 8 pre-cancelled calls. `runtime.NumGoroutine` drift (+1) attributed to wasm runtime goroutines, not calls; leak accounting counts only explicitly tracked goroutines.                                                                                                                                                                                                                                                                                                                                           |
| Promise resolve                                    | PASS                                      | `bridge-resolve` (README Task 2)                                                                                                                                 | Settled exactly once, value intact, no second settlement after a microtask turn.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| Promise reject                                     | PASS                                      | `bridge-reject` (non-Error, string reason), `safety-reject-error` (Error reason) (README Tasks 2, 4)                                                             | Both Error and non-Error rejections settle exactly once with category and message preserved.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| Callbacks and `js.Func` release                    | PASS (with caveat)                        | `bridge-callback-release`, `bridge-nested` (README Task 2)                                                                                                       | 5× reuse, release, and re-invocation after release is a silent no-op (stderr warning, no JS exception, Go body never re-runs). Release means "stop calling", not "revoke"; use-after-release is undetectable by exception.                                                                                                                                                                                                                                                                                                                                                             |
| Cancellation and AbortSignal                       | PASS (signalling only)                    | `lifecycle-cancel-before`, `lifecycle-cancel-pending`, `lifecycle-race-cancel-resolve`, `lifecycle-race-cancel-reject`, `lifecycle-abort-signal` (README Task 3) | `ctx.Done()` returns promptly (~3 ms measured) with callbacks released; unabortable JS Promises stay pending and their late settle is not observed by Go. Cooperative AbortSignal cancellation works end to end (runner saw the signal, aborted, settled), but the ctx.Done path can win the race and release callbacks before cooperative settlement lands. Cancellation abandons, never interrupts, non-cooperative runners.                                                                                                                                                         |
| Worker termination                                 | PASS (Node + browser)                     | `lifecycle-worker-terminate` (Node `worker_threads`; README Task 3), `lifecycle-block-terminate` (browser Web Worker; README Task 6)                             | Worker terminated mid-call: parent survives, a fresh worker serves a clean later call. `postMessage` to a terminated worker is silently dropped (no throw, no error event) in both environments. No resurrection path; reclamation observable only from the parent. Browser difference: a fatal Go error does **not** kill the worker thread (`go.exit` only warns, `go.run()` resolves); the parent must terminate it.                                                                                                                                                                |
| Deadlock                                           | PASS (hazard reproduced and contained)    | `safety-deadlock` (README Task 4), `safety-deadlock-page-survives` (browser; README Task 6)                                                                      | Blocking inside a `js.FuncOf` callback on a channel only the event loop can close is a fatal, runtime-detected deadlock (`fatal error: all goroutines are asleep - deadlock!`, exit 2), contained to one Node process by per-scenario isolation and the parent timeout, and reproduced inside a browser Web Worker with the page surviving. The bridge pattern (spawn a goroutine, callback returns immediately) avoids it: no deadlock observed in resolve, reject, nested await, concurrency (8), or timeout scenarios.                                                              |
| Error and panic propagation                        | PASS (with fatal-unrecovered finding)     | `bridge-sync-throw`, `bridge-panic`, `safety-panic-recovered` (README Tasks 2, 4)                                                                                | Synchronous JS exceptions surface as recovered Go errors; panics inside a settlement callback terminate the Go instance unless a `recover` sits inside that callback body (`safety-panic-recovered` shows containment keeps the instance alive and serving).                                                                                                                                                                                                                                                                                                                           |
| Malformed results                                  | FAIL                                      | `safety-malformed` (README Task 4)                                                                                                                               | `resolve(null)` / `resolve("text")` silently resolve to empty output; `resolve({not:"an array"})` panics (`syscall/js: call of Value.Int on undefined`). The spike bridge does not validate resolved shape; the production adapter must.                                                                                                                                                                                                                                                                                                                                               |
| Wrong-goroutine / re-entrancy                      | PASS (observation)                        | `safety-wrong-goroutine`, `safety-promise-callback` (README Task 4)                                                                                              | 8 goroutines concurrently performed pure `js.Value` operations and full bridge calls while the main goroutine also called the bridge; all 16 operations succeeded (`failures:0`); the JS→Go→JS nested-await direction (Go `js.FuncOf` returning a Promise settled from another goroutine) works. On `GOOS=js` all goroutines share one thread, so "wrong goroutine" access is safe in practice; the probe records this as an observation, not a guarantee for multi-threaded runtimes.                                                                                                 |
| Event-loop progress during a blocking Promise wait | PASS                                      | `bridge-timeout` (README Task 2)                                                                                                                                 | Never-settling Promise abandoned after the 5s bounded timeout (`call abandoned after timeout (JS promise left pending)`); event loop still progresses afterwards (microtask ran, `microtaskChecks:1`).                                                                                                                                                                                                                                                                                                                                                                                 |
| Memory and copy cost                               | PASS (measured, Node-only)                | `memory-integrity`, `memory-benchmark`, `memory-repeat-growth`, `memory-repeat-retain` (README Task 5)                                                           | Typed-array copies byte-for-byte correct at 1 KiB–64 MiB; fixed call overhead median 0.047 ms; boundary copies ~0.066–0.084 ms/MiB (1–64 MiB; 0.066–0.067 at 16–64 MiB); element-wise conversion ~39.5 ms/MiB at 1 MiB (~2 orders slower). 25 repeated 64 MiB calls: no Go-side growth; wasm memory grows once for the working set and never shrinks afterward. 50 retained 16 MiB results: Go/WASM flat; JS-side retention invisible to Go instrumentation. All figures synthetic tensors + fake runner on Node; no browser, model, or real-input extrapolation.                      |
| Browser / Web Worker behavior                      | PASS (HeadlessChrome 159, single browser) | README Task 6 (`make test-wasm-browser`; `dist/spike/browser-results.jsonl`, `dist/spike/browser-console.log`)                                                   | All bridge/lifecycle/safety/memory probes re-run in a real Web Worker: 27/27 across three runs, outcomes matching Node. Fatal Go errors (panic, deadlock) reproduce in-browser (`fatal error: all goroutines are asleep - deadlock!`) but leave the worker thread alive until the parent terminates it (browser-only behavior). Main thread stayed responsive while a worker ran the 64 MiB benchmark (max frame gap 23.2 ms, timer drift ≤ 5.2 ms). Boundary copies ~0.10 ms/MiB, same order as Node. One browser, one version, one machine; nothing generalized to a browser matrix. |

### Design rules the production adapter must follow

Implied directly by the findings above:

1. **Never block inside a `js.FuncOf` callback.** A callback that waits on
   the event loop deadlocks fatally. Spawn a goroutine and return (the
   `bridge-nested` pattern).
2. **Recover panics inside every callback body.** An unrecovered panic
   terminates the Go instance; containment works only with a `defer`
   `recover` inside the same callback.
3. **Validate the resolved result shape before conversion.** Map every
   non-tensor resolution (null, wrong type, missing fields) to a controlled
   error; otherwise malformed results silently resolve empty or panic.
4. **Bulk typed-array copies, not element-wise.** Use
   `js.CopyBytesToJS`/`js.CopyBytesToGo` (~0.07 ms/MiB); element-wise
   `js.Value` conversion is ~2 orders of magnitude slower per MiB.
5. **Release every `js.Func` on every terminal path** (success, rejection,
   cancellation, panic, teardown). Treat release as "stop calling":
   use-after-release is a silent no-op, not an error.
6. **Cancellation abandons, not interrupts.** Non-cooperative JS runners
   are left pending with a bounded timeout; only runners that observe the
   AbortSignal settle early. Never claim cancellation stops JS work.
7. **One WASM instance per worker; no resurrection.** After worker
   termination, later calls require a fresh worker/instance; posting to a
   terminated worker is silently dropped. In a browser, a fatal Go error does
   not kill the worker thread (`go.exit` only warns and `go.run()` resolves),
   so the host must terminate the worker or watch the Go instance's exit
   explicitly.

### Recommendation

**B (Go owns the pipeline) is recommended, and accepted by the project
owner on 2026-12-10.** Reasons: Promise resolve and reject settle reliably and exactly
once; callbacks and `js.Func` release behave predictably across success,
rejection, cancellation, and teardown; goroutine accounting shows no
tracked-goroutine leak; cancellation is prompt and safe (signalling only);
worker termination is clean on Node and in a real browser Web Worker; the
deadlock and panic hazards are reproduced in both environments and
understood, and avoidable by the design rules above; and the
measured bridge overhead is small (fixed call overhead median 0.047 ms Node /
0.036 ms mean browser; boundary copies ~0.07-0.10 ms/MiB) relative to the
fake compute. The one FAIL
(malformed-result validation) is an adapter gap with a known, mechanical
fix (rule 3), not a bridge limitation.

Revisit criteria still **unmeasured**:

- **Broader browser matrix:** one browser was verified (HeadlessChrome
  159.0.8154.6, macOS/arm64, headless). Other browsers, versions and headed
  mode remain unmeasured; nothing is extrapolated to them.
- **Real ONNX Runtime Web latency:** the spike used a fake runner and
  synthetic tensors. The boundary-overhead revisit criterion ("adapter
  share of end-to-end `recognize()` latency, TBD after first benchmark")
  stays TBD until the Phase 4 first benchmark.
- **Adapter complexity comparison** (code size/defect count vs a
  JS-orchestrated equivalent) is judged at the Phase 3 stop-and-review
  gate, not by this spike.

### Code classification (spike inventory)

All spike code is **THROWAWAY** (full inventory in
`cmd/wasm/spike/README.md`): `cmd/wasm/spike/*` Go probes, harness and
tests; `packages/js/test/wasm-spike/*` Node runner, contract tests and the
Task 6 browser page/worker/server/driver; `dist/spike/*` generated artifacts
(ignored, never committed; includes `browser-results.jsonl`,
`browser-console.log`). No production code was touched; `syscall/js` stays
confined to `cmd/wasm` behind `js && wasm`, and native `go test ./...` is
unaffected.

**Worth keeping when Phase 3 integration starts** (as a design blueprint,
not code): the promise-bridge pattern (buffered channel + exactly one
settlement callback pair + deferred `Release` on every terminal path +
bounded timeout + `recover` inside callbacks + pre-conversion shape
validation), and the Task 5 measured baselines as the reference point for
the first real benchmark. The spike source itself should be rewritten as a
production adapter, not copied.

### Stop statement

This addendum records spike evidence only. The owner accepted approach B on
2026-12-10; fallback A stays documented. No contract is frozen:
`Detector`/`Recognizer`/`Tensor` remain unstable pending the Phase 4 first
benchmark. The spike code is
throwaway; the coordinator commits path-scoped.
