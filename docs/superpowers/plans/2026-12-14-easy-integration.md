# Easy Integration: Two-Package SDK with Bundled-Model Default Plan
> **For agentic workers:** Execute tasks in order unless marked parallel. Use TDD. Each task is independently reviewable; do not commit (the coordinator commits). Do not publish, push, or touch product code outside each task's Files list.
**Goal:** Implement the approved easy-integration design (two packages, revision of 2026-12-14): `packages/js` stays as npm `ktp-go` with its 0.1.x explicit API intact (no rename, no breaking change), gains zero-config `createKtpOCR()` with `base: '/ktp-go/'`, hashes pinned from the model manifest, strict integrity by default, clear errors when assets are missing, and the idempotent CLI `npx ktp-go assets [dir]`. Add `packages/models` as `@coffee-dev/models` (det/rec weights, manifest hashes, ORT Web assets; fetched at `prepack` with verification, gitignored, never published until weight license sign-off) wired as an `optionalDependency` of `ktp-go` so `npm i ktp-go --omit=optional` is the supported no-model path. Migrate `examples/react` to the new call, document the Laravel Inertia path, add the two-package release matrix with an explicit license lock, and keep `make check` green.
**Architecture:** Two npm packages from one pnpm workspace. `ktp-go` (`packages/js`) keeps its current source, build, and explicit `createKtpOCR(options)` API; the no-argument call resolves the default asset layout (`base: '/ktp-go/'`) from the installed `@coffee-dev/models` manifest and fails with an actionable error when the package is absent and `models` was not given. `@coffee-dev/models` (`packages/models`) owns the model manifest (built from the tracked `models/manifest.json`), the ORT Web assets, and a `prepack` script that runs `scripts/fetch-models.mjs` with SHA-256 verification; fetched binaries never enter Git. All runtime asset fetches stay same-origin under `base` with `redirect: 'error'` and SHA-256 verification.
**Tech Stack:** TypeScript 7.0.2, Vitest 5.1.2, Biome (repo lint/format), Node built-ins only in scripts and the CLI, `onnxruntime-web` 1.26.0 (unchanged pin; now shipped as assets of `@coffee-dev/models`), pnpm workspace, GitHub Actions with npm Trusted Publishing. No new dependency.
**Spec:** `docs/superpowers/specs/2026-12-14-easy-integration-design.md` (revised two-package version: Paket, API, CLI, Kesalahan yang jelas, Dokumentasi, Migrasi dan rilis).
## Global Constraints
- `packages/js` is NOT renamed and `ktp-go` is NOT broken: the 0.1.x explicit API (`modelPath`, `models`, `wasmPath`, `integrity`, `wasmIntegrity`, `signal`) keeps working. The new no-options call is additive.
- Two packages only: `ktp-go` (existing `packages/js`) and `@coffee-dev/models` (new `packages/models`). No `ktp-go-core`, no thin wrapper package.
- `@coffee-dev/models` is an `optionalDependency` of `ktp-go` (workspace pin `workspace:*` in the repo; on npm, a version range that matches the synchronized release).
- Model weights never enter Git. Only `models/manifest.json` is tracked. `packages/models` fetches weights at `prepack` via `scripts/fetch-models.mjs`; the fetched directory is gitignored.
- `@coffee-dev/models` must NOT be published until the per-file weights license is owner-signed-off (`docs/OPEN-DECISIONS.md` decision 3). The release workflow must encode this lock explicitly. `ktp-go` may publish without the model package installed.
- Scope `@coffee-dev` on npm must be owned by the owner (npm org `coffee-dev`) before the model package can publish. Record as a prerequisite, not something this plan can do.
- Runtime privacy rules unchanged: `redirect: 'error'`, SHA-256 strict by default, no third-party host contact, no telemetry, no auto-persist.
- Result stays `unverified`; no accuracy claim. Synthetic fixtures only; `dummy-sample-ktp/` is never read, copied, or printed.
- No commit in this plan; the coordinator commits path-scoped.
## Review Focus
1. **0.1.x compatibility:** every existing explicit-options call keeps identical behavior; existing tests pass unchanged. Tests in Task 2 and Task 3.
2. **Missing-package error path:** `@coffee-dev/models` absent + no `models` option produces a clear, actionable error (never a raw module-not-found or undefined deref), both at import time and at `createKtpOCR()` call time. Tests in Task 3.
3. **CLI idempotence and failure modes:** second run is a no-op; missing model package exits non-zero with a clear message; partial/corrupt target files are re-copied, not trusted. Tests in Task 4.
4. **Asset-serving failure diagnostics:** HTML or 404 responses produce errors naming the URL and suggesting `npx ktp-go assets` and checking `base`. Tests in Task 3.
5. **Release lock correctness:** the workflow proves `@coffee-dev/models` cannot publish while the license is unapproved, without accidentally also locking `ktp-go`. Review in Task 7.
6. **Workspace consistency after adding the package:** pins, filters, examples, and docs stay green (`make check`). Tasks 5, 6, 8.
---
### Task 1: `@coffee-dev/models` package skeleton and manifest export [sequential]
**Files:**
- Create: `packages/models/package.json`, `packages/models/README.md`, `packages/models/LICENSE` (copy of repo Apache-2.0; weights license stated as unverified, not asserted)
- Create: `packages/models/src/index.ts`, `packages/models/src/manifest.ts`, `packages/models/test/manifest.test.ts`
- Create: `packages/models/scripts/build-manifest.mjs`, `packages/models/scripts/prepare-assets.mjs` (prepack: fetch + verify + stage assets)
- Create: `packages/models/.gitignore` (ignores `assets/`)
- Modify: `pnpm-workspace.yaml` (already covers `packages/*`; verify only), `pnpm-lock.yaml` (regenerate)
- Modify: `docs/DEPENDENCIES.md` (record `@coffee-dev/models` as an internal workspace package and the ORT asset shipping change)
**Builder note (flagged by coordinator):** the generated `manifest.ts` embeds the `ktp-core.wasm` SHA-256, but the WASM is built from Go and shipped inside `ktp-go`. A committed hash can drift from a rebuilt WASM. Decide in Step 3 between (a) generating `manifest.ts` at `prepack` only (not committed) or (b) keeping the WASM hash in `ktp-go`'s own build output and having `defaultAssets.ts` read it from there. Prefer (b) if it keeps the two packages decoupled; record the choice and its test.

