# Architecture

Layers and boundaries of the KTP OCR engine, per design spec §4–§5.

```
 App ──► ktp-go (TS SDK) ──► Worker ──► Go WASM core
                                │                        │              │ calls interfaces
                                │                        │              ▼
                                │                        └──► adapter ──► ONNX Runtime Web (Phase 4)
                                └── assets: ktp-go-models ──► npx ktp-go assets ──► public/ktp-go/
```

## Layers

- **Go core** (`pkg/ktp` public types, `internal/*` logic). Packages:
  `image` (decode/normalize/resize/tensor conversion), `detection` (DB
  detection postprocessing: box extraction, crop/resize), `recognition`
  (CTC decode), `layout` (row reconstruction: rows, label/value split,
  continuations; pure geometry, no OCR), `parser` (text to KTP fields),
  `validation` (NIK structure, dates, region codes, conservative numeric
  repair), `pipeline` (orchestration). **Phase 4 spike status:**
  `image`, `detection`, `recognition`, `layout`, `parser`, `validation` and
  pipeline orchestration (`internal/pipeline`) are implemented; the pipeline
  runs over the `Detector`/`Recognizer` interfaces with the real Go stages
  (DB postprocess + crop/resize, CTC decode). The `stubDecoder` is gone.
  `detection.DBDetector` normalizes, calls the neural det forward, runs
  `Boxes`, and crops/resizes for recognition; `recognition.CTCDecoder`
  decodes recognizer output. KTP alignment (rectification) and rotated
  boxes remain unimplemented. Multi-line alamat joining is implemented in
  `layout.AttachContinuations` on the layout path. The pipeline depends
  only on:

  ```go
  type Detector interface   { Detect(ctx context.Context, in Tensor) (Tensor, []parser.Box, error) }
  type Recognizer interface { Recognize(ctx context.Context, in Tensor) (Tensor, error) }
  ```

  With `Pipeline.Layout` on (real runs), decoded lines go through
  `internal/layout` row reconstruction and `parser.ParseRows`, then
  `validation.RepairNumericFields` and the NIK consistency check; with
  `Layout` off the exact Phase 4 legacy path (`parser.ParseLines`) runs.

  Exact signatures, tensor shape and batching are Phase 1 contracts and may
  change before implementation exists (ADR-0001). The Phase 3 async-bridge
  spike (2026-12-10) confirmed the current shapes are implementable across
  the Go↔JS bridge (Node-only evidence; ADR-0001 addendum); they stay
  unfrozen pending owner review and the first benchmark. Pre/post
  processing stays in Go; only the neural forward pass crosses the boundary.
- **Browser/WASM adapter** (`cmd/wasm`, build tag `js && wasm`): the only
  place `syscall/js` appears. Implemented in Phase 3, wired to the real
  pipeline in Phase 4: `__ktpInit` / `__ktpRecognize` Promise API over the
  promise bridge (`bridge.go`) and a `jsDetector`/`jsRecognizer` adapter
  (`adapter.go`) implementing the interfaces over a JS-provided runner,
  following the seven ADR-0001 addendum design rules. The pipeline is built
  from `detection.DBDetector`, `jsRecognizer`, and
  `recognition.CTCDecoder`; only the neural forward passes cross into JS.
  The legacy fake runner (no models, synthetic echo, all fields missing)
  remains as an explicit legacy-test shim selected only when `models` is
  absent; it is throwaway and must be removed before promotion. Never
  imported by native code.
- **Native build** (`cmd/native`, optional): runs the pipeline with fake or
  future real runtimes; used for tests and fixtures.
- **TS SDK** (`packages/js`, `ktp-go`): implemented in Phase 3
  and wired to real inference in Phase 4: `createKtpOCR`, `initialize`,
  `recognize`, `dispose`; input normalization (File/Blob/ImageBitmap/
  HTMLCanvasElement), optional SHA-256 integrity check, ES-module-Web-Worker
  management, typed errors. Worker mode only (`worker: false` rejects).
  Two call shapes: explicit options (0.1.x, byte-for-byte unchanged:
  `modelPath`/`models`/`wasmPath`/`wasmIntegrity`/`integrity`) and
  zero-config, which resolves defaults from the installed `ktp-go-models`
  manifest (`base: '/ktp-go/'`, strict integrity with the pinned WASM
  SHA-256, det/rec models from the manifest; `base` override only in this
  shape, `base` + `models`/`modelPath` is rejected). With `models` present
  the worker selects the ORT runner (`createOrtRunner`, single-threaded WASM
  EP) and extracts the rec charset from the verified ONNX metadata; without
  `models` it falls back to the explicit legacy fake shim for old tests.
  Does not expose Go or ORT objects.
- **Model package** (`packages/models`, `ktp-go-models`): an
  `optionalDependency` of `ktp-go`. Owns the generated manifest
  (`MODELS_MANIFEST`, `DEFAULT_BASE = '/ktp-go/'`), the PP-OCRv6 det/rec
  weights, and the ORT Web assets; weights are fetched and SHA-256-verified
  at `prepack` and never enter Git. The CLI `ktp-go assets [dir]` (default
  `public/ktp-go`) copies the WASM pair from `ktp-go` and the models, ORT
  assets, and manifest from `ktp-go-models` into the web-servable directory,
  idempotently (SHA-256 compare, skip on match). The zero-config path fails
  with an actionable error when the package is absent and no explicit models
  were given. Publish is license-locked (`docs/OPEN-DECISIONS.md`, decision 3).
- **Inference runtime** (ONNX Runtime Web 1.26.0): initialized inside the
  worker, wrapped as a small TS `InferenceRunner`; replaceable without
  touching Go domain code. Spike baseline: WASM EP, `numThreads = 1`, no
  COOP/COEP, no WebGPU. Evidence: Node + HeadlessChrome only;
  Safari/Firefox and threaded ORT untested.
- **Inference runtime** (ONNX Runtime Web): initialized inside the worker,
  wrapped as a small TS `InferenceRunner`; replaceable without touching Go
  domain code.

## Two-package asset flow

`ktp-go` (code, WASM core, worker, CLI) and `ktp-go-models` (weights, ORT
assets, manifest) ship separately; `ktp-go-models` is an `optionalDependency`
of `ktp-go`, so `npm i ktp-go --omit=optional` is the supported no-model path.
The CLI copies both packages' runtime assets into the app's public directory
(default `public/ktp-go`); all runtime fetches then stay same-origin under
`base` (default `/ktp-go/`) with `redirect: 'error'` and SHA-256 verification.
Asset-loading failures (404, non-OK, HTML body) name the URL and suggest
`npx ktp-go assets` and checking `base`. The model package is never published
until the weights license is signed off (see `docs/OPEN-DECISIONS.md`,
decision 3, and the `MODELS_PUBLISH_APPROVED` lock in
`.github/workflows/release.yml`).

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
