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
`sizeBytes`, `license`, `inputSpec`, `outputSpec`, and an optional
`provenance` object (source, license URL, watermark status, training-data
notes). The manifest is the single source of truth.

## Corner model (Task 7, tilted-photo alignment)

The DocAligner lcnet100 fp32 corner entry `docaligner-lcnet100-corners`
was added on 2026-12-15:

- Weights: official DocsaidLab release 1.1.1
  (`lcnet100_h_e_bifpn_256_fp32.onnx`, 4,767,987 bytes), verified by
  actual download; SHA-256
  `f4117b786e3a18470f3865c93f3c2bd69d9b998edd60f385574a5c665e79594e`.
- Tensor contract: input `[1,3,256,256]` RGB float32 in [0,1] (`img`),
  output corner heatmap `[1,4,128,128]` (`heatmap`, TL,TR,BR,BL order).
  The Sigmoid is inside the graph.
- License: Apache-2.0 per https://docsaid.org/en/licensing. Attribution
  ships as `packages/models/NOTICE.md` and the full license text in
  `packages/models/THIRD-PARTY-NOTICES`.
- Provenance (in the manifest `provenance` block): watermark status is
  **belum dikonfirmasi pemilik** (unconfirmed); the training data is a
  mixed corpus including MIDV-500/2019/2020 whose licenses are
  unverified, so the **MIDV data-license risk is belum disign-off**. No
  sign-off is claimed anywhere; publishing `ktp-go-models` stays locked
  until the owner signs off (see `docs/OPEN-DECISIONS.md`).
- No int8 `corners.onnx` from ktp-kit is used and no ktp-kit code is
  copied.

## Spike entries (Phase 4)

Two spike entries exist: `pp-ocrv6-det-small` (detection) and
`pp-ocrv6-rec-small` (recognition), both RapidOCR v3.10.0 ONNX
PP-OCRv6 small, downloaded from the pinned ModelScope URLs and verified
by actual download against the SHA-256 digests in RapidOCR's
`default_models.yaml` (v3.10.0). Both are recorded as `Apache-2.0` by
repo inheritance; the per-file weights license is unverified and owner
sign-off remains open. No production model shipping until resolved.

Spike status (2026-12-11): these two entries were verified by actual
download (full SHA-256 + exact byte counts) and ran end to end through the
Go pipeline and ONNX Runtime Web (single-threaded WASM EP) on the
synthetic fixture only, in Node and HeadlessChrome. Synthetic-only
evidence; no accuracy claim; real KTP accuracy unmeasured. The entries are
spike-promotable but stay blocked on the license sign-off above.

## Hashing

SHA-256 is the integrity anchor:

- `scripts/fetch-models.mjs` verifies the hash after download and exits
  non-zero on mismatch; on mismatch nothing is written and an existing
  verified file is untouched. `--dry-run` prints the plan only.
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
- Phase 1 downloads nothing. The Phase 4 spike downloaded the two ONNX
  files into the gitignored `models/` tree only; binaries stay out of Git.
