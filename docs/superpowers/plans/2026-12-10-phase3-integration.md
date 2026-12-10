# KTP OCR Engine — Phase 3 Integration Plan (post-spike)

> **For agentic workers:** Execute tasks in order unless marked parallel. Use TDD where applicable. This plan implements Phase 3 integration only: no real OCR models, no ONNX Runtime Web, no network at runtime, no commit. The coordinator commits. The async-bridge spike (`2026-12-10-phase3-bridge-spike.md`) is complete; the owner approved approach B on 2026-12-10 per the ADR-0001 addendum.

**Goal:** Turn the spike-proven bridge pattern into the production Go WASM entry, a pipeline skeleton running image → detector → recognizer → parser → validation through the `Detector`/`Recognizer` interfaces with a fake inference runner, and a real TypeScript SDK (`createKtpOCR`/`initialize`/`recognize`/`dispose`) with a Web Worker wrapper — verified natively, in Node, and in a real browser Worker.

**Architecture (approved):** Approach B. Go owns the pipeline. `internal/pipeline` orchestrates through `Detector`/`Recognizer`; `cmd/wasm` is the only `syscall/js` package (`js && wasm` tag) and implements those interfaces over a JS-provided runner following the seven ADR-0001 addendum design rules. Approach A stays the documented fallback; domain contracts do not change under it.

**Tech Stack:** Go 1.25 standard compiler (`GOOS=js GOARCH=wasm`), Node 26 LTS, `wasm_exec.js` copied from GOROOT, Vitest + Biome for TS. No new runtime dependencies. Any new dev dependency must be exact-pinned and justified here before use. Browser test reuses the spike's `make test-wasm-browser` approach (Node built-ins server on 127.0.0.1 + already-installed Chrome headless shell, no new dependency).

**Spec:** `docs/superpowers/specs/2026-12-10-ktp-ocr-engine-design.md` §§5, 7, 8, 10; `docs/adr/0001-go-onnx-integration-and-pipeline-ownership.md` (spike addendum: evidence table, 7 adapter design rules, keepable vs throwaway code); `docs/OPEN-DECISIONS.md`; `docs/SECURITY.md`; `docs/ARCHITECTURE.md`; Phase 2 code (`internal/image`, `internal/parser`, `internal/validation`, `pkg/ktp`).

**Evidence boundary (owner-set):** Node plus headless Chrome Worker only. Safari/Firefox are untested and must stay labeled untested in all docs. No claim may extrapolate beyond these environments.

## Global Constraints

- No real OCR models, no ONNX Runtime Web, no model downloads, no network at runtime, no telemetry, no image persistence anywhere.
- The inference runner is a fake/mock JS function. All pipeline behavior must be verifiable through it and through Go-native fakes.
- `syscall/js` stays confined to `cmd/wasm` behind `js && wasm`; native `go test ./...` and `go vet ./...` must remain unaffected. Test files named `*_wasm_test.go` never compile natively (spike naming note) — name native tests without the `_wasm` infix.
- The adapter follows all seven ADR-0001 addendum rules: never block in a `js.FuncOf` callback; recover panics inside every callback body; validate resolved result shapes before conversion; bulk typed-array copies (`js.CopyBytesToJS`/`js.CopyBytesToGo`); release every `js.Func` on every terminal path; cancellation abandons (never interrupts) non-cooperative runners; one WASM instance per worker, no resurrection, watch the Go instance's exit in a browser.
- `recognize` always produces a `ktp.Result`: a failed field never fails the document; `partial` is normal; `meta.status` is `failed` only when the pipeline cannot run at all. No verdict wording; `meta.verification` stays `"unverified"`.
- Partial extraction only; uncertain values are never auto-corrected.
- `dummy-sample-ktp/` is never committed and never used as test data; only synthetic fixtures.
- Dependencies: exact-pinned, lockfile-verified, justified. No new dependency may be added silently.
- Spike code stays classified as in `cmd/wasm/spike/README.md`; promotion is rewrite-as-production, never copy.
- The coordinator commits; path-scoped. Nothing in this plan may commit.

