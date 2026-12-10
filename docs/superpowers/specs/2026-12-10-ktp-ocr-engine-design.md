# KTP OCR Engine — Design

Date: 2026-12-10 · Status: **Draft for review** · Scope of this document: the whole project, with Phase 1 (foundation) specified in detail.

Legend used throughout: **[Confirmed]** decided by the project owner · **[Proposed]** my call, open to review · **[Open]** unresolved, needs a decision or a spike.

## 1. Intent

An internal, reusable SDK that reads an Indonesian KTP photo **entirely in the user's browser** and returns structured, unverified field values for pre-filling forms. [Confirmed]

Primary workflow (KYC / form autofill across internal web apps): user captures or uploads a KTP → engine extracts fields → SDK returns structured data with per-field confidence and validation warnings → app pre-fills a form → **user reviews and corrects** → app sends the confirmed data to its own backend. [Confirmed]

Why it matters: images of identity documents must never leave the device, and the engine must be reusable across apps without each one re-solving OCR, parsing and privacy. The deliverable is a reusable SDK with a stable TypeScript API, not a one-off scanning app. [Confirmed]

## 2. Goals, non-goals, anti-goals

**Goals** [Confirmed]
- Browser-local processing; no backend, no telemetry, no image transmission, no automatic persistence.
- Go core (testable natively, compiled to WASM for the browser); TypeScript SDK as the only public surface.
- Replaceable models and replaceable inference runtime.
- Partial extraction: a field that fails never fails the document.
- Self-hostable, SHA-256-verifiable model assets; reproducible builds; pinned, auditable dependencies.

**Non-goals** [Confirmed]
- Identity verification, document authenticity/liveness/forgery detection, or any approve/reject decision.
- Camera UI inside the core SDK (camera capture is an optional separate layer).
- Writing an inference engine from scratch.
- Publishing to npm, downloading models, or implementing the full OCR pipeline in Phase 1.

**Anti-goals** (would be a failure even if it "works") [Confirmed]
- Any API, field name, doc sentence or default that lets a consumer treat output as verified identity, or that returns a pass/fail verdict.
- A document-level confidence that reads as proof of overall accuracy.
- Silent "fixing" of uncertain values.
- Model binaries in Git; hidden network calls at runtime.

## 3. Constraints

- Go 1.25 (standard compiler, `GOOS=js GOARCH=wasm`). [Confirmed]
- One Go module, no `go.work`. pnpm workspaces for JS. [Confirmed]
- Node.js: active LTS. **Finding:** per the official release schedule (nodejs/Release `schedule.json`, checked 2026-12-10) Node 26 "Lithium" entered LTS on 2026-10-28 and is now Active LTS; Node 24 is in Maintenance since 2026-10-20. So the baseline is **Node 26 LTS**, not "Current" as it was when the spec was written; pin exact version in `.nvmrc`/CI and `engines` range `>=26 <27`. Node 24 is the fallback if a dependency lacks 26 support. [Proposed — please confirm given your "not Current" requirement is now satisfied by 26]
- Tooling: Vitest, Biome, golangci-lint (not installed locally; version pinned and installed by `scripts/`). TinyGo not used. [Confirmed]
- Test data: synthetic or explicitly authorized only; never real KTPs in the repo. [Confirmed]
- Toolchain found locally: Go 1.25.1, Node 26.13, npm 11.20, pnpm 10.17.1, `wasm_exec.js` present in GOROOT. Not a git repo yet (see §12).

## 4. Approaches considered (pipeline ownership)

| | Description | Trade-off | Outcome |
|---|---|---|---|
| **B** | Go owns the pipeline; inference is behind Go `Detector`/`Recognizer` interfaces; a thin browser adapter implements them via ONNX Runtime Web | Pipeline logic in one language, natively testable, native build works, runtime swappable. Needs Go-WASM to await JS Promises | **Chosen — Accepted (2026-12-10)**: owner approved approach B for Phase 3 integration; fallback A remains documented |
| **A** | JS orchestrates; Go is a stateless function library (preprocess / postprocess / parse) | Simplest bridge; pipeline order in TS, native build can't run end-to-end, more boundary crossings | **Documented fallback** (remains documented under the accepted decision) |
| **C** | TS does image work and pipeline; Go parses text only | Smallest WASM; abandons "Go core" and native target, duplicates logic | Rejected |

