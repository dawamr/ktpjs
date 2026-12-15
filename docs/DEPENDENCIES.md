# Dependencies

Every dependency carries a one-line justification, per the plan's Global
Constraints. All versions are exact-pinned (`^`/`~`/`latest` are banned and
enforced by `scripts/check-pins.mjs`, Task 7).

## Go toolchain

| Component                          | Version | Justification                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| ---------------------------------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Go (stdlib only, zero go.mod deps) | 1.27.5  | Standard compiler, `GOOS=js GOARCH=wasm`; pinned by `go.mod` (`go 1.27.5`, resolved by CI `setup-go` via `go-version-file`) and brew `go@1.27` locally. Bumped 2026-12-16 from 1.25.1: govulncheck on 1.25.1 found stdlib vulns; on 1.27.5: 0 findings. Note: `cmd/wasm/spike` (test-only probe) does not compile under 1.27 (stale `pipeline.Detector` signature, pre-existing); production `cmd/wasm` builds and vets clean under `GOOS=js GOARCH=wasm`. |
| govulncheck                        | 1.11.0  | Supply-chain scanner (`make audit`, CI weekly); installed by `scripts/install-tools.sh` from the pinned module version.                                                                                                                                                                                                                                                                                                                                    |

## Root

| Package        | Version | Justification                                                                                                                                                                  |
| -------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| @biomejs/biome | 2.6.10  | Formatter and linter for all TypeScript/JS in the repo (root `make lint`, `make fmt`); installed once at the root so every workspace package shares one config (`biome.json`). |
| vitest         | 5.1.2   | Root-level test runner (`vitest.config.ts`, root `pnpm test`); shared by every workspace package via the pnpm store.                                                           |

## packages/js (`ktp-go`)

| Package         | Version | Justification                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| --------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| typescript      | 7.0.2   | Compiles and type-checks the SDK surface (strict, `exactOptionalPropertyTypes`, `tsc --noEmit` proof for the Go fixture contract).                                                                                                                                                                                                                                                                                                                      |
| vitest          | 5.1.2   | Test runner for the SDK: contract, error and API-surface tests, including `expectTypeOf` type assertions.                                                                                                                                                                                                                                                                                                                                               |
| esbuild         | 0.28.2  | Build-time bundler: emits `dist/worker.js` as a self-contained classic script (IIFE) and `dist/index.js` as bundled ESM, so the built `dist/` loads in a real browser (`new Worker(new URL('./worker.js', import.meta.url))`) without consumer bundler config.                                                                                                                                                                                          |
| onnxruntime-web | 1.26.0  | Phase 4 model spike: runs the PP-OCRv6 det/rec forward passes inside the SDK worker (WASM EP, `numThreads = 1`, no WebGPU/threads). Exact-pinned; verified MIT license and WASM asset names `ort-wasm-simd-threaded.{mjs,wasm}` (plus `jsep`/`jspi`/`asyncify` variants) from the installed package. Build-time bundled devDependency only: the published SDK keeps zero external runtime installs; the `.wasm` assets are self-hosted (`ortWasmPath`). |

## packages/models (`ktp-go-models`)

Internal workspace package (never a dependency of any external project yet;
`ktp-go` will wire it as an `optionalDependency` in a later task of the
easy-integration plan). It owns the model weights, the generated manifest and
the self-hosted ORT Web assets; weights and ORT assets are fetched/copied at
`prepack` and are gitignored, never published until the weight license is
approved (`docs/OPEN-DECISIONS.md`, decision 3).

| Package         | Version | Justification                                                                                                                                                                                                                                                                     |
| --------------- | ------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| typescript      | 7.0.2   | Compiles and type-checks the manifest export surface (`tsc -p tsconfig.build.json`), same pinned compiler as the rest of the workspace.                                                                                                                                           |
| vitest          | 5.1.2   | Test runner for the manifest tests (schema, hashes, `resolveAssetPath`), shared via the root store.                                                                                                                                                                               |
| onnxruntime-web | 1.26.0  | Source of the ORT Web assets shipped with the models package (`ort-wasm-simd-threaded.{mjs,wasm}`, the exact pair the existing HeadlessChrome ORT E2E loads; non-JSEP build, WASM EP only). Exact-pinned; devDependency used only by `scripts/prepare-assets.mjs` to copy assets. |

