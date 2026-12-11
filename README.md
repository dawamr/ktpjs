# KTP OCR Engine

An internal, reusable SDK that reads an Indonesian KTP photo **entirely in the
user's browser** and returns structured, unverified field values for pre-filling
forms. No backend, no telemetry, no image transmission, no automatic
persistence.

**Status: Phase 4 model spike complete (2026-12-11), pending the
stop-and-review gate.** The full OCR path is wired end to end: Go-native
preprocessing and parser (`internal/image`, `internal/parser`,
`internal/validation`), DB text-box postprocessing and crop/resize
(`internal/detection`), CTC decode (`internal/recognition`), pipeline
orchestration behind `Detector`/`Recognizer` (`internal/pipeline`), the
WASM bridge (`cmd/wasm`), and the TS SDK (`packages/js`) with ONNX
Runtime Web running PP-OCRv6 small det + rec (manifest-verified,
self-hosted, SHA-256-checked) inside the worker.

Honesty boundary: the spike's evidence is **synthetic-only** (`cmd/synthgen`
fictitious fixtures); there is **no accuracy claim** and real KTP accuracy
is unmeasured; evidence covers **Node and HeadlessChrome only**
(Safari/Firefox untested); models use **stock weights with the per-file
license sign-off still open**. Measurements and caveats (including the
~1.5 GB Node RSS note) live in `docs/research/phase4-measurements.md`.
What remains for production: remove the throwaway legacy fake-runner shim,
bilinear resize in recognition crops, rotated boxes, multi-line alamat,
KTP alignment, an authorized-data accuracy benchmark, model license
sign-off, Safari/Firefox validation, and threaded ORT. See
`docs/ROADMAP.md` and `docs/OPEN-DECISIONS.md`.

## Privacy stance

Images never leave the device. OCR output is unverified and NIK validation is
structural only: it never implies identity verification. The host app must let
the user review and correct every pre-filled field before submission. Details
in `docs/PRIVACY.md` and `docs/SECURITY.md`.

## Quick start

Prerequisites: Go 1.25, Node 26 (pinned in `.nvmrc`), pnpm 10.

```sh
pnpm install          # install JS devDependencies
make tools            # install pinned golangci-lint + govulncheck into .bin/
make test             # go test ./... + pnpm -r test
make lint             # golangci-lint run + biome check .
make build            # build-wasm + build-native + build-js
make check            # check-pins + check-manifest + check-docs
make clean            # remove dist/ and coverage/
```

`make help` lists all targets. `make build-wasm` writes
`dist/wasm/ktp-core.wasm` and copies `wasm_exec.js` next to it.

## Run the Phase 4 spike

Fetch the two verified models (into the gitignored `models/` tree), build,
and run the ORT pipeline end to end on the synthetic fixture:

```sh
node scripts/fetch-models.mjs   # download + verify PP-OCRv6 det/rec (ModelScope, download-time only)
make build                      # ktp-core.wasm + native + JS SDK
make test-ort-node              # Node E2E over the real ORT pipeline (synthetic fixture)
make test-ort-browser           # HeadlessChrome E2E, same pipeline in a real worker
```

`make measure-ort` re-runs the measurement harness and writes
`dist/measure/report.json` (gitignored). The spike is a wiring proof on
synthetic data only; see the honesty boundary above.

## Layout

| Path                                                                | Purpose                                                                                               |
| ------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `pkg/ktp`                                                           | Public Go result contract (fields, statuses, warnings).                                               |
| `internal/{image,detection,recognition,parser,validation,pipeline}` | Go logic packages; all implemented in Phases 2–4 (detection/recognition joined in the Phase 4 spike). |
| `cmd/wasm`                                                          | Browser adapter, build tag `js && wasm`; the only `syscall/js` user.                                  |
| `cmd/native`                                                        | Optional native build entry stub.                                                                     |
| `cmd/synthgen`                                                      | Deterministic synthetic KTP-layout fixture generator (fictitious `SINTETIS` values only).             |
| `packages/js`                                                       | `@internal/ktp-ocr` TypeScript SDK (worker + ORT Web runner).                                         |
| `models/`                                                           | `manifest.json` only; binaries never in Git (spike models live gitignored in `models/`).              |
| `scripts/`                                                          | Supply-chain and docs checks.                                                                         |
| `docs/`                                                             | Architecture, security, privacy, pipeline, model and dev guides; ADRs.                                |

More: `CONTRIBUTING.md`, `docs/DEVELOPMENT.md`, `docs/ARCHITECTURE.md`.