**Interfaces — Produces:**
- `packages/models/package.json`: `"name": "@coffee-dev/models"`, `"version"` equal to `packages/js` version (synchronized releases), `"type": "module"`, `"exports"` pointing at `dist/index.js` + `dist/index.d.ts`, `"files": ["dist", "assets", "README.md", "LICENSE"]`, `"scripts": { "prepack": "node scripts/prepare-assets.mjs && node scripts/build-manifest.mjs && npm run build" }`, `publishConfig.access: public`, engines `node >=20`.
- `packages/models/src/manifest.ts` exports:
  - `interface ModelAsset { id: string; kind: 'detection' | 'recognition'; file: string; sha256: string; sizeBytes: number }`
  - `interface ModelsManifest { schemaVersion: 1; base: string; wasm: { file: string; sha256: string }; ort: { dir: string; files: string[] }; models: ModelAsset[] }`
  - `export const MODELS_MANIFEST: ModelsManifest` (generated, committed).
  - `export const DEFAULT_BASE = '/ktp-go/'`.
- `packages/models/src/index.ts` re-exports `MODELS_MANIFEST`, `DEFAULT_BASE`, and `resolveAssetPath(asset: ModelAsset): string` returning `${DEFAULT_BASE}${asset.kind}/${asset.file}`.
- `scripts/build-manifest.mjs` reads the tracked `models/manifest.json` plus the WASM hash (from `packages/js` built output or a recorded value; see Step 3) and writes `packages/models/src/manifest.ts`; deterministic output, run twice gives identical bytes.
- `scripts/prepare-assets.mjs` calls `scripts/fetch-models.mjs` with `--dest packages/models/assets` (weights) and copies ORT Web assets (the exact file names the current single-thread worker actually loads: read them from `onnxruntime-web/dist` and from the existing ORT E2E, do not assume; record them in `ort.files`) from the `onnxruntime-web` package into `packages/models/assets/ort/`; fails non-zero with a clear message when the fetch or hash verification fails.
- `.gitignore` covers `packages/models/assets/` entirely.
- [ ] **Step 1: Write failing tests** in `packages/models/test/manifest.test.ts`: `MODELS_MANIFEST.schemaVersion` is `1`; `base` is `/ktp-go/`; both manifest entries (`pp-ocrv6-det-small`, `pp-ocrv6-rec-small`) are present with 64-hex `sha256` and positive `sizeBytes` matching `models/manifest.json`; `resolveAssetPath` returns `/ktp-go/detection/PP-OCRv6_det_small.onnx` and the rec equivalent; `wasm.sha256` is a 64-hex string; `ort.files` equals the exact asset names recorded from the existing ORT E2E.
- [ ] **Step 2:** `pnpm --filter @coffee-dev/models test` → FAIL (missing module).
- [ ] **Step 3:** Implement `scripts/build-manifest.mjs` first (generating `manifest.ts` from tracked data + the WASM SHA-256). For the WASM hash, compute it from `dist/wasm/ktp-core.wasm` when present and fail with a clear "run `make build-wasm`" message when absent; record the computed value into the generated manifest. Then implement `src/manifest.ts` as the generated artifact and `src/index.ts`. Add `scripts/prepare-assets.mjs` (fetch + ORT copy, Node built-ins only, reuse the redirect/https rules by invoking `scripts/fetch-models.mjs` as a child process, not by copying its logic).
- [ ] **Step 4:** `pnpm --filter @coffee-dev/models test` → PASS; run `node scripts/build-manifest.mjs` twice and `git diff --exit-code packages/models/src/manifest.ts` confirms determinism; `git status --porcelain packages/models/assets` is empty (ignored).
- [ ] **Step 5:** `pnpm install --frozen-lockfile` after regeneration passes; `make check` → PASS (pins sees the new package with exact pins only).
---
### Task 2: `createKtpOCR()` without options in `ktp-go` [sequential; after Task 1]
**Files:**
- Modify: `packages/js/src/types.ts` (make `KtpOcrOptions` fields optional-safe for a no-options call; add `base?: string`)
- Modify: `packages/js/src/createKtpOCR.ts` (resolve defaults from `@coffee-dev/models` when no `models`/`modelPath` given)
- Create: `packages/js/src/defaultAssets.ts`, `packages/js/test/defaultAssets.test.ts`
- Modify: `packages/js/package.json` (add `"optionalDependencies": { "@coffee-dev/models": "workspace:*" }`, add `"bin": { "ktp-go": "./cli.mjs" }`)
- Modify: `packages/js/test/createKtpOCR.test.ts` (add zero-config cases; keep all existing tests untouched)
**Interfaces — Produces:**
- `createKtpOCR()` with zero arguments: uses `base: '/ktp-go/'`, `integrity: 'strict'`, the WASM and model file names + SHA-256 from `MODELS_MANIFEST`, and `models: { det, rec }` derived from the manifest. Equivalent to the explicit call a consumer would have written.
- `packages/js/src/defaultAssets.ts`:
  - `import { MODELS_MANIFEST, DEFAULT_BASE } from '@coffee-dev/models'` guarded so the import failure is caught and converted (dynamic import with try/catch; the package is optional, so it may be absent).
  - `export function defaultAssetsError(): KtpModelLoadError` returning the actionable error: "ktp-go: no models available. Install the model package (`npm i ktp-go`) or pass `models`/`modelPath` explicitly."
  - `export async function loadDefaultManifest(): Promise<ModelsManifest>` (throws `defaultAssetsError()` when the optional dependency is missing).