## 5. Architecture [Proposed unless marked]

```
 App ──► @internal/ktp-ocr (TS SDK) ──► Worker (optional) ──► Go WASM core
                                                     │              │ calls interfaces
                                                     │              ▼
                                                     └──► adapter ──► ONNX Runtime Web
```

Layers:
- **Go core** (`pkg/ktp` public types; `internal/*` logic). Packages: `image` (decode/normalize/resize/tensor conversion), `detection` (document detection + alignment, text-box postprocessing), `recognition` (CTC decode), `parser` (text → KTP fields), `validation` (NIK structure, dates, region codes), `pipeline` (orchestration). Pipeline depends only on:
  ```go
  type Detector interface   { Detect(ctx context.Context, in Tensor) (Tensor, error) }
  type Recognizer interface { Recognize(ctx context.Context, in Tensor) (Tensor, error) }
  ```
  Exact method shapes, tensor type and batching are defined in Phase 1 as interface *contracts* and may change before any implementation exists; they are not frozen until the spike and a first benchmark. Pre/post-processing stays in Go; only the neural forward pass crosses the boundary. [Open: exact signatures]
- **Browser/WASM adapter** (`cmd/wasm`, build tag `js && wasm`): the *only* place `syscall/js` appears. Exposes one Promise-returning entry point to JS; implements `Detector`/`Recognizer` by calling a JS-provided runner. Never imported by native code.
- **Native build** (`cmd/native`, optional): runs the pipeline with fake or future real runtimes; used for tests and fixtures.
- **TS SDK** (`packages/js`): `createKtpOCR`, `initialize`, `recognize`, `dispose`; input normalization (File/Blob/ImageBitmap/HTMLCanvasElement → pixel buffer), WASM + ONNX init, worker management, model config, typed error classes. Does not expose Go or ORT objects. Camera helper lives in a separate optional entry point/package. [Confirmed]
- **Inference runtime** (ONNX Runtime Web): initialized by the SDK inside the worker, wrapped as a small TS `InferenceRunner` interface; replaceable without touching Go domain code.

Boundary rule: *no memory-copy optimisation* (typed-array layout, shared buffers, zero-copy) until interfaces exist and benchmarks show a cost. [Confirmed]

## 6. Result contract [Confirmed unless marked]

Fields in scope for the initial implementation: `nik`, `nama`, `tempatLahir`, `tanggalLahir`, `jenisKelamin`, `alamat`, `rtRw`, `kelurahan`, `kecamatan`, `agama`, `statusPerkawinan`, `pekerjaan`, `kewarganegaraan`, `berlakuHingga`. (`golonganDarah` stays optional/deferred; `provinsi`/`kota` are not in scope.)

```ts
type FieldStatus = 'ok' | 'missing' | 'unreadable' | 'invalid';

interface FieldResult {
  value: string | null;       // normalized; null unless status is 'ok' or 'invalid'
  raw: string | null;         // text as recognized, untouched
  confidence: number | null;  // 0..1, null when no meaningful score exists
  status: FieldStatus;
  warnings: Warning[];        // field-scoped
}
// missing    = field region/label not found
// unreadable = found but recognition too low-quality to produce text
// invalid    = text produced but fails structural/format validation (value kept, never silently altered)

interface KtpResult {
  fields: Record<KtpFieldName, FieldResult>;
  warnings: Warning[];                       // document-scoped
  meta: {
    status: 'complete' | 'partial' | 'failed'; // processing status, not identity status
    durationMs: number;
    modelVersion: string;
    verification: 'unverified';              // constant; always present
  };
}
```

