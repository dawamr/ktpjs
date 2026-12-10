# Dependencies

Every dependency carries a one-line justification, per the plan's Global
Constraints. All versions are exact-pinned (`^`/`~`/`latest` are banned and
enforced by `scripts/check-pins.mjs`, Task 7).

## Root

(none yet; Task 5 adds build tooling here)

## packages/js (`@internal/ktp-ocr`)

| Package | Version | Justification |
| --- | --- | --- |
| typescript | 7.0.2 | Compiles and type-checks the SDK surface (strict, `exactOptionalPropertyTypes`, `tsc --noEmit` proof for the Go fixture contract). |
| vitest | 5.1.2 | Test runner for the SDK: contract, error and API-surface tests, including `expectTypeOf` type assertions. |

All are devDependencies. The SDK has zero runtime dependencies.
