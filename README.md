# KTP OCR Engine

An internal, reusable SDK that reads an Indonesian KTP photo **entirely in the
user's browser** and returns structured, unverified field values for pre-filling
forms. No backend, no telemetry, no image transmission, no automatic
persistence.

**Status: foundation.** The OCR pipeline is not implemented in this phase.
What exists: the repo layout, Go and TypeScript result contracts, inference
interface stubs, model manifest schema and tooling. See
`docs/OCR-PIPELINE.md` for the planned stages and
`docs/superpowers/specs/2026-12-10-ktp-ocr-engine-design.md` for the design.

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

## Layout

| Path                                                                | Purpose                                                                |
| ------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| `pkg/ktp`                                                           | Public Go result contract (fields, statuses, warnings).                |
| `internal/{image,detection,recognition,parser,validation,pipeline}` | Go logic packages; interfaces only in Phase 1.                         |
| `cmd/wasm`                                                          | Browser adapter, build tag `js && wasm`; the only `syscall/js` user.   |
| `cmd/native`                                                        | Optional native build entry stub.                                      |
| `packages/js`                                                       | `@internal/ktp-ocr` TypeScript SDK (API stub; `NOT_IMPLEMENTED`).      |
| `models/`                                                           | Manifest only; binaries never in Git.                                  |
| `scripts/`                                                          | Supply-chain and docs checks.                                          |
| `docs/`                                                             | Architecture, security, privacy, pipeline, model and dev guides; ADRs. |

More: `CONTRIBUTING.md`, `docs/DEVELOPMENT.md`, `docs/ARCHITECTURE.md`.