- `createKtpOCR(options?: KtpOcrOptions)` behavior:
  - When `options.models` OR `options.modelPath` is provided: existing explicit path, byte-for-byte unchanged behavior (including `wasmPath`, `wasmIntegrity`, `integrity` defaults).
  - When neither is provided: `loadDefaultManifest()`; `base = options.base ?? DEFAULT_BASE`; `modelPath = base`; `wasmPath = base`; `wasmIntegrity = { sha256: manifest.wasm.sha256 }`; `integrity = options.integrity ?? 'strict'`; `models = { det, rec }` from the manifest entries.
  - `base` is only honored in the no-explicit-models path; passing `base` together with `models` throws `KtpInitError` (they are contradictory).
- [ ] **Step 1: Write failing tests** in `packages/js/test/defaultAssets.test.ts` and new cases in `createKtpOCR.test.ts`: zero-config call resolves with the manifest's file names and hashes (assert the fetch URLs and the strict mode via the existing fetch-mocking helpers); missing optional dependency + no options rejects with the actionable message; `base` override changes the fetched URLs; `integrity: 'off'` disables checks; `base` + `models` together rejects with `KtpInitError`; existing explicit-options tests still pass unmodified.
- [ ] **Step 2:** `pnpm --filter ktp-go test` → FAIL for the new cases only; all pre-existing tests still PASS (this is the 0.1.x compatibility gate; if any existing test breaks, stop and fix the design, not the test).
- [ ] **Step 3:** Implement `defaultAssets.ts` and the option-merging logic in `createKtpOCR.ts`. The optional dependency is imported dynamically so its absence is a runtime condition, never a build-time failure.
- [ ] **Step 4:** `pnpm --filter ktp-go test` → PASS; `pnpm --filter ktp-go exec tsc --noEmit` → PASS; `make check` → PASS.
---
### Task 3: Clear asset-loading errors (HTML/404/missing package) [sequential; after Task 2]
**Files:**
- Modify: `packages/js/src/modelLoader.ts`, `packages/js/src/wasmLoader.ts` (error messages for HTML/404 responses)
- Modify: `packages/js/src/createKtpOCR.ts` (surface the suggestion once, at init)
- Modify: `packages/js/test/modelLoader.test.ts`, `packages/js/test/wasmLoader.test.ts`
**Interfaces — Produces:**
- Every asset fetch (`modelLoader.ts`, `wasmLoader.ts`) that receives a 404 or a non-OK response, or a response whose body is not the expected binary (HTML detection: first non-whitespace byte `<`, checked before hashing), throws `KtpModelLoadError` / `KtpInitError` whose message includes:
  - the exact URL requested,
  - the HTTP status (when present),
  - the hint: `run \`npx ktp-go assets\` to copy assets into your public directory and check the \`base\` option (default \`/ktp-go/\`)`.
