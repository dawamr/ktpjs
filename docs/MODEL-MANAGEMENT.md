# Model Management

How models are declared, verified and fetched. Phase 1 ships the manifest
schema and scripts only; nothing is downloaded and no binaries exist in the
repo.

## Manifest

`models/manifest.json` (validated by `models/manifest.schema.json`):

```json
{ "schemaVersion": 1, "models": [] }
```

Each entry carries: `id`, `kind` (`detection` | `recognition`), `version`,
`url` (https only), `file` (relative filename), `sha256` (64 hex),
`sizeBytes`, `license`, `inputSpec`, `outputSpec`. `models: []` today; the
manifest is the single source of truth.

## Hashing

SHA-256 is the integrity anchor:

- `scripts/fetch-models.mjs` verifies the hash after download and deletes the
  file plus exits non-zero on mismatch. `--dry-run` prints the plan only.
- The SDK verifies the hash with WebCrypto before handing a model to the
  runtime (Phase 4+); `integrity: 'strict'` refuses on mismatch.

## Self-hosting

Models load only from configured, self-hosted paths; there is no default
remote URL. Production hosts download once with
`node scripts/fetch-models.mjs` and serve `models/<kind>/<file>` from their
own origin. Nothing is fetched from a third party at runtime.

## Fetch script

```sh
node scripts/fetch-models.mjs --dry-run   # plan only, no network
node scripts/fetch-models.mjs             # downloads + verifies
node scripts/check-manifest.mjs           # validates manifest.json
```

## Rules

- Binaries never in Git (`models/**/*.onnx`, `models/**/*.bin` ignored).
- Model licenses are recorded per entry and in `docs/LICENSES.md`.
- PP-OCR is an initial candidate, not a dependency; the recognizer stays
  replaceable (spec §9). Which model and license is still open
  (`docs/OPEN-DECISIONS.md` once written).
- Phase 1 downloads nothing.
