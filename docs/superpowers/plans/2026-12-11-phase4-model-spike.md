# KTP OCR Engine: Phase 4 Model Spike Plan

> **For agentic workers:** Execute tasks in order unless marked parallel. Use TDD where applicable. This plan implements the Phase 4 model spike only: no production model shipping decision, no accuracy claim, no commit. The coordinator commits. The owner approved the PP-OCRv6 small model set for the spike on 2026-12-11; v3/v4 rec is a fallback only if v6 fails.

**Goal:** Prove the chosen PP-OCRv6 small det + rec ONNX models can run end to end through the existing Go pipeline and JS runner protocol: manifest-verified model delivery, ONNX Runtime Web in the SDK worker, Go DB postprocessing and crop/resize, Go CTC decode, synthetic-only E2E, and honest measurements. This is a spike: it establishes feasibility and baseline numbers, not shipping accuracy.

**Architecture (unchanged):** Approach B. Go owns pre/post-processing and orchestration behind `Detector`/`Recognizer`/`TextDecoder`. Only the neural forward pass crosses the JS runner boundary as a `Tensor` payload. ONNX Runtime Web runs inside the worker. Models are self-hosted, manifest-described, SHA-256-verified, never in Git.

**Tech Stack:** Go 1.25, Node 26 LTS, TypeScript/Vitest/Biome, `onnxruntime-web` exact-pinned, WASM EP baseline. No new Go dependency. Browser evidence: Node plus HeadlessChrome Worker only; Safari/Firefox untested.

**Spec:** `docs/research/phase4-model-candidates.md` (owner-approved direction); `docs/MODEL-MANAGEMENT.md`; `docs/OCR-PIPELINE.md`; `docs/ARCHITECTURE.md`; ADR-0001/0003; `docs/DEPENDENCIES.md`; `docs/OPEN-DECISIONS.md`; Phase 3 plan for format.

**Evidence boundary:** Synthetic images only. No real identity data. `dummy-sample-ktp/` is never read, copied, printed, or used. No accuracy claim may be made from synthetic smoke results. The CER/field-exact-match harness is a skeleton for later authorized data only.

## Global Constraints

- Models never enter Git. `models/**/*.onnx` and `models/**/*.bin` stay ignored. Only `models/manifest.json` is tracked.
- The manifest is the single source of truth: https URL, flat `file`, full 64-hex `sha256`, exact positive `sizeBytes`, license, input/output spec. The research doc only has truncated hash prefixes (`090f04ab...44e1ff94f`, `6f327246...b3c14884`); Task 1 must fill full digests from the pinned RapidOCR manifest and verify them by download. Never copy an ellipsis into the manifest.
- Runtime never fetches a third-party host. Models load only from configured self-hosted paths. `scripts/fetch-models.mjs` is download-time only.
- ORT Web baseline: single-threaded WASM EP, no COOP/COEP requirement. SIMD stays enabled where supported; threads and WebGPU are out of scope for this spike. The exact `ort.env.wasm` option names are verified at Task 2 before use.
- Go owns DB postprocess, crop/resize, and CTC decode. The JS runner receives and returns `Tensor` payloads only. No JS-side text decoding.
- No accuracy claim. Synthetic smoke may assert "the pipeline completed" and "at least one line was recognized" on a clean fixture, but not a field-exact-match rate.
- Dependencies exact-pinned and justified. `onnxruntime-web` is a build-time bundled devDependency of `packages/js`; the published SDK keeps zero external runtime installs. License recorded in `docs/DEPENDENCIES.md` and the generated `docs/LICENSES.md`.
- Native Go tests stay native (`go test ./...` unaffected). `syscall/js` stays confined to `cmd/wasm`.
- No commit. The coordinator commits path-scoped.

## Decisions recorded by this plan

1. **Models:** PP-OCRv6 small det + PP-OCRv6 small rec, RapidOCR ONNX v3.10.0, WASM EP, stock weights. Fallback rec: `latin_PP-OCRv3_mobile_rec` or `en_PP-OCRv4_mobile_rec` only if v6 fails.
2. **ORT pin:** candidate `onnxruntime-web 1.26.0`, matching the research doc's onnxruntime 1.26 inspection. **Verify at Task 1:** npm package existence, exact version, license, and the WASM asset names for the pinned build. If the JS package version differs from the inspected runtime, record the deviation and pin the verified version; do not guess.
3. **TextDecoder location:** `internal/recognition` (new package), replacing `stubDecoder`. DB postprocess and crop/resize live in `internal/detection` (new package). `cmd/wasm` only wires them.
4. **ORT threading/SIMD:** `numThreads = 1`; SIMD left at its default (enabled where supported); no `crossOriginIsolated` requirement; no WebGPU. This is the baseline, not a performance claim.
5. **Charset:** extracted from the rec ONNX metadata (`character` key) at worker init and passed to Go as newline-separated labels excluding blank. Expected shape: 18,708 labels + blank + space = 18,710 output classes. Blank index is 0. Verify the metadata API and exact layout at Task 5; if the pinned ORT Web build cannot expose the metadata, stop and record the blocker. Do not hardcode 18,710 strings.
6. **Fake runner:** the Phase 3 fake remains only as an explicit legacy-test shim (`runner: 'fake'`). `createKtpOCR` with `models` uses ORT. The fake is throwaway and must be removed before promotion.