- The zero-config path's missing-optional-dependency error (Task 2) names `@coffee-dev/models` explicitly and both fixes (`npm i ktp-go`, or explicit `models`).
- No change to success-path behavior or to existing integrity semantics.
- [ ] **Step 1: Write failing tests**: mock fetch returning (a) 404, (b) 200 with `text/html` content-type, (c) 200 with an HTML body and no content-type; assert the error message contains the URL, the status or `HTML`, and the `npx ktp-go assets` hint. Assert existing hash-mismatch and non-OK-status tests still produce their current error classes (message text may grow; class must not change).
- [ ] **Step 2:** `pnpm --filter ktp-go test` → FAIL for the new cases.
- [ ] **Step 3:** Implement the response inspection and message composition in both loaders; keep the hint string in one shared constant (`packages/js/src/assetErrors.ts`) used by both.
- [ ] **Step 4:** `pnpm --filter ktp-go test` → PASS; `pnpm --filter ktp-go exec tsc --noEmit` → PASS.
---
### Task 4: CLI `ktp-go assets [dir]` [sequential; after Task 1]
**Files:**
- Create: `packages/js/src/cli.mjs` (or `packages/js/cli.mjs` shipped via `bin`), `packages/js/test/cli.test.mjs`
- Modify: `packages/js/package.json` (`"bin": { "ktp-go": "./cli.mjs" }`; ensure `files` includes it; `dist` bundle must not shadow it)
**Interfaces — Produces:**
- `npx ktp-go assets [dir]` (default `public/ktp-go`):
  - resolves the installed `@coffee-dev/models` package (via `createRequire(import.meta.url).resolve('@coffee-dev/models/package.json')` from the CLI's own location, so it works when run from an app's `node_modules`);
  - copies, into `<dir>/`: `ktp-core.wasm` + `wasm_exec.js` (from the `ktp-go` package), `detection/<det file>`, `recognition/<rec file>`, `ort/<ort assets>` (from `@coffee-dev/models`), and `manifest.json` (the models manifest);
  - idempotent: for each target file, if it exists and its SHA-256 matches the source's, skip with a `skip` log line; otherwise copy (atomic: temp file + rename);
  - exits 0 with a summary (`copied N, skipped M`) when the model package is installed;
  - exits 1 with a clear message (`@coffee-dev/models is not installed; run \`npm i ktp-go\` (with models) or pass \`--omit=optional\` intentionally`) when the model package is absent;
  - Node built-ins only; no network at CLI time (assets come from installed packages, not downloads).
