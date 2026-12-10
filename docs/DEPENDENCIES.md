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

| Package    | Version | Justification                                                                                                                                                                                                                                                  |
| ---------- | ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| typescript | 7.0.2   | Compiles and type-checks the SDK surface (strict, `exactOptionalPropertyTypes`, `tsc --noEmit` proof for the Go fixture contract).                                                                                                                             |
| vitest     | 5.1.2   | Test runner for the SDK: contract, error and API-surface tests, including `expectTypeOf` type assertions.                                                                                                                                                      |
| esbuild    | 0.28.2  | Build-time bundler: emits `dist/worker.js` as a self-contained classic script (IIFE) and `dist/index.js` as bundled ESM, so the built `dist/` loads in a real browser (`new Worker(new URL('./worker.js', import.meta.url))`) without consumer bundler config. |

All are devDependencies. The SDK has zero runtime dependencies.