## Review Focus

1. Malformed runner results (the spike's one FAIL): every adapter resolution path must map null / wrong-type / missing-field to a controlled error, with tests for each shape.
2. `js.Func` release on every terminal path: success, rejection, cancellation, panic, teardown; repeated-call callback count returns to baseline.
3. Worker termination mid-call in the browser: the SDK must terminate the worker itself (a fatal Go error does not kill a browser worker thread) and must reject pending `recognize()` promises cleanly.
4. Cancel/dispose races: AbortSignal before start, during init, during recognize, after dispose; pending promise settlement exactly once; no use of a terminated worker.
5. Input normalization edge cases: zero-dimension images, non-image Blob, SVG Blob, huge image downscale, canvas with tainted origin.
6. Integrity check: SHA-256 mismatch in strict mode fails closed with `KtpIntegrityError`; `off` skips; missing manifest field is an init error, never a silent pass.
7. WASM size regression: production entry vs spike wasm measured and recorded; region table honest (no invented budgets).

## Spike promotion / cleanup classification (decided up front)

**Promoted to production code (rewritten, not copied):**
- The promise-bridge pattern (buffered channel + exactly-once settlement + deferred `Release` on every terminal path + bounded timeout + `recover` inside callbacks + pre-conversion shape validation) → `cmd/wasm/bridge.go` (new, `js && wasm`).
- The `js.FuncOf`-based `Detector`/`Recognizer` adapter concept → `cmd/wasm/adapter.go` (new), implementing `pipeline.Detector`/`Recognizer` over a JS runner with all seven design rules.
- The browser test harness pattern (`browser-server.mjs` + `browser-run.mjs`: Node built-ins static server, `application/wasm` MIME, JSONL result collection, headless-shell driver) → generalized into `packages/js/test/browser/` for the production Worker test.

**Stays throwaway (untouched, still runnable for evidence reproduction):**
- `cmd/wasm/spike/*` (all Go probes, harness, tests) and `packages/js/test/wasm-spike/*` (runner, contract tests, browser page/worker/server/driver). `make test-wasm-spike` and `make test-wasm-browser` keep working as-is.
- `dist/spike/*` generated artifacts (ignored, never committed).
- The Task 5 measured baselines stay reference numbers in the ADR-0001 addendum; Phase 3 re-measures only WASM size with the production entry.

---

### Task 1: Mark ADR-0001 Accepted and record the owner decision [sequential, docs-only, parallel with Task 2]

**Files:**
- Modify: `docs/adr/0001-go-onnx-integration-and-pipeline-ownership.md` (status header and addendum header)
- Modify: `docs/OPEN-DECISIONS.md` (decision 1)
- Modify: `docs/ARCHITECTURE.md` (pipeline ownership section)
- Modify: `docs/superpowers/specs/2026-12-10-ktp-ocr-engine-design.md` (§4 outcome table only)

**Interfaces — Produces:**
- ADR-0001 status: `Accepted (2026-12-10)`. Addendum status line updated from "Proposed pending owner review" to "Accepted by the project owner, 2026-12-10: approach B approved; A stays the documented fallback."
- The evidence boundary is recorded verbatim where the addendum discusses evidence: Node plus HeadlessChrome Worker only; Safari/Firefox untested; revisit criteria for browser matrix and real ORT latency remain unmeasured and stay listed.
- No contract is frozen: `Detector`/`Recognizer`/`Tensor` remain marked unstable pending the Phase 4 first benchmark (this stays true even though B is accepted).

- [ ] **Step 1:** Apply the status edits; add one sentence: "Owner decision (2026-12-10): approach B is approved for Phase 3 integration; fallback A remains documented."
- [ ] **Step 2:** Update `docs/OPEN-DECISIONS.md` decision 1 to resolved-by-decision (B approved; signatures still unfrozen), and `docs/ARCHITECTURE.md` §"Pipeline ownership" to state B accepted with the A fallback intact.
- [ ] **Step 3:** Verify: `node scripts/check-docs.mjs` exits 0; grep confirms no doc still says ADR-0001 is Proposed.

### Task 2: Pipeline skeleton with fake Detector/Recognizer in Go [sequential]

**Files:**
- Create: `internal/pipeline/run.go`, `internal/pipeline/run_test.go`
- Modify: `internal/pipeline/README.md`

**Interfaces — Produces:**

```go
// run.go (package pipeline)

// TextDecoder turns the recognizer output tensor into text lines. The
// neural decode is out of scope until Phase 4; implementations before then
// are fakes or explicit stubs.
type TextDecoder interface {
    Decode(ctx context.Context, in Tensor) ([]parser.TextLine, error)
}

// Pipeline orchestrates tensor -> Detect -> Recognize -> Decode -> parse ->
// NIK consistency validation. It depends only on the stage interfaces.
type Pipeline struct {
    Detector     Detector
    Recognizer   Recognizer
    Decoder      TextDecoder
    ModelVersion string // reported in meta.modelVersion; "" becomes "unknown"
}

// Run executes the pipeline over an already-decoded input tensor (the
// caller does image.Decode + image.ToTensor; internal/image imports
// pipeline, so the dependency points this way on purpose).
// Outcomes:
//   - detector error, invalid tensor, or cancelled ctx
//       -> ktp.FailedResult(ModelVersion, warning{code: PIPELINE_FAILED|CANCELLED})
//   - recognizer/decoder error -> partial result, every field missing,
//     one document-scoped warning (code RECOGNITION_FAILED)
//   - success -> parser.ParseLines(...) result with
//     validation.AddNIKConsistencyWarnings applied; meta.status is
//     "partial" unless every field is ok (then "complete")
func (p Pipeline) Run(ctx context.Context, in Tensor) ktp.Result
```

Warning codes used (stable-by-convention, listed in ADR-0004 style): `PIPELINE_FAILED`, `CANCELLED`, `RECOGNITION_FAILED`. `meta.durationMs` is measured inside `Run`; `meta.verification` is forced by `MarshalJSON` already.

- [ ] **Step 1: Write failing tests** in `run_test.go` with fake Detector/Recognizer/Decoder:
  - happy path: fake detector returns tensor, fake recognizer returns tensor, fake decoder returns two text lines → fields parsed, NIK consistency warnings present, `meta.status` correct, `durationMs >= 0`, `verification == "unverified"`.
  - detector error → `status: "failed"`, all fields missing, warning code `PIPELINE_FAILED`, modelVersion "unknown" when empty.
  - pre-cancelled ctx → `status: "failed"`, warning code `CANCELLED`, no stage invoked (count calls = 0).
  - recognizer error → `status: "partial"`, all fields missing, warning code `RECOGNITION_FAILED`.
  - decoder error → same as recognizer error.
  - invalid input tensor (shape/data mismatch) → `status: "failed"`.
  - ctx cancelled mid-recognize (fake blocks on ctx.Done) → `CANCELLED`.
- [ ] **Step 2:** Run `go test ./internal/pipeline/` → FAIL (Run undefined).
- [ ] **Step 3:** Implement `run.go` per the signature above; re-export nothing; keep `runtime.go` untouched.
- [ ] **Step 4:** `go test ./... && go vet ./...` pass; `gofmt -l internal/pipeline` empty.

### Task 3: Production WASM adapter and entry point in cmd/wasm [sequential, after Task 2]

**Files:**
- Modify: `cmd/wasm/main.go` (rewrite), `cmd/wasm/README.md`
- Create: `cmd/wasm/bridge.go` (`js && wasm`), `cmd/wasm/adapter.go` (`js && wasm`), `cmd/wasm/doc.go` (update)
- Create: `cmd/wasm/bridge_native_test.go`, `cmd/wasm/adapter_native_test.go` (untagged tests for pure helpers only)

**Interfaces — Produces:**

```go
// bridge.go — the promise bridge, rewritten from the spike pattern.
// awaitPromise(ctx, p js.Value, timeout) (js.Value, error):
//   spawns a goroutine; settles a buffered channel exactly once from a
//   js.FuncOf then/catch pair (each with defer recover + Release);
//   validates the settled value's shape BEFORE conversion (rule 3):
//   null/string/wrong-type -> controlled error "bridge: malformed result";
//   returns "bridge: abandoned after timeout" on bounded timeout;
//   maps JS rejection (Error and non-Error) and sync throws to Go errors.

// adapter.go
type jsRunnerConfig struct {
    DetectFn, RecognizeFn js.Value // JS (tensorPayload) => Promise<payload>
    Timeout               time.Duration
}
// jsDetector implements pipeline.Detector; jsRecognizer implements
// pipeline.Recognizer. Call path (all seven ADR-0001 rules):
//   Tensor -> bulk copy to a fresh JS Uint8Array (js.CopyBytesToJS) plus
//   shape as a plain JS array -> call the JS fn -> awaitPromise ->
//   validate {shape: number[], data: Uint8Array} -> js.CopyBytesToGo ->
//   Tensor. Never blocks in a callback; recovers panics; releases every
//   js.Func on every terminal path; ctx cancellation abandons the promise
//   (maps ctx to an AbortSignal passed to the runner when it accepts one).
```

`main.go` exposes exactly one Promise-returning API to JS plus a config hook:

```js
__ktpInit({ detect: fn, recognize: fn, modelVersion: string }) -> Promise<void>
__ktpRecognize(pngOrJpegBytes: Uint8Array) -> Promise<string /* ktp.Result JSON */>
```

Rules: `__ktpRecognize` decodes with `image.Decode`, `ToTensor`, runs `pipeline.Run`, and resolves with the JSON of `ktp.Result`. It rejects only when the instance is not initialized or the call is abandoned by timeout; un-decodable input resolves with `FailedResult` (warning code `UNSUPPORTED_INPUT`), never a rejection. The `Pipeline` is built once at `__ktpInit` with the adapter's `jsDetector`/`jsRecognizer` and an explicit `stubDecoder` (returns no lines: all-missing partial output — the honest Phase 3 behavior until Phase 4); the decoder lives in `adapter.go` and is marked as the Phase 4 replacement point. One instance per worker, no resurrection (rule 7).

- [ ] **Step 1: Write failing native tests** for the pure helpers (shape validation, error mapping, timeout classification) in `bridge_native_test.go` / `adapter_native_test.go` — no `syscall/js` imports.
- [ ] **Step 2:** Run `go test ./cmd/wasm/` → FAIL (helpers undefined).
- [ ] **Step 3:** Implement `bridge.go`, `adapter.go`, rewrite `main.go`. Build check: `GOOS=js GOARCH=wasm go build ./cmd/wasm` and `GOOS=js GOARCH=wasm go vet ./cmd/wasm`.
- [ ] **Step 4:** Native suite green: `go test ./... && go vet ./...`; `gofmt -l cmd/wasm` empty.

### Task 4: Node-level WASM integration test for the production entry [sequential, after Task 3]

**Files:**
- Create: `packages/js/test/wasm-integration/runner.mjs`, `wasm-integration.test.mjs`, `README.md`
- Modify: `Makefile` (new target `test-wasm`)

**Interfaces — Produces:**
- `make test-wasm`: builds `dist/wasm/ktp-core.wasm` + `wasm_exec.js` (same as `build-wasm`), then runs `node --test packages/js/test/wasm-integration` with env `KTP_WASM`, `KTP_WASM_EXEC`.
- `runner.mjs` installs a fake JS runner (`detect`/`recognize` returning Promises over synthetic tensor payloads) and exercises the real production entry: init, one recognize over a tiny synthetic PNG fixture (`tests/fixtures/`), cancel, malformed-result rejection, timeout abandonment, and a `worker_threads` termination scenario. Asserts: result JSON parses, `meta.verification === "unverified"`, fields all present, statuses in contract; init-before-recognize enforced; malformed runner results reject with a message containing `malformed`.

- [ ] **Step 1: Write failing contract tests** (`wasm-integration.test.mjs`) against the documented `__ktpInit`/`__ktpRecognize` protocol.
- [ ] **Step 2:** Run `make test-wasm` → FAIL (entry not built / protocol mismatch).
- [ ] **Step 3:** Fix adapter/entry until green; record exact Go/Node versions and the command in the README.
- [ ] **Step 4:** Repeat 3×; `make test && make ci` still green.

### Task 5: TypeScript SDK — real createKtpOCR, worker, normalization, integrity [sequential, after Task 3 protocol is fixed; parallel with Task 4 once the protocol is agreed]

**Files:**
- Modify: `packages/js/src/createKtpOCR.ts` (rewrite), `packages/js/src/types.ts` (extend options only), `packages/js/src/index.ts`, `packages/js/src/README.md`
- Create: `packages/js/src/protocol.ts`, `packages/js/src/worker.ts`, `packages/js/src/normalizeInput.ts`, `packages/js/src/wasmLoader.ts`, `packages/js/src/ktpOcrImpl.ts`

**Interfaces — Produces:**

```ts
// types.ts — KtpOcrOptions gains:
//   wasmPath?: string;            // default '/wasm/' (self-hosted, no remote default)
//   wasmIntegrity?: { sha256?: string };  // optional SHA-256 of ktp-core.wasm
// KtpImageInput unchanged.

// protocol.ts — worker message protocol (typed):
//   { type: 'init' } -> { type: 'ready' } | { type: 'initError', error: {code,message} }
//   { type: 'recognize', id, buffer: ArrayBuffer } -> { type: 'result', id, result: KtpResult }
//     | { type: 'error', id, error: {code,message} }
//   { type: 'cancel', id }
//   { type: 'dispose' }  // worker terminates itself after cleanup

// normalizeInput.ts — normalizeInput(input: KtpImageInput): Promise<ImageData>
//   File/Blob -> createImageBitmap -> OffscreenCanvas getImageData;
//   ImageBitmap -> draw to OffscreenCanvas; HTMLCanvasElement -> getImageData
//   (main thread only; rejects with KtpUnsupportedInputError for zero-size,
//   non-image blobs, and cross-origin-tainted canvases).

// wasmLoader.ts — loadWasm(wasmPath, integrity):
//   fetch(`${wasmPath}wasm_exec.js`) as text for importScripts-style glue is
//   NOT used; the worker imports it via importScripts (classic worker).
//   fetch(`${wasmPath}ktp-core.wasm`); optional WebCrypto SHA-256 compare
//   (strict: mismatch -> KtpIntegrityError, fail closed; off: skip;
//   missing expected hash with integrity strict -> KtpInitError).

// worker.ts — classic worker entry:
//   importScripts(`${self.name ? '' : ''}` — wasmExecUrl passed at
//   construction); installs the PHASE 3 FAKE runner (same semantics as the
//   Node integration fake: synthetic detect/recognize Promises);
//   instantiate WebAssembly + Go; call __ktpInit; then serve the protocol
//   above. AbortSignal maps to {type:'cancel'} and Go ctx cancellation
//   (abandon semantics per rule 6).

// ktpOcrImpl.ts — class KtpOcrImpl implements KtpOcr:
//   initialize(): spawns the worker (worker: true, the only mode in Phase 3;
//   worker: false rejects with KtpInitError 'not supported in Phase 3'),
//   loads WASM in the worker, resolves on 'ready'.
//   recognize(input, {signal}): normalizeInput on the main thread, transfer
//   the ArrayBuffer, pending-promise map keyed by id, exactly-once
//   settlement, AbortSignal -> cancel message; rejects KtpDisposedError
//   after dispose; rejects with the mapped error class from the worker.
//   dispose(): idempotent, terminates the worker, rejects all pending
//   recognize() promises with KtpDisposedError.
// createKtpOCR(options) = new KtpOcrImpl(options).initialize()
```

Error mapping: worker error codes `INIT`→`KtpInitError`, `MODEL_LOAD`→`KtpModelLoadError`, `INTEGRITY`→`KtpIntegrityError`, `UNSUPPORTED_INPUT`→`KtpUnsupportedInputError`, `RECOGNITION`→`KtpRecognitionError`, `DISPOSED`→`KtpDisposedError` (existing classes, no new ones unless a case has no home).

- [ ] **Step 1: Write failing Vitest tests** in `packages/js/test/` (new files: `createKtpOCR.test.ts`, `normalizeInput.test.ts`, `protocol.test.ts`, `wasmLoader.test.ts`): happy path with a stubbed worker (mock `globalThis.Worker`), input normalization edge cases, integrity strict/off/missing-hash, abort before/during recognize, dispose semantics, error-code mapping.
- [ ] **Step 2:** Run `pnpm --filter @internal/ktp-ocr test` → FAIL.
- [ ] **Step 3:** Implement the five modules; keep `createKtpOCR` the only public constructor; update `index.ts` exports if new public types were added.
- [ ] **Step 4:** `pnpm --filter @internal/ktp-ocr test && pnpm exec biome check packages/js && pnpm run build-js` (or `pnpm --filter @internal/ktp-ocr exec tsc -p tsconfig.build.json`) all green.

### Task 6: Real-browser Worker integration test [sequential, after Tasks 4 and 5]

**Files:**
- Create: `packages/js/test/browser/index.html`, `browser-worker.mjs`, `browser-server.mjs`, `browser-run.mjs`, `README.md`
- Modify: `Makefile` (new target `test-wasm-browser-core`, distinct from the spike's `test-wasm-browser`)

**Interfaces — Produces:**
- Reuses the spike's proven approach: Node built-ins static server on 127.0.0.1 (correct `application/wasm` MIME), a static page that runs the *production* SDK (built `packages/js/dist` + `dist/wasm`) in a real Web Worker with the fake runner, and an unattended driver that launches the already-installed Chrome headless shell (`SPIKE_BROWSER_BIN`-style override, env `KTP_BROWSER_BIN`), waits for the page's JSON report, exits nonzero on failure.
- Probes: init ready; one recognize end-to-end (synthetic fixture) returning a contract-valid `KtpResult`; abort during recognize; dispose terminates the worker and a later recognize rejects `KtpDisposedError`; worker termination mid-call and a fresh worker serving afterwards; main-thread responsiveness window (rAF/timer drift) while the worker runs.

- [ ] **Step 1: Write the page + driver with failing assertions** derived from the protocol contract.
- [ ] **Step 2:** Run `make test-wasm-browser-core` → FAIL (SDK not wired).
- [ ] **Step 3:** Wire the built SDK; record the browser/version/environment verbatim in the README; label the evidence "HeadlessChrome only; Safari/Firefox untested".
- [ ] **Step 4:** 3 consecutive green runs; `make ci` still green.

### Task 7: Memory lifecycle checks and WASM size re-measurement [parallel with Task 6, after Task 4]

**Files:**
- Modify: `cmd/wasm/README.md` (size table + memory notes)
- Create: `packages/js/test/wasm-integration/memory.test.mjs` (or extend `wasm-integration.test.mjs`)

**Interfaces — Produces:**
- Lifecycle checks over the production entry in Node: repeated recognizes (e.g. 25×) with the fake runner show no tracked-callback growth (count `js.Func` via a counting wrapper or infer from repeated-call stability); dispose path releases; retained JS results stay JS-side (documented limitation from spike Task 5).
- WASM size table in `cmd/wasm/README.md`: raw and gzip'd size of the spike wasm vs the production entry (same Go version, same machine, same command), with an honest region note (pipeline + image + parser + validation + adapter + runtime overhead; no byte-level attribution claim beyond "whole-binary delta").

- [ ] **Step 1: Write failing lifecycle test** (callback count returns to baseline after N calls; no growth after dispose).
- [ ] **Step 2:** Run → capture behavior; fix adapter leaks if any (this is the regression gate for rule 5).
- [ ] **Step 3:** Measure sizes; record command, versions, and numbers verbatim. No budget claims (ADR-0002 stays measure-first).
- [ ] **Step 4:** `make test-wasm && go test ./...` green.

### Task 8: Documentation update and final verification sweep [sequential, last]

**Files:**
- Modify: `docs/ARCHITECTURE.md` (Phase 3 status: pipeline + adapter + SDK implemented; fake runner; real OCR still Phase 4)
- Modify: `cmd/wasm/README.md`, `internal/pipeline/README.md`, `packages/js/src/README.md`, `docs/SECURITY.md` (worker + integrity mechanics now real), `docs/OPEN-DECISIONS.md` (nothing new resolved; note Safari/Firefox untested)
- Modify: root `Makefile` docs/help text for the new targets

**Interfaces — Produces:**
- Every doc statement is honest: fake inference runner, no models, Node + HeadlessChrome evidence only, partial extraction only, no verdicts, `dummy-sample-ktp/` untouched.
- Full sweep: `make check && make lint && make test && make test-wasm && make test-wasm-browser-core && make build` all exit 0.

- [ ] **Step 1:** Update the docs listed above; remove "Filled in Phase 3" placeholders.
- [ ] **Step 2:** Run the full sweep; fix findings (max 2 repair rounds, then stop and report the blocking assumption).
- [ ] **Step 3:** Self-review (below) and hand the plan's outcomes to the coordinator for path-scoped commits.

## Self-review

- **Spec coverage:** pipeline orchestration (spec §5) — Task 2; one Promise API + adapter rules (§5, ADR-0001 addendum) — Task 3; SDK surface and input types (§7) — Task 5; integrity/CSP/worker/dispose mechanics (§8) — Tasks 5–6; phased plan §10 Phase 3 items — Tasks 2–7; result contract §6 enforced by Task 2 tests and contract-valid outputs in Tasks 4/6. Covered.
- **Failure modes the spec implies and where they are tested:** malformed runner results → Task 3 Step 1 + Task 4; worker termination mid-call → Task 4 (Node) + Task 6 (browser); cancel/dispose races → Tasks 4, 5, 6; integrity mismatch fail-closed → Task 5; zero-size/tainted input → Task 5; `js.Func` leak across repeated calls → Task 7; wasm size regression → Task 7. No known gap left without a test.
- **Parallelism:** Task 1 ∥ Task 2 (docs vs Go, no shared files). Task 5 ∥ Task 4 after the protocol in Task 3 is fixed (protocol.ts is the shared contract; freeze it at Task 3 review). Task 7 ∥ Task 6 after Task 4 (both extend `wasm-integration` area — coordinate: Task 7 may extend `wasm-integration.test.mjs`, Task 6 creates `packages/js/test/browser/`; no shared files). Task 8 last, sequential.
- **Shared files to coordinate:** `Makefile` (Tasks 4, 6, 8 — merge sequentially); `packages/js/src/types.ts` (Task 5 only); `docs/*` (Tasks 1 and 8 touch disjoint sections except `docs/ARCHITECTURE.md` — Task 1 touches only the pipeline-ownership section, Task 8 the status sections).
- **Throwaway discipline:** nothing in `cmd/wasm/spike/` or `packages/js/test/wasm-spike/` is modified or deleted by this plan; the spike targets keep working; promotion is rewrite-into-new-files (Task 3, Task 6).
- **Honesty guardrails:** no model/OCR claims anywhere; browser evidence limited to HeadlessChrome; WASM size reported without budgets; all docs keep "unverified" and no-verdict wording.

## Verification commands (whole plan)

```sh
go vet ./... && go test ./...
gofmt -l cmd/wasm internal/pipeline
GOOS=js GOARCH=wasm go build ./cmd/wasm && GOOS=js GOARCH=wasm go vet ./cmd/wasm
make check && make lint && make test
make test-wasm && make test-wasm-browser-core
make build
node scripts/check-docs.mjs
```