## Throwaway vs promotable

**Promotable (rewrite-quality, keep after the spike):**
- `models/manifest.json` entries, after full hash/size verification and owner license sign-off.
- `internal/detection` DB postprocess + crop/resize, `internal/image` crop primitive, `internal/recognition` CTC decoder.
- `packages/js/src/ortRunner.ts` and model loading/integrity design.
- `internal/eval` CER/field-exact-match harness skeleton.
- `cmd/synthgen` synthetic fixture generator (no real identity data).
- Doc updates that state the spike boundary honestly.

**Throwaway (delete or rewrite before promotion):**
- The legacy fake runner shim in `worker.ts`.
- Measurement harness pages/drivers and generated reports under `dist/`.
- Browser ORT e2e page and driver once promoted into the production browser suite.
- Any scratch hash/size notes; only verified values enter the manifest.

### Task 1: Manifest entries, verified fetch, model license inventory [sequential, parallel with Tasks 3 and 4]

**Files:**
- Modify: `models/manifest.json`
- Modify: `tests/scripts/manifest.test.ts`
- Modify: `scripts/license-inventory.mjs`, `tests/scripts/license-inventory.test.ts` (if present; otherwise create)
- Modify: `docs/MODEL-MANAGEMENT.md`, `docs/DEPENDENCIES.md`
- Generated: `docs/LICENSES.md` via `make licenses`

**Interfaces - Produces:**

Two manifest entries (shape; full hashes/sizes filled in this task):

```json
{
  "id": "pp-ocrv6-det-small",
  "kind": "detection",
  "version": "rapidocr-v3.10.0-ppocrv6-small",
  "url": "https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv6/det/PP-OCRv6_det_small.onnx",
  "file": "PP-OCRv6_det_small.onnx",
  "sha256": "<full 64-hex, verified>",
  "sizeBytes": <exact byte count, verified>,
  "license": "Apache-2.0",
  "inputSpec": "float32[1,3,H,W]; H and W multiples of 32",
  "outputSpec": "float32[1,1,H,W] probability map"
}
```

Rec entry: same source tag, `kind: "recognition"`, file `PP-OCRv6_rec_small.onnx`, rec URL from the research doc, `inputSpec: "float32[N,3,48,W]"`, `outputSpec: "float32[N,T,18710]; T=W/8"`. License string is `Apache-2.0` by repo inheritance; the per-file weights license stays unverified and owner sign-off stays open.

`scripts/license-inventory.mjs` gains a static "Models (manifest)" section rendered from `models/manifest.json` so `make licenses` preserves it. `docs/DEPENDENCIES.md` gains the ORT row only in Task 2.

