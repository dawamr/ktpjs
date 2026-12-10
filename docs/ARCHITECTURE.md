# Architecture

Layers and boundaries of the KTP OCR engine, per design spec §4–§5.

```
 App ──► @internal/ktp-ocr (TS SDK) ──► Worker (optional) ──► Go WASM core
                                                     │              │ calls interfaces
                                                     │              ▼
                                                     └──► adapter ──► ONNX Runtime Web
```

## Layers

- **Go core** (`pkg/ktp` public types, `internal/*` logic). Packages:
  `image` (decode/normalize/resize/tensor conversion), `detection` (document
  detection, alignment, text-box postprocessing), `recognition` (CTC decode),
  `parser` (text to KTP fields), `validation` (NIK structure, dates, region
  codes), `pipeline` (orchestration). **Phase 2 status:** `image`, `parser`
  and `validation` are implemented as Go-native primitives/tests; `detection`,
  `recognition` and pipeline orchestration remain unimplemented; the parser
  consumes already-recognized text lines, not images. The pipeline depends
  only on:

  ```go
  type Detector interface   { Detect(ctx context.Context, in Tensor) (Tensor, error) }
  type Recognizer interface { Recognize(ctx context.Context, in Tensor) (Tensor, error) }
  ```

  Exact signatures, tensor shape and batching are Phase 1 contracts and may
  change before implementation exists (ADR-0001). The Phase 3 async-bridge
  spike (2026-12-10) confirmed the current shapes are implementable across
  the Go↔JS bridge (Node-only evidence; ADR-0001 addendum); they stay
  unfrozen pending owner review and the first benchmark. Pre/post
  processing stays in Go; only the neural forward pass crosses the boundary.
- **Browser/WASM adapter** (`cmd/wasm`, build tag `js && wasm`): the only
  place `syscall/js` appears. One Promise-returning entry point to JS;
  implements `Detector`/`Recognizer` by calling a JS-provided runner. Never
  imported by native code.
- **Native build** (`cmd/native`, optional): runs the pipeline with fake or
  future real runtimes; used for tests and fixtures.
- **TS SDK** (`packages/js`, `@internal/ktp-ocr`): `createKtpOCR`,
  `initialize`, `recognize`, `dispose`; input normalization
  (File/Blob/ImageBitmap/HTMLCanvasElement), WASM + ONNX init, worker
  management, model config, typed errors. Does not expose Go or ORT objects.
- **Inference runtime** (ONNX Runtime Web): initialized inside the worker,
  wrapped as a small TS `InferenceRunner`; replaceable without touching Go
  domain code.

## Pipeline ownership: approach B with fallback A

**B (accepted, 2026-12-10):** Go owns the pipeline; inference sits behind the Go
`Detector`/`Recognizer` interfaces; a thin browser adapter implements them
via ONNX Runtime Web. Pipeline logic in one language, natively testable,
native build works end to end, runtime swappable. Cost: Go-WASM must await
JS Promises. The owner approved approach B for Phase 3 integration on
2026-12-10 (ADR-0001 addendum accepted).

**A (documented fallback):** JS orchestrates; Go is a stateless function
library (preprocess/postprocess/parse). Used if the Phase 3 async-bridge
spike fails or is unacceptably complex. Domain contracts and inference
interfaces do not change under the fallback.

**C (rejected):** TS does image work and pipeline, Go parses text only.
Abandons the Go core and the native target, duplicates logic.

## No premature optimization

No memory-copy optimization (typed-array layout, shared buffers, zero-copy)
until the interfaces exist and benchmarks show a cost. Measure first, then
set budgets (ADR-0002, once written).

## Decisions

Architectural decisions are recorded as ADRs in `docs/adr/` (written in
Task 9; the directory carries a README until then).