- [ ] **Step 1: Write failing tests** in `packages/js/test/cli.test.mjs` using a temp dir: first run copies all expected files with correct hashes; second run skips everything (no writes — assert mtimes unchanged or a spy); a pre-existing corrupted file is re-copied; missing model package (simulate by pointing resolution at an empty dir or mocking) exits 1 with the message; default target is `public/ktp-go` relative to cwd.
- [ ] **Step 2:** `pnpm --filter ktp-go exec vitest run test/cli.test.mjs` → FAIL.
- [ ] **Step 3:** Implement `cli.mjs` (Node built-ins only; argument parsing by hand, no dependency). Wire `"bin"` and `files` in `package.json`.
- [ ] **Step 4:** Tests PASS; end-to-end smoke in the workspace: `pnpm --filter ktp-go build && node packages/js/cli.mjs assets /tmp/ktp-cli-smoke` and verify the file set + hashes; run twice for idempotence. `make check` → PASS.
---
### Task 5: Migrate `examples/react` to the zero-config API [sequential; after Tasks 2 and 4]
**Files:**
- Modify: `examples/react/src/useKtpOcr.ts` (replace the manifest/config fetch + explicit options with `createKtpOCR()`)
- Modify: `examples/react/scripts/copy-assets.mjs` (copy into `public/ktp-go/` layout matching the CLI's output; or delegate to the CLI)
- Modify: `examples/react/src/App.tsx` (error hints mention `npx ktp-go assets`)
- Modify: `examples/react/README.md`
- Modify: `Makefile` (`example-react` targets unchanged in name; `build-js` filter unchanged — `ktp-go` name stays)
**Interfaces — Produces:**
- `useKtpOcr.ts` calls `createKtpOCR({ signal: controller.signal })` only; no `modelPath`, no `wasmPath`, no manifest fetch, no `config.json`.
- `copy-assets.mjs` produces exactly the layout the CLI and the default `base` expect (`public/ktp-go/{detection,recognition,ort,manifest.json,ktp-core.wasm,wasm_exec.js}`); prefer invoking `node ../../packages/js/cli.mjs public/ktp-go` over duplicating copy logic; keep the ktp-kit Compare assets logic as-is.
- The app's dev server and `vite build` serve `/ktp-go/*` from `public/` unchanged.
- [ ] **Step 1:** Update `copy-assets.mjs` first; run it; verify the output tree and hashes (`sha256sum` against the manifest).
- [ ] **Step 2:** Simplify `useKtpOcr.ts`; keep the StrictMode-safe abort/dispose structure exactly.
- [ ] **Step 3:** `pnpm --filter @internal/example-react test` → PASS; `pnpm --filter @internal/example-react build` → PASS; `make test-example-react` → PASS. Manual browser check is optional here (browser E2E is Task 6's concern); if a browser is available, `make example-react` and confirm init reaches `ready` with strict integrity.
- [ ] **Step 4:** `grep -rn "modelPath\|wasmPath\|config.json" examples/react/src` returns nothing.
---
### Task 6: Browser E2E over the new default path [sequential; after Task 5]
**Files:**
- Modify: `packages/js/test/browser/ort/ort-run.mjs` (or a new `default-path` driver) to serve assets under `/ktp-go/` and init with `createKtpOCR()` zero-config
- Modify: `Makefile` (if a new target is needed; prefer extending the existing `test-ort-browser`)
**Interfaces — Produces:**
- The existing HeadlessChrome ORT E2E drives the SDK through the new zero-config path: server serves `dist/ktp-go/` (produced by the CLI from installed packages) at `/ktp-go/`, the page calls `createKtpOCR()` with no options, and the run completes the same synthetic-fixture assertions as today (result contract valid, at least one line recognized; no accuracy claim).
- The 404/HTML error path gets one browser-level probe: a wrong `base` produces the actionable error message in-page.
- [ ] **Step 1:** Build the served asset tree with the Task 4 CLI; assert the tree matches the manifest before starting the browser.
- [ ] **Step 2:** Run `make test-ort-browser` → PASS with the new zero-config driver; record in the task notes that the evidence remains HeadlessChrome-only (Safari/Firefox untested).
- [ ] **Step 3:** Add the wrong-`base` probe; assert the page surfaces the `npx ktp-go assets` hint text; run again → PASS.
---
### Task 7: Release workflow: two-package matrix with license lock [sequential; after Tasks 1-4]
**Files:**
- Modify: `.github/workflows/release.yml`
- Modify: `docs/OPEN-DECISIONS.md` (decision 3: note the release lock mechanism; decision 5: update for `@coffee-dev` scope ownership prerequisite)
- Modify: `docs/DEVELOPMENT.md` (release section)
**Interfaces — Produces:**
- Tag `vX.Y.Z` must match BOTH package versions (`packages/js` and `packages/models`) — synchronized releases.
- Job `publish-core` (working-directory `packages/js`): existing steps (verify, tarball check for `.onnx`/`dummy-sample`, `npm publish --provenance --access public`) plus a `npm publish --dry-run` size gate (fail if the tarball exceeds a documented bound; record the observed size in the task notes rather than inventing a budget).
- Job `publish-models` (working-directory `packages/models`): runs the same verification, then a `npm publish --dry-run` size gate (documents the ~45-60 MB expectation; the dry-run also proves the registry accepts the size before any real publish is attempted), then an explicit license gate: `if [ "$MODELS_PUBLISH_APPROVED" != "true" ]; then echo "skipping @coffee-dev/models publish: weight license not approved (OPEN-DECISIONS #3)"; exit 0; fi` — a workflow-level guard that fails closed (the default is NOT approved) and is flipped only by an explicit repository variable/secret change after owner sign-off. While locked, the job logs the skip and exits 0 so `ktp-go` publishing is unaffected.
- Prerequisites recorded in the docs (not executable by this plan): the npm org `coffee-dev` is owned by the owner; `@coffee-dev/models` needs its own npm Trusted Publisher entry (GitHub `dawamr/ktpjs`, workflow `release.yml`) before it can publish.
- [ ] **Step 1:** Write the workflow change; validate YAML locally (`node -e` YAML parse or `actionlint` if available).
- [ ] **Step 2:** `npm publish --dry-run` in both packages; record sizes; confirm `@coffee-dev/models` tarball contains `assets/` + `dist/` and no git-only files.
- [ ] **Step 3:** Dry-run the lock logic locally by exporting `MODELS_PUBLISH_APPROVED` unset and `=false` (skip path) and `=true` (publish path would run; do NOT actually publish).
- [ ] **Step 4:** Update `docs/OPEN-DECISIONS.md` (#3 lock mechanism, #5 scope ownership) and `docs/DEVELOPMENT.md`; `make check` → PASS.
---
### Task 8: READMEs, docs, and repo consistency [sequential; after Tasks 2, 4, 5, 7]
**Files:**
- Modify: `packages/js/README.md` (installation, `npx ktp-go assets`, quick usage, Laravel Inertia section, no-model path, explicit-model path, 0.1.x compatibility note)
- Create: `packages/models/README.md` (what it contains, license status: weights unverified, prepack fetch, never published until sign-off)
- Modify: `docs/ARCHITECTURE.md`, `docs/DEVELOPMENT.md`, `docs/ROADMAP.md`, `docs/OPEN-DECISIONS.md` (as needed for the two-package layout)
- Modify: `.gitignore` (ensure `packages/models/assets/` ignored — Task 1 already adds the package-local one; the root file stays consistent)
**Interfaces — Produces:**
- `packages/js/README.md` Laravel Inertia section covers exactly: `.gitignore` entry `public/ktp-go/`; `"postinstall": "ktp-go assets"` (or `npx ktp-go assets`); Nginx cache-header snippet for `/ktp-go/` (long-lived immutable, since files are hash-verified); CSP note when using a custom CDN via `base` (connect-src/script-src for the CDN origin, WASM constraints).
- The no-model path is documented: `npm i ktp-go --omit=optional` + explicit `models`/`modelPath`.
- 0.1.x compatibility is stated explicitly: existing explicit-options code keeps working; only the zero-config call is new.
- [ ] **Step 1:** Write both READMEs; keep every factual claim verified (sizes, commands, file names come from the implemented tasks, not guesses).
- [ ] **Step 2:** Update the repo docs; `make check` → PASS (check-docs banned-phrases and required files stay satisfied; pins stays green).
- [ ] **Step 3:** `pnpm exec biome format --write docs/superpowers/plans/2026-12-14-easy-integration.md packages/js/README.md packages/models/README.md` then `make lint` → PASS.
- [ ] **Step 4:** Full gate: `make check lint test` → PASS; `pnpm -r build` → PASS.