- [ ] **Step 1: Write failing manifest tests.** Update the dry-run expectation from `0 models` to `2 models`. Add a real-manifest test: exactly the two ids; https URLs contain `/v3.10.0/onnx/PP-OCRv6/`; `file` is flat; `sha256` is 64 hex and starts with the research prefix (`090f04ab` det, `6f327246` rec); `sizeBytes` is a positive integer; license is `Apache-2.0`; kind/input/output match the table above.
- [ ] **Step 2:** Run `pnpm exec vitest run tests/scripts/manifest.test.ts` → FAIL.
- [ ] **Step 3: Verify hashes and sizes.** Download the RapidOCR `default_models.yaml` pinned at v3.10.0 (the research doc's source), extract the two full SHA-256 digests, then run `node scripts/fetch-models.mjs` to download into the ignored `models/` dir. Record exact byte counts. If any digest or size cannot be verified, do not fill the manifest; stop and flag the model.
- [ ] **Step 4:** Fill `models/manifest.json`; run `node scripts/check-manifest.mjs` and the tests → green.
- [ ] **Step 5: Model license inventory.** Extend `scripts/license-inventory.mjs` to append the manifest models (id, version, license, source URL) under "Models (manifest)"; run `make licenses`; update `docs/MODEL-MANAGEMENT.md` to say the two spike entries exist and remain Apache-2.0-by-inheritance with owner sign-off open.
- [ ] **Step 6:** Verify `git check-ignore -v models/detection/PP-OCRv6_det_small.onnx models/recognition/PP-OCRv6_rec_small.onnx` matches both; `git status --porcelain models` shows no binary.

**Checks:** `make check && make licenses && pnpm exec vitest run tests/scripts/manifest.test.ts`; `node scripts/fetch-models.mjs --dry-run` prints 2; no ONNX tracked.

**Review gate:** security + license review. Focus: no path traversal, no ellipsis hash, no binary staged, license caveat visible, full hashes verified by actual download. Reviewer must see the `sha256` output of the two files.

### Task 2: ORT Web dependency and runner module [parallel with Tasks 3 and 4, after Task 1 hash verification]

**Files:**
- Modify: `packages/js/package.json`, `pnpm-lock.yaml`, `docs/DEPENDENCIES.md`
- Create: `packages/js/src/ortRunner.ts`, `packages/js/src/modelLoader.ts`
- Create: `packages/js/test/ortRunner.test.ts`, `packages/js/test/modelLoader.test.ts`
- Modify: `packages/js/src/README.md` (spike status only)

**Interfaces - Produces:**

```ts
// modelLoader.ts
export interface ModelSpec { file: string; sha256: string }
export async function loadModel(
  basePath: string,
  kind: 'detection' | 'recognition',
  spec: ModelSpec,
  mode: IntegrityMode,
): Promise<ArrayBuffer>; // fetch `${basePath}${kind}/${file}`, redirect:'error', WebCrypto SHA-256 in strict mode

// ortRunner.ts
export interface RunnerPayload { shape: number[]; data: Uint8Array } // little-endian float32
export interface OrtRunnerOptions {
  det: ModelSpec;
  rec: ModelSpec;
  modelPath: string;      // self-hosted base, e.g. /models/
  ortWasmPath: string;    // self-hosted ORT .wasm assets
  integrity: IntegrityMode;
  modelVersion: string;
}
export interface InferenceRunner {
  detect(payload: RunnerPayload): Promise<RunnerPayload>;
  recognize(payload: RunnerPayload): Promise<RunnerPayload>;
  dispose(): Promise<void>;
}
export async function createOrtRunner(options: OrtRunnerOptions): Promise<InferenceRunner>;
```

`createOrtRunner` loads both models, verifies SHA-256, creates two `InferenceSession`s with `executionProviders: ['wasm']`, sets `ort.env.wasm.numThreads = 1`, and points `ort.env.wasm.wasmPaths` at `ortWasmPath`. It does not configure WebGPU or threads. `detect` accepts `[3,H,W]`, adds the batch dim, feeds input name `x`, returns `fetch_name_0` as `[1,1,H,W]`. `recognize` accepts `[N,3,48,W]`, feeds `x`, returns `[N,T,C]`. All output shapes are validated before conversion; malformed output is a controlled error.

- [ ] **Step 1: Verify the pin.** Confirm the exact `onnxruntime-web` version, license, and the WASM asset names for the pinned build from the installed package. Record them in `docs/DEPENDENCIES.md`. If the version/license differs from the expectation, stop and record the deviation before writing code.
- [ ] **Step 2: Write failing unit tests.** Mock `onnxruntime-web` and `fetch`: strict-without-hash rejects; hash mismatch rejects before session creation; `detect` adds batch and maps `x`/`fetch_name_0`; `recognize` preserves N; malformed output shape rejects; `numThreads` is set to 1; no WebGPU provider; `dispose` releases both sessions.
- [ ] **Step 3:** Run `pnpm --filter @internal/ktp-ocr test` → FAIL.
- [ ] **Step 4:** Implement `modelLoader.ts` and `ortRunner.ts`; add the exact devDependency; run `pnpm install --lockfile-only` (or the repo's pnpm flow).
- [ ] **Step 5:** `pnpm --filter @internal/ktp-ocr test && pnpm --filter @internal/ktp-ocr typecheck && pnpm exec biome check packages/js` green; `make licenses` shows the ORT row.

**Checks:** unit tests, typecheck, biome, lockfile diff contains only the pinned ORT subtree, no runtime dependency added to the published package.

**Review gate:** dependency + worker review. Focus: exact pin, license recorded, no WebGPU/threads, no network except configured self-hosted model/ORT paths, strict integrity fail-closed, malformed output rejected. Reviewer approves the ORT asset copy strategy.

### Task 3: Go DB postprocess, crop and resize [parallel with Tasks 1, 2, 4]

**Files:**
- Create: `internal/detection/db.go`, `internal/detection/db_test.go`
- Create: `internal/detection/crop.go`, `internal/detection/crop_test.go`
- Create: `internal/image/crop.go`, `internal/image/crop_test.go`
- Create: `internal/detection/README.md`
- Modify: `internal/image/README.md` (crop primitive)

**Interfaces - Produces:**

```go
// db.go (package detection)
type Box struct{ X0, Y0, X1, Y1 int } // inclusive min, exclusive max; clamped to image

type DBParams struct {
    Thresh      float64 // default 0.3
    BoxThresh   float64 // default 0.5
    UnclipRatio float64 // default 1.6
    MinSize     int     // default 3
}

func DefaultDBParams() DBParams

// Boxes thresholds the detector probability map at p.Thresh, labels
// 8-connected components, computes each component's mean probability as its
// score, drops components whose score is below p.BoxThresh or whose min side
// is below p.MinSize, unclips each axis-aligned box by
// delta = UnclipRatio * area / perimeter, and maps boxes back to the
// original width/height. prob shape must be [1,1,H,W].
func Boxes(prob pipeline.Tensor, width, height int, p DBParams) ([]Box, error)

// crop.go
// CropResize crops each box from the RGB8 source, resizes to recHeight
// (48) keeping aspect, right-pads all crops in the batch to the same width,
// normalizes (x/255 - 0.5) / 0.5, and returns [N,3,48,W]. Boxes are sorted
// top-to-bottom then left-to-right. Zero boxes is an error.
func CropResize(src image.Image, boxes []Box, recHeight int) (pipeline.Tensor, error)

// image/crop.go
func Crop(src Image, box Box) (Image, error)
```

No external Go dependency. Connected components use a bounded BFS/union-find over the probability-map mask. The spike supports axis-aligned boxes only; rotated boxes are out of scope.

- [ ] **Step 1: Write failing tests** on synthetic tensors:
  - `Boxes`: two separated high-probability rectangles are found; low-score component dropped by `BoxThresh`; tiny component dropped by `MinSize`; unclip grows a box by the expected delta; boxes clamped to bounds; zero boxes returns a typed error; malformed prob shape rejects.
  - `Crop`: box clamping and pixel extraction on a tiny RGB image; out-of-bounds box rejects.
  - `CropResize`: two boxes produce `[2,3,48,W]`; normalized pixel value matches `(v/255-0.5)/0.5` for a known pixel; padding cells are `-0.5` after normalization of black padding? Fix the spec in the test: padding is zeros before normalization, i.e. `-0.5` after; assert exactly.
  - Sorting is top-to-bottom, left-to-right.
- [ ] **Step 2:** Run `go test ./internal/detection/ ./internal/image/` → FAIL.
- [ ] **Step 3:** Implement `image.Crop`, `detection.Boxes`, `detection.CropResize`; keep all functions pure and natively testable.
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal/detection internal/image` green.

**Checks:** synthetic tensor tests, bounds/clamping tests, normalization test, zero-box and malformed-shape errors.

**Review gate:** algorithm + Go review. Focus: no allocation from unbounded component count, correct unclip formula, clamping, deterministic sort, zero-box failure semantics, no rotated-box pretense.

### Task 4: Go CTC decoder [parallel with Tasks 1, 2, 3]

**Files:**
- Create: `internal/recognition/ctc.go`, `internal/recognition/ctc_test.go`
- Create: `internal/recognition/README.md`

**Interfaces - Produces:**

```go
// ctc.go (package recognition)
type CTCDecoder struct {
    Labels     []string // charset excluding blank; space is the final label
    BlankIndex int      // 0 for PP-OCR
}

func NewCTCDecoder(labels []string) (CTCDecoder, error) // BlankIndex=0, labels non-empty, no duplicate empty label

// Decode turns recognizer logits [N,T,C] into one TextLine per batch row.
// For each frame: argmax; skip blank; collapse consecutive repeats; map the
// class through Labels[class-1] (blank occupies index 0). Confidence is the
// mean of the kept frames' max probabilities. A row with no kept frames
// yields TextLine{Text: "", Confidence: nil}. Invalid shape, C mismatch, or
// non-finite logits return an error.
func (d CTCDecoder) Decode(ctx context.Context, in pipeline.Tensor) ([]parser.TextLine, error)
```

`internal/recognition` imports only `context`, `math`, `internal/parser`, `internal/pipeline`. It must not import `syscall/js` or ONNX.

- [ ] **Step 1: Write failing tests** on synthetic logits:
  - blank-repeat collapse: `[blank, A, A, blank, B]` → `"AB"`.
  - space is the final label and can appear inside text.
  - confidence is the mean of kept-frame max probs; nil for an all-blank row.
  - multiple batch rows preserve order.
  - shape `[N,T,C]` mismatch, `C != len(Labels)+1`, non-finite logit, and cancelled ctx return errors.
- [ ] **Step 2:** Run `go test ./internal/recognition/` → FAIL.
- [ ] **Step 3:** Implement `ctc.go`.
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal/recognition` green.

**Checks:** synthetic logits tests, confidence test, error tests, no external dependency.

**Review gate:** Go + parser-contract review. Focus: blank index correctness, repeat collapse, confidence semantics, no auto-correction, `TextLine` matches `parser.ParseLines` expectations.

### Task 5: Wire real Go stages and the ORT worker [sequential, after Tasks 2, 3, 4]

**Files:**
- Modify: `cmd/wasm/main.go`, `cmd/wasm/adapter_js_wasm.go`, `cmd/wasm/README.md`
- Modify: `packages/js/src/worker.ts`, `packages/js/src/types.ts`, `packages/js/src/ktpOcrImpl.ts`, `packages/js/src/README.md`
- Modify: `packages/js/test/createKtpOCR.test.ts`, `packages/js/test/wasm-integration/wasm-integration.test.mjs` (legacy fake path only)
- Create: `packages/js/test/worker-ort.test.ts` (worker config/selection unit tests)

**Interfaces - Produces:**

```go
// cmd/wasm: __ktpInit config gains:
//   charset: string // newline-separated rec labels excluding blank
// The pipeline is built as:
//   Detector:  &detection.DBDetector{Forward: &jsDetector{...}, Params: detection.DefaultDBParams(), RecHeight: 48}
//   Recognizer: &jsRecognizer{...}
//   Decoder:   recognition.CTCDecoder{Labels: labels, BlankIndex: 0}
// stubDecoder is deleted.
```

```go
// internal/detection/dbdetector.go (new, native-testable)
type ForwardFunc func(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, error)

type DBDetector struct {
    Forward   ForwardFunc
    Params    DBParams
    RecHeight int
}

// Detect runs the neural det forward, then Boxes, then CropResize.
// It normalizes the [0,1] input tensor to DB's (x/255-0.5)/0.5 scale before
// the forward call. Zero boxes returns detection.ErrNoTextBoxes.
func (d *DBDetector) Detect(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, error)
```

```ts
// types.ts
export interface KtpModelSpec { file: string; sha256: string }
export interface KtpModels {
  det: KtpModelSpec;
  rec: KtpModelSpec;
  ortWasmPath?: string;   // default `${wasmPath}ort/`
  modelVersion?: string;  // default 'pp-ocrv6-small-spike'
}
export interface KtpOcrOptions {
  // existing fields...
  models?: KtpModels; // present => ORT runner; absent => legacy fake shim
}
```

`worker.ts` selects `createOrtRunner` when `config.models` exists, otherwise the legacy fake. It extracts the rec charset from the ORT session metadata (`character` key), validates `labels.length + 2 === outputDim`, appends the final space label, and passes `charset` to `__ktpInit`. If the metadata API or layout cannot be verified, init fails with `MODEL_LOAD` and the blocker is recorded; no hardcoded charset.

- [ ] **Step 1: Write failing Go tests** for `DBDetector` with a fake `ForwardFunc`: happy path returns `[N,3,48,W]`; forward error propagates; zero boxes returns `ErrNoTextBoxes`; input scale passed to the fake is in `[-1,1]`; cancelled ctx does not call forward.
- [ ] **Step 2:** Run `go test ./internal/detection/` → FAIL.
- [ ] **Step 3:** Implement `DBDetector`; delete `stubDecoder`; wire `cmd/wasm/main.go`; keep `syscall/js` confined.
- [ ] **Step 4: Write failing worker tests** for runner selection: `models` present → `createOrtRunner` called with the configured specs and `numThreads=1`; absent → legacy fake; charset metadata malformed → `MODEL_LOAD`; `__ktpInit` receives the validated charset.
- [ ] **Step 5:** Implement worker selection and config passing; update legacy tests to explicitly select the fake shim.
- [ ] **Step 6:** `go test ./... && go vet ./... && GOOS=js GOARCH=wasm go build ./cmd/wasm && pnpm --filter @internal/ktp-ocr test && pnpm --filter @internal/ktp-ocr typecheck && pnpm exec biome check packages/js` green.

**Checks:** native DBDetector tests, worker selection tests, WASM build, legacy fake still available only explicitly, no stubDecoder reference remains.

**Review gate:** architecture + bridge review. Focus: only neural forward crosses JS; Go owns boxes/crop/decode; charset validation fail-closed; no `js.Func` leaks; fake shim not publicly default; zero-box maps to failed document per contract.

### Task 6: Synthetic fixtures and ORT E2E in Node and HeadlessChrome [sequential, after Task 5]

**Files:**
- Create: `cmd/synthgen/main.go`, `cmd/synthgen/README.md`, `cmd/synthgen/main_test.go`
- Create: `packages/js/test/wasm-integration/ort.test.mjs`
- Create: `packages/js/test/browser/ort/index.html`, `ort-worker.mjs`, `ort-server.mjs`, `ort-run.mjs`, `README.md`
- Modify: `Makefile` (targets `synthetic-fixtures`, `test-ort-node`, `test-ort-browser`)
- Modify: `.gitignore` if needed for `dist/synthetic/`

**Interfaces - Produces:**

`cmd/synthgen` writes deterministic PNGs to `dist/synthetic/` using only stdlib and a small built-in 5x7 ASCII bitmap font. Fixtures mimic KTP layout: label/value lines such as `NIK: <fictitious 16 digits>`, `Nama: SINTETIS A`, `Tempat/Tgl lahir: SINTETIS, 01-01-1990`, etc. Values are clearly fictitious and seeded; no real name corpus, no real NIK, no real wilayah pairing. Generate a clean set and a mild-distortion set (blur/JPEG) if time allows; distortion is not required for the first green run.

`ort.test.mjs`: builds the WASM and JS, loads the two verified models, creates the ORT runner, calls `__ktpInit` with `detect`/`recognize` wrappers and the validated charset, then `__ktpRecognize` on a clean synthetic PNG. Asserts: result contract valid; `meta.status` is `partial` or `complete`; at least one field is `ok` on the clean fixture; `meta.modelVersion` is the configured spike version; no crash. This is a smoke check, not accuracy.

Browser ORT page: serves `packages/js/dist`, `dist/wasm`, `dist/synthetic`, `models`, and ORT wasm assets on `127.0.0.1` with Node built-ins; constructs `createKtpOCR({ models, modelPath, wasmPath, integrity: 'strict', wasmIntegrity })`; runs one synthetic recognize in the real worker; posts a JSON report; the driver exits nonzero on failure. Evidence label: HeadlessChrome only.

- [ ] **Step 1: Write failing synthgen tests**: deterministic bytes for a fixed seed; valid PNG dimensions; at least one non-background pixel; no read of `dummy-sample-ktp`; generated values contain the fictitious markers.
- [ ] **Step 2:** Run `go test ./cmd/synthgen/` → FAIL; implement the generator; run `make synthetic-fixtures`.
- [ ] **Step 3: Write failing Node E2E** `ort.test.mjs`; run `make test-ort-node` → FAIL (wiring not complete or model not loaded).
- [ ] **Step 4:** Fix wiring; get 2 consecutive green Node runs.
- [ ] **Step 5: Write failing browser page/driver**; run `make test-ort-browser` → FAIL; fix; get 2 consecutive green HeadlessChrome runs. Record browser version and the exact command in the README.
- [ ] **Step 6:** `make test-wasm && make test-ort-node && make test-ort-browser && make check && make lint` green.

**Checks:** synthetic-only evidence, contract-valid result, at least one field ok on clean fixture, no accuracy rate, HeadlessChrome-only label, `dummy-sample-ktp` untouched.

**Review gate:** privacy + e2e review. Focus: no real identity data, no read of `dummy-sample-ktp`, synthetic generator deterministic and clearly fictitious, no accuracy claim, browser evidence scoped, model/ORT assets served same-origin.

### Task 7: Measurements harness [parallel with Task 8, after Task 6]

**Files:**
- Create: `packages/js/test/ort/measure.mjs`, `packages/js/test/ort/measure-browser.html`, `packages/js/test/ort/measure-browser-run.mjs`
- Create: `tests/scripts/measure-report.test.ts`
- Create: `docs/research/phase4-measurements.md` (generated results, honest caveats)
- Modify: `Makefile` (`measure-ort`)
- Create: `dist/measure/` outputs (ignored)

**Interfaces - Produces:**

A report JSON/Markdown with:
- model load time: det session, rec session, total; cold and warm where measurable.
- per-stage latency: JS `detect` neural call, JS `recognize` neural call, total `recognize` from `meta.durationMs`; Go pre/post time is derived as total minus neural plus bridge and is labeled approximate.
- memory: Node `process.memoryUsage()` before/after; HeadlessChrome `performance.memory.usedJSHeapSize` where available, else "unavailable".
- transfer sizes: `ktp-core.wasm`, ORT `.wasm` asset(s), det ONNX, rec ONNX; raw and gzip bytes.
- environment: Node version, Go version, ORT version, browser version, machine, date.
- explicit caveats: synthetic only, no accuracy claim, single browser, no budget claims.

- [ ] **Step 1: Write failing report-schema tests**: required keys; numbers are finite and non-negative; caveats present; no accuracy field; environment recorded.
- [ ] **Step 2:** Run `pnpm exec vitest run tests/scripts/measure-report.test.ts` → FAIL.
- [ ] **Step 3:** Implement the Node and browser measurement harnesses; run `make measure-ort`.
- [ ] **Step 4:** Write `docs/research/phase4-measurements.md` from the generated report; keep numbers verbatim; label every gap "unavailable" rather than inventing it.

**Checks:** report schema tests, 2 consecutive measurement runs, no accuracy numbers, no budget recommendation.

**Review gate:** measurement honesty review. Focus: no fabricated memory/latency, per-stage attribution labeled approximate, transfer sizes measured not estimated, single-environment scope stated.

### Task 8: CER and field-exact-match harness skeleton [parallel with Tasks 6 and 7]

**Files:**
- Create: `internal/eval/eval.go`, `internal/eval/eval_test.go`, `internal/eval/README.md`
- Modify: `docs/OCR-PIPELINE.md` (skeleton reference only)

**Interfaces - Produces:**

```go
// eval.go (package eval)
type FieldCase struct {
    Field    ktp.FieldName
    Expected string // authorized-data ground truth; never synthetic accuracy
    Actual   ktp.FieldResult
}

// FieldExactMatch compares Actual.Value to Expected exactly (case-sensitive,
// no normalization). It reports one boolean per case.
func FieldExactMatch(cases []FieldCase) []bool

// CER is Levenshtein distance / max(len(expected), 1). Empty expected and
// empty actual is 0; empty expected and non-empty actual is 1.
func CER(expected, actual string) float64

// Summary aggregates field EM and raw-line CER. It is a skeleton: no
// dataset loader, no authorized data, no accuracy claim.
func Summary(cases []FieldCase) map[ktp.FieldName]float64
```

No dataset, no network, no real identity data. The README states the harness will run only on explicitly authorized data later.

- [ ] **Step 1: Write failing tests**: exact match true/false; CER known values (`"kitten"/"sitting"` = 3/6); empty/empty = 0; empty/nonempty = 1; summary aggregates per field.
- [ ] **Step 2:** Run `go test ./internal/eval/` → FAIL.
- [ ] **Step 3:** Implement `eval.go`.
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal/eval` green.

**Checks:** unit tests only; no data files; README privacy boundary.

**Review gate:** metrics review. Focus: CER definition explicit, no normalization in field EM, no synthetic accuracy report, authorized-data-only statement.

### Task 9: Documentation and final verification sweep [sequential, last]

**Files:**
- Modify: `docs/ARCHITECTURE.md`, `docs/OCR-PIPELINE.md`, `docs/MODEL-MANAGEMENT.md`, `docs/SECURITY.md`, `docs/OPEN-DECISIONS.md`
- Modify: `cmd/wasm/README.md`, `internal/detection/README.md`, `internal/recognition/README.md`, `packages/js/src/README.md`
- Modify: `Makefile` help text
- Modify: `docs/DEPENDENCIES.md`, generated `docs/LICENSES.md`

**Interfaces - Produces:**
- Status: Phase 4 spike implemented with PP-OCRv6 small det/rec via ORT Web WASM EP; models are manifest-verified and gitignored; Go DB postprocess + crop/resize + CTC decode are real; `stubDecoder` is gone; fake runner is a legacy-test shim only.
- Honesty: synthetic-only evidence; no accuracy claim; Node + HeadlessChrome only; Safari/Firefox untested; no budget claims; model license sign-off still open.
- Open decisions updated: model direction approved for spike; ORT version verified; license sign-off and authorized data remain open.

- [ ] **Step 1:** Update the docs above; remove "Phase 4 not implemented" placeholders where the spike now has evidence; keep all untested/unknown labels.
- [ ] **Step 2:** Run the full sweep:

```sh
go vet ./... && go test ./...
gofmt -l cmd internal
GOOS=js GOARCH=wasm go build ./cmd/wasm && GOOS=js GOARCH=wasm go vet ./cmd/wasm
make check && make lint && make test
make test-wasm && make test-ort-node && make test-ort-browser
make measure-ort
make build
node scripts/check-docs.mjs
```

- [ ] **Step 3:** Fix findings within 2 repair rounds; if a third would still fail, stop and report the blocking assumption.
- [ ] **Step 4:** Self-review below; hand the plan outcomes to the coordinator for path-scoped commits.

**Review gate:** final docs + honesty review. Focus: every claim has evidence or is labeled untested; no accuracy claim; no model binary; no real identity data; no budget claim; all new targets documented.

## Parallelism

- Task 1 ∥ Task 3 ∥ Task 4: manifest/docs/license vs pure Go detection vs pure Go recognition. No shared files.
- Task 2 after Task 1's hash verification (it records the ORT pin and license; it does not need the model binaries). Task 2 ∥ Task 3 ∥ Task 4.
- Task 5 after Tasks 2, 3, 4: it wires all three.
- Task 6 after Task 5 and Task 1: needs models, WASM, worker, synthetic generator.
- Task 7 after Task 6. Task 8 ∥ Task 6 and Task 7 (pure Go, no shared files).
- Task 9 last.

**Shared files to coordinate:** `Makefile` (Tasks 6, 7, 9; merge sequentially), `packages/js/src/types.ts` and `worker.ts` (Task 5 only after Task 2's runner module exists), `docs/DEPENDENCIES.md` (Task 2 ORT row; Task 9 status), `docs/LICENSES.md` (generated; Task 1 model section, Task 2 ORT row).

## Risks

- **License:** PP-OCR/RapidOCR are Apache-2.0 at repo level, but the weights have no standalone per-file license in the research doc. Owner legal sign-off remains open. Do not ship models on this spike's evidence alone.
- **Hashes/sizes:** the research doc truncates SHA-256 prefixes and gives only MB-scale sizes. Task 1 must verify full digests and exact byte counts by download; any mismatch stops the task.
- **ModelScope availability:** download-time only; keep the RapidOCR wheel as a second pinned source. Runtime is self-hosted.
- **ORT Web version/assets:** the researched onnxruntime 1.26 inspection may not match the JS package build. Verify the exact pin, license, and WASM asset names at Task 2; a mismatch is a recorded deviation, not a silent swap.
- **Charset metadata:** if the pinned ORT Web build cannot expose ONNX custom metadata, the worker cannot get the charset without a new artifact. Stop and record the blocker; do not hardcode 18,710 labels.
- **Dynamic shapes:** det `[1,3,H,W]` and rec `[N,3,48,W]` are dynamic in WASM. Fixed shapes per resize target may help; measure first.
- **Rec head bloat:** 18,710 classes cost memory and latency in WASM. Charset cut/fine-tuning is a later lever; this spike does not cut the head.
- **DB postprocess:** connected-component implementation may be slower than OpenCV contours; synthetic tensors only. No rotated boxes.
- **Zero boxes:** a blank or failed detection must produce a failed document with `PIPELINE_FAILED`, not a panic or a fake partial result.
- **Memory:** batching all crops at once can spike WASM memory. Measure; if it fails, batch by a fixed N in a follow-up, not silently.
- **Browser scope:** HeadlessChrome only. Safari/Firefox untested; no cross-origin isolation assumed; threads/WebGPU out of scope.
- **Privacy:** synthetic only. `dummy-sample-ktp/` never read, copied, or printed. No real identity data in fixtures, CI, logs, or reports.

## Self-review

- **Spec coverage:** manifest/fetch/integrity (Task 1, ADR-0003); ORT in worker behind the runner protocol (Tasks 2, 5); Go DB postprocess + crop/resize (Task 3); Go CTC decode replacing `stubDecoder` (Tasks 4, 5); synthetic-only E2E (Task 6); measurements (Task 7); CER/field-EM skeleton (Task 8); docs/honesty (Task 9). Covered.
- **Failure modes and tests:** hash mismatch/size mismatch (Task 1 and existing fetch tests); malformed ORT output (Task 2); malformed tensors/zero boxes (Tasks 3, 5); CTC shape/charset mismatch (Task 4); charset metadata failure (Task 5); model load failure in worker (Task 5); browser worker failure (Task 6); measurement gaps (Task 7); eval edge cases (Task 8). No known gap left without a test or an explicit blocker.
- **Throwaway discipline:** fake runner shim, measurement harness, browser ORT page, and generated reports are throwaway. Go packages, ORT runner design, manifest entries, eval skeleton, and synthetic generator are promotable. No spike code is copied into production; wiring is rewrite-quality.
- **Honesty guardrails:** no accuracy claim; synthetic smoke only; HeadlessChrome-only label; no budget claim; license caveat visible; untested browsers labeled; measurement gaps labeled unavailable.

## Decisions for the owner

1. **Model direction:** PP-OCRv6 small det + rec first, as approved; v3/v4 rec fallback only if v6 fails.
2. **Model license:** accept `Apache-2.0` by repo inheritance for the spike manifest, with per-file weights license and shipping sign-off still open. No production model shipping until resolved.
3. **Hash completion:** approve filling the two full SHA-256 digests and exact sizes from the pinned RapidOCR manifest plus a verified download; the research doc's truncated prefixes are not sufficient.
4. **ORT pin:** approve `onnxruntime-web 1.26.0` as the candidate, contingent on Task 1/2 verification of the JS package version, license, and WASM asset names. A verified deviation is acceptable if recorded.
5. **Runtime baseline:** single-threaded WASM EP, SIMD enabled where supported, no COOP/COEP, no WebGPU in this spike.
6. **Code placement:** DB postprocess + crop/resize in `internal/detection`; CTC `TextDecoder` in `internal/recognition`; `stubDecoder` deleted; `cmd/wasm` wires only.
7. **Evidence boundary:** synthetic-only E2E and measurements; no accuracy claim; CER/field-EM harness stays a skeleton until authorized data is approved.
8. **Fake runner:** keep the explicit legacy-test shim only during the spike; remove it before promotion.

## Verification commands (whole plan)

```sh
go vet ./... && go test ./...
gofmt -l cmd internal
GOOS=js GOARCH=wasm go build ./cmd/wasm && GOOS=js GOARCH=wasm go vet ./cmd/wasm
make check && make lint && make test
make test-wasm && make test-ort-node && make test-ort-browser
make measure-ort
make build
node scripts/check-docs.mjs
```

