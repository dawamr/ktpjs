# ADR-0001: Go↔ONNX Runtime Web integration and pipeline ownership

## Status

Proposed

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