## examples/react (`@internal/example-react`)

| Package              | Version | Justification                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| -------------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| react                | 19.3.1  | Runtime for the manual-test example (`examples/react`): renders the file picker, review form and result state. Dev-only package, never published.                                                                                                                                                                                                                                                                                                                                    |
| react-dom            | 19.3.1  | DOM renderer for the React example; pinned to the same exact version as `react`.                                                                                                                                                                                                                                                                                                                                                                                                     |
| @vitejs/plugin-react | 6.3.1   | Dev/build integration for React (JSX transform, refresh) in the example's Vite config.                                                                                                                                                                                                                                                                                                                                                                                               |
| vite                 | 8.4.2   | Dev server + production bundler for the example; serves `.wasm` as `application/wasm` and keeps the SDK out of dep optimization so its module worker URL resolves (`optimizeDeps.exclude`).                                                                                                                                                                                                                                                                                          |
| typescript           | 7.0.2   | `tsc --noEmit` typecheck of the example against the SDK's published types, same pinned compiler as `packages/js`.                                                                                                                                                                                                                                                                                                                                                                    |
| vitest               | 5.1.2   | Unit tests for the example's pure helpers (confidence formatting, reviewed-JSON builder, error descriptions); same pinned runner as the rest of the workspace.                                                                                                                                                                                                                                                                                                                       |
| @types/react         | 19.3.3  | TypeScript declarations for `react` in the example (`tsc --noEmit` typecheck).                                                                                                                                                                                                                                                                                                                                                                                                       |
| @types/react-dom     | 19.3.0  | TypeScript declarations for `react-dom/client` in the example.                                                                                                                                                                                                                                                                                                                                                                                                                       |
| ktp-kit              | 0.4.2   | Opt-in side-by-side comparison in the example app (`examples/react` Compare mode): runs the same image through ktp-kit's independent KTP OCR and shows field agreement. Apache-2.0; exact-pinned; devDependency of the example only, never imported by `packages/js` or any Go code, so it never enters the SDK bundle. Its browser assets are self-hosted (copied from the npm package, no download-time network) and loaded via dynamic import only when the user enables Compare. |

All are devDependencies except `react`/`react-dom`, which the example app needs at runtime. The example depends on the workspace SDK via `ktp-go` (`workspace:*`).

`onnxruntime-web` 1.26.0 is a Phase 4 spike dependency: it ran the real
det/rec forward passes in Node and HeadlessChrome only (Safari/Firefox
untested). Staying on the pinned version through production promotion is
pending the spike review; no other changes to the runtime dependency set.
`packages/models` ships the two ORT assets the browser E2E proves are loaded
(`ort-wasm-simd-threaded.mjs`/`.wasm`, non-JSEP: WebGPU out of scope,
`numThreads = 1`); the other glue variants stay in
the npm package and are not copied.

## DocAligner lcnet100 corner weights (Task 7, tilted-photo alignment)

The official DocsaidLab lcnet100 fp32 ONNX release 1.1.1
(`lcnet100_h_e_bifpn_256_fp32.onnx`, 4,767,987 bytes) is the corner-detection
model. It is not an npm dependency: the weights are fetched at `prepack` from
the pinned GitHub release URL and SHA-256-verified
(`f4117b786e3a18470f3865c93f3c2bd69d9b998edd60f385574a5c665e79594e`), the
same fail-closed path as the PP-OCRv6 weights. Attribution: Apache-2.0,
`packages/models/NOTICE.md` + `THIRD-PARTY-NOTICES`; the MIDV training-data
license risk and the unconfirmed watermark status stay open (owner sign-off
required before `ktp-go-models` publishes; see `docs/OPEN-DECISIONS.md`).
