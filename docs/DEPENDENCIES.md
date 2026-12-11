# Dependencies

Every dependency carries a one-line justification, per the plan's Global
Constraints. All versions are exact-pinned (`^`/`~`/`latest` are banned and
enforced by `scripts/check-pins.mjs`, Task 7).

## Root

| Package        | Version | Justification                                                                                                                                                                  |
| -------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| @biomejs/biome | 2.6.10  | Formatter and linter for all TypeScript/JS in the repo (root `make lint`, `make fmt`); installed once at the root so every workspace package shares one config (`biome.json`). |
| vitest         | 5.1.2   | Root-level test runner (`vitest.config.ts`, root `pnpm test`); shared by every workspace package via the pnpm store.                                                           |

## packages/js (`@internal/ktp-ocr`)

| Package         | Version | Justification                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| --------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| typescript      | 7.0.2   | Compiles and type-checks the SDK surface (strict, `exactOptionalPropertyTypes`, `tsc --noEmit` proof for the Go fixture contract).                                                                                                                                                                                                                                                                                                                      |
| vitest          | 5.1.2   | Test runner for the SDK: contract, error and API-surface tests, including `expectTypeOf` type assertions.                                                                                                                                                                                                                                                                                                                                               |
| esbuild         | 0.28.2  | Build-time bundler: emits `dist/worker.js` as a self-contained classic script (IIFE) and `dist/index.js` as bundled ESM, so the built `dist/` loads in a real browser (`new Worker(new URL('./worker.js', import.meta.url))`) without consumer bundler config.                                                                                                                                                                                          |
| onnxruntime-web | 1.26.0  | Phase 4 model spike: runs the PP-OCRv6 det/rec forward passes inside the SDK worker (WASM EP, `numThreads = 1`, no WebGPU/threads). Exact-pinned; verified MIT license and WASM asset names `ort-wasm-simd-threaded.{mjs,wasm}` (plus `jsep`/`jspi`/`asyncify` variants) from the installed package. Build-time bundled devDependency only: the published SDK keeps zero external runtime installs; the `.wasm` assets are self-hosted (`ortWasmPath`). |

## examples/react (`@internal/example-react`)

| Package              | Version | Justification                                                                                                                                                                               |
| -------------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| react                | 19.3.1  | Runtime for the manual-test example (`examples/react`): renders the file picker, review form and result state. Dev-only package, never published.                                           |
| react-dom            | 19.3.1  | DOM renderer for the React example; pinned to the same exact version as `react`.                                                                                                            |
| @vitejs/plugin-react | 6.3.1   | Dev/build integration for React (JSX transform, refresh) in the example's Vite config.                                                                                                      |
| vite                 | 8.4.2   | Dev server + production bundler for the example; serves `.wasm` as `application/wasm` and keeps the SDK out of dep optimization so its module worker URL resolves (`optimizeDeps.exclude`). |
| typescript           | 7.0.2   | `tsc --noEmit` typecheck of the example against the SDK's published types, same pinned compiler as `packages/js`.                                                                           |
| vitest               | 5.1.2   | Unit tests for the example's pure helpers (confidence formatting, reviewed-JSON builder, error descriptions); same pinned runner as the rest of the workspace.                              |
| @types/react         | 19.3.3  | TypeScript declarations for `react` in the example (`tsc --noEmit` typecheck).                                                                                                              |
| @types/react-dom     | 19.3.0  | TypeScript declarations for `react-dom/client` in the example.                                                                                                                              |

All are devDependencies except `react`/`react-dom`, which the example app needs at runtime. The example depends on the workspace SDK via `@internal/ktp-ocr` (`workspace:*`).

`onnxruntime-web` 1.26.0 is a Phase 4 spike dependency: it ran the real
det/rec forward passes in Node and HeadlessChrome only (Safari/Firefox
untested). Staying on the pinned version through production promotion is
pending the spike review; no other changes to the runtime dependency set.
