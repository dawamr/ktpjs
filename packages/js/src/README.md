TypeScript SDK source: `createKtpOCR`, `initialize`, `recognize`, `dispose`, input normalization, WASM loading, worker management, typed error classes. The only public surface consumers use.

Phase 3 layout:

- `createKtpOCR.ts`: public constructor; `new KtpOcrImpl(options).initialize()`.
- `ktpOcrImpl.ts`: the one `KtpOcr` implementation (ESM module Web Worker, pending-promise map, exactly-once settlement, `AbortSignal` -> `cancel` message with abandon semantics, `dispose()` terminates and rejects pending; init-settled abort listeners are removed so a post-ready abort cannot kill the worker; a worker crash terminates the worker and makes the instance unusable).
- `worker.ts`: ESM module worker entry; dynamic `import(wasm_exec.js)` (module workers have no `importScripts`; executed before the integrity check and outside its scope), integrity-checked WASM fetch (`redirect: 'error'`), runner selection (`models` option present -> ONNX Runtime Web; absent -> legacy fake), serves the protocol; concurrent second `init` is ignored.
- `runnerSelection.ts`: runner selection and charset handling. With `models`, the rec ONNX `character` metadata is extracted (`onnxMetadata.ts`), the final space label is appended when missing, and `len(labels) + 1 === recOutputDim` is enforced fail-closed (`KtpModelLoadError` -> worker init `MODEL_LOAD`); without `models`, the legacy fake runner (synthetic echo, all fields missing) is used.
- `protocol.ts`: typed worker messages plus runtime guards.
- `normalizeInput.ts`: File/Blob/ImageBitmap/HTMLCanvasElement -> ImageData (zero-size, SVG by MIME/extension/content sniff, context-less and tainted canvases rejected; created ImageBitmaps are closed after use). Camera-sized inputs are downscaled in the browser before transfer: the long side is clamped to `WORKING_MAX_LONG_SIDE` (2048 px, aspect ratio preserved, deterministic integer rounding), which comfortably covers the detector's short-side 736 requirement while keeping the RGBA buffer ~33 MB instead of ~48 MB for a 12 MP photo. Blobs are decoded with `imageOrientation: 'from-image'` so EXIF-rotated phone JPEGs are not sideways. Hard DoS caps (`HARD_MAX_PIXELS` 64 MP, `HARD_MAX_SIDE` 16384 px per side, matching Go `image.MaxDimension`) still reject with `KtpUnsupportedInputError`. Coordinates never change: the SDK reports no geometry, and the Go detector maps boxes to the frame it receives.
- `wasmLoader.ts`: fetch (`redirect: 'error'`) + optional WebCrypto SHA-256 (`strict` fail-closed; strict without a hash is an init error; `off` skips).
- `types.ts`: options/result contract; `errors.ts`: error hierarchy.

Build (`pnpm --filter ktp-go run build`)
: `tsc -p tsconfig.build.json` emits declarations, then esbuild bundles `dist/worker.js` and `dist/index.js` as self-contained ESM (platform browser), so `new Worker(new URL('./worker.js', import.meta.url), { type: 'module' })` resolves to a loadable module worker and native-ESM consumers need no bundler config. The worker is ESM (not a classic IIFE) because the ORT wasm glue is loaded with a dynamic `import()`, which classic workers do not support; ORT assets are self-hosted from `${wasmPath}ort/` (default `ort-wasm-simd-threaded.jsep.{mjs,wasm}`).

Status and evidence boundary: the SDK runs the real inference path when the
`models` option is present (ORT Web 1.26.0, single-threaded WASM EP,
charset from the verified rec ONNX metadata) and falls back to the legacy
fake runner (synthetic echo, all fields missing) only for legacy tests
without `models`; that fake shim is throwaway and must be removed before
promotion. Worker mode is the only mode. Evidence is Node plus
headless-Chrome Worker only; Safari/Firefox untested (see
`../test/browser/README.md`). No accuracy claim: synthetic evidence only;
real KTP accuracy unmeasured.

Phase 4 spike status: the ORT path is wired (`models` option ->
`createOrtRunner`, charset extracted from the rec ONNX metadata and
validated against the model's output class count, real Go pipeline: DB
postprocess, crop/resize, CTC decode). ORT Web 1.26 has no public custom
model metadata API, so the charset is parsed from the verified ONNX bytes
themselves (`onnxMetadata.ts`).