Rules:
- A failed field never fails the document; `partial` is a normal outcome. `failed` means the pipeline could not run at all (e.g. no document found).
- Extraction failure (`missing`/`unreadable`) is distinct from structural validation failure (`invalid` + a `Warning` with a stable `code`).
- No document-level confidence number in v1. If one is later added it will be documented as an aggregation of per-field scores, not an accuracy guarantee. [Proposed: omit instead of ship misleading number; the spec's `confidence?` is superseded]
- Uncertain values are never auto-corrected; a suggested correction, if ever offered, is a separate `warning.suggestion`, not a replaced `value`. [Proposed]
- NIK validation: 16 digits, plausible region-code prefix, valid birth date (female day +40), compared with `tanggalLahir`/`jenisKelamin` as *consistency warnings*. Never described as proof of identity.
- Public API contains no function whose return value is a verdict.

## 7. Public SDK API [Proposed shape]

```ts
const ocr = await createKtpOCR({ worker: true, modelPath: '/models/', integrity: 'strict' });
const result = await ocr.recognize(file /* File | Blob | ImageBitmap | HTMLCanvasElement */);
ocr.dispose();
```
`createKtpOCR()` = construct + `initialize()`; `initialize()` is also callable explicitly for lazy setup. All async. Errors derive from `KtpOcrError` with specific subclasses (init, model-load, integrity-mismatch, unsupported-input, recognition, disposed). `recognize` supports `AbortSignal`. Package name `@internal/ktp-ocr` is a placeholder. [Open: real scope/name and registry]

## 8. Security and privacy [Confirmed requirements; mechanisms Proposed]

- Models and WASM are loaded only from configured, self-hosted paths; no default remote URL. SHA-256 manifest verified (WebCrypto) before a model is handed to the runtime; `strict` mode refuses on mismatch.
- No `eval`/dynamic code from remote origins; the SDK documents a CSP (`wasm-unsafe-eval`, `worker-src`, `connect-src 'self'`).
- Image buffers are held only for the duration of a call; no IndexedDB/localStorage/Cache API writes of images; model caching behavior documented (HTTP cache only, by the host app's headers).
- `dispose()` releases WASM memory references and terminates the worker; limits of JS memory zeroing documented honestly in `docs/SECURITY.md`.
- Pinned dependencies (lockfiles, exact versions), `pnpm audit`/`govulncheck` in CI, generated license inventory.
- Required docs: threat model, supply chain, WASM boundaries, model integrity, memory lifecycle, privacy guarantees, vulnerability management.

## 9. Models and distribution [Confirmed principles]

- PP-OCR is an *initial candidate*, not a dependency. Phase 4 evaluates whether general models plus KTP-specific alignment and field-region extraction are sufficient; recognizer stays replaceable.
- Binaries never in Git. `models/manifest.json` (id, version, URL, SHA-256, license, size, input/output spec) + a reproducible fetch script. Production hosts self-serve the files. Nothing is downloaded in Phase 1. [Confirmed]
- npm package ships only JS, `.d.ts`, WASM, runtime assets, docs. Models are separate artifacts.
- Model licenses are recorded in the manifest and in the license inventory. [Open: which model, license sign-off]

## 10. Phased plan

1. **Phase 1 – Foundation (this scope).**
   Repo layout; `go.mod` (Go 1.25); pnpm workspace; Node pin; Makefile (`test lint build build-wasm build-native build-js clean`); Biome/golangci-lint/Vitest config; CI skeleton; interface/contract stubs (Go types incl. `Detector`/`Recognizer`, TS `KtpResult` and error classes) *with compile-only checks and type tests, not behavior*; docs listed in the spec; four proposed ADRs; model manifest schema with no entries or binaries; `.gitignore`; license inventory script skeleton; roadmap and unresolved-decisions list. Deliverable ends with review.
2. **Phase 2 – Core foundation:** image input abstraction, preprocessing, field normalization, NIK/date/region validation, synthetic fixtures, parser on text input.
3. **Phase 3 – WASM integration:** *first* the async-bridge spike (goroutine lifecycle, Promise resolve/reject, callbacks, worker termination, deadlocks), decision recorded in ADR-0001 (B vs A); then WASM build, JS↔Go comms, memory lifecycle, worker integration.
4. **Phase 4 – OCR runtime:** ORT Web evaluation, model integration, detection/recognition, benchmarks on authorized data.
5. **Phase 5 – SDK:** public API, worker, model config, examples, browser integration tests.

Stop-and-review gate after Phase 1 and after the Phase 3 spike. [Confirmed]

## 11. ADRs to write in Phase 1 (status: Proposed)

Each has: context, decision, alternatives, consequences, unresolved risks, measurable revisit criteria.
1. **ADR-0001 Go↔ONNX Runtime Web integration and pipeline ownership** — B chosen, A fallback. Revisit if: spike shows deadlock/leak not resolvable, boundary overhead > X% of end-to-end latency, or adapter complexity exceeds JS orchestration. (X set from first benchmark.)
2. **ADR-0002 Standard Go vs TinyGo** — standard Go. Revisit if: gzip'd WASM exceeds an agreed budget or cold init exceeds an agreed budget on target devices, *measured*. [Open: budgets]
3. **ADR-0003 Model distribution and integrity** — manifest + SHA-256 + script; self-host; revisit on licensing change or integrity-mechanism failure.
4. **ADR-0004 Result contract and field-level confidence** — as §6; revisit when real recognizers show what confidence means per model.

## 12. Unresolved decisions (carried into the deliverable)

1. Exact `Detector`/`Recognizer` signatures and tensor type (after spike + benchmark).
2. WASM size and cold-start budgets; target browsers/devices (minimum browser matrix).
3. Which models, their licenses, and whether KTP-specific preprocessing suffices.
4. Authorized/synthetic test data source for accuracy fixtures.
5. Package scope/name and internal registry.
6. Source control: the directory is not a git repo; initialise git (and where it is hosted) — proposed: `git init` as part of Phase 1 with no remote. CI provider unspecified; proposed: GitHub Actions workflow file as a skeleton.
7. ORT Web execution provider strategy (WASM-SIMD/threads need cross-origin isolation; WebGPU optional).
8. License for the repo itself (internal/proprietary vs OSS) — `LICENSE` placeholder until decided.

## 12a. Calls made after the builder check [Proposed]

- **Layout and docs set** are those of the original project brief: `cmd/wasm`, `internal/{image,detection,recognition,parser,validation,pipeline}`, `pkg/ktp`, `packages/js/{src,test,examples}`, `models/{detection,recognition}` (manifest only), `examples/{vanilla,vue,react}`, `scripts`, `docs`, `tests`; plus `cmd/native`. Docs: README, CONTRIBUTING, `docs/{ARCHITECTURE,SECURITY,PRIVACY,OCR-PIPELINE,MODEL-MANAGEMENT,DEVELOPMENT}.md`, and `docs/adr/`.
- **Phase 1 B-scaffolding is minimal:** `Detector`/`Recognizer` use a bare placeholder `Tensor{Shape []int; Data []float32}` explicitly marked unstable in GoDoc and ADR-0001. No pipeline logic. If A wins, `internal/pipeline` shrinks and the interfaces remain the inference contract.
- **CI:** a template workflow file only (GitHub Actions); the same checks must run locally through `make`. The skeleton must be green locally. Linter and vuln-scanner install scripts pin versions and fetch from official release sources; network use is limited to dev/CI, never runtime.
- **Warnings:** `Warning = { code: string; message: string; field?: KtpFieldName; suggestion?: string }`. Initial codes are stable-by-convention and listed in ADR-0004 (e.g. `NIK_LENGTH`, `NIK_REGION_UNKNOWN`, `NIK_BIRTHDATE_INVALID`, `NIK_DOB_MISMATCH`, `NIK_GENDER_MISMATCH`, `FIELD_LOW_CONFIDENCE`); the set is expected to grow. Phase 1 type tests cover the shape only.
- **`failed` result:** all fields `missing`, `modelVersion` is the configured version or `"unknown"` if no model was loaded, plus a document warning explaining why.
- **Node rule:** pin Node 26 LTS; if a dependency blocks it, fall back to 24 via an ADR note, not silently.

- **Environment (default taken when the owner approved without answering):** browser matrix = evergreen Chrome/Edge/Safari/Firefox, minimum versions to be set from the first benchmark; WASM size and cold-start budgets = "measure first, then set" (ADR-0002); ONNX Runtime Web baseline = single-threaded WASM, threads/SIMD/WebGPU optional and requiring cross-origin isolation, which is not assumed.
- **Node 26 LTS** baseline accepted by approval to proceed.

**Status: approved by the project owner on 2026-12-10 ("oke, lanjut ke plan"), with the defaults above.**

## 13. Left to the builder

Directory-level details inside the spec's proposed layout, lint rule sets, Makefile internals, doc prose structure, test naming, CI job layout, and the compile-time shape of stubs, provided they honour the contracts above. The spec's `examples/vue` and `examples/react` (see §12a for the file set) are created as empty placeholders with READMEs in Phase 1 and filled in Phase 5.
