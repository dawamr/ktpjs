TypeScript SDK source: `createKtpOCR`, `initialize`, `recognize`, `dispose`, input normalization, WASM loading, worker management, typed error classes. The only public surface consumers use.

Phase 3 layout:

- `createKtpOCR.ts`: public constructor; `new KtpOcrImpl(options).initialize()`.
- `ktpOcrImpl.ts`: the one `KtpOcr` implementation (classic Web Worker, pending-promise map, exactly-once settlement, `AbortSignal` -> `cancel` message with abandon semantics, `dispose()` terminates and rejects pending; init-settled abort listeners are removed so a post-ready abort cannot kill the worker; a worker crash terminates the worker and makes the instance unusable).
- `worker.ts`: classic worker entry; `importScripts(wasm_exec.js)` (executed before the integrity check and outside its scope), integrity-checked WASM fetch (`redirect: 'error'`), `__ktpInit` with the Phase 3 fake runner, serves the protocol; concurrent second `init` is ignored.
- `protocol.ts`: typed worker messages plus runtime guards.
- `normalizeInput.ts`: File/Blob/ImageBitmap/HTMLCanvasElement -> ImageData (zero-size, >12 Mpixel (`MAX_IMAGE_PIXELS`), SVG by MIME/extension/content sniff, context-less and tainted canvases rejected; created ImageBitmaps are closed after use).
- `wasmLoader.ts`: fetch (`redirect: 'error'`) + optional WebCrypto SHA-256 (`strict` fail-closed; strict without a hash is an init error; `off` skips).
- `types.ts`: options/result contract; `errors.ts`: error hierarchy.

Build (`pnpm --filter @internal/ktp-ocr run build`)
Phase 4 spike status: `ortRunner.ts` + `modelLoader.ts` exist and are unit
tested (mocked ORT/fetch), but `worker.ts` still uses the Phase 3 fake runner;
the ORT wiring lands in Task 5. No accuracy claim.
(Phase 3 fake, same semantics as the Node integration fake); there are no
real OCR models and no ONNX Runtime Web. Extraction is partial only: the
Go-side decoder stub returns no text lines, so every field is `missing`
(`meta.status: "partial"`, `meta.verification: "unverified"`, no verdicts).
Worker mode is the only mode. Evidence is Node plus headless-Chrome Worker
only; Safari/Firefox untested (see `../test/browser/README.md`).

: `tsc -p tsconfig.build.json` emits declarations, then esbuild bundles `dist/worker.js` as a self-contained classic script (IIFE, platform browser) and `dist/index.js` as bundled ESM, so `new Worker(new URL('./worker.js', import.meta.url))` resolves to a loadable classic worker and native-ESM consumers need no bundler config.
