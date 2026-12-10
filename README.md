# KTP OCR Engine

An internal, reusable SDK that reads an Indonesian KTP photo **entirely in the
user's browser** and returns structured, unverified field values for pre-filling
forms. No backend, no telemetry, no image transmission, no automatic
persistence.

**Status: Phase 2 core foundation.** Go-native image preprocessing
primitives (`internal/image`: decode, resize, normalize, tensor), the
text-line-to-fields parser with field normalization (`internal/parser`), and
structural NIK validation against the approved region dataset
(`internal/validation`) are implemented and tested. There is no OCR, no ONNX
Runtime Web, no model inference and no WASM bridge yet: the parser input is
already-recognized text lines. The parser is not wired into `cmd/wasm`.
What exists beyond that: the repo layout, Go and TypeScript result contracts,
inference interface stubs, model manifest schema and tooling. See
`docs/OCR-PIPELINE.md` for the per-stage status and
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

| Path                                                                | Purpose                                                                                       |
| ------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| `pkg/ktp`                                                           | Public Go result contract (fields, statuses, warnings).                                       |
| `internal/{image,detection,recognition,parser,validation,pipeline}` | Go logic packages; image/parser/validation implemented in Phase 2, the rest interfaces/stubs. |
| `cmd/wasm`                                                          | Browser adapter, build tag `js && wasm`; the only `syscall/js` user.                          |
| `cmd/native`                                                        | Optional native build entry stub.                                                             |
| `packages/js`                                                       | `@internal/ktp-ocr` TypeScript SDK (API stub; `NOT_IMPLEMENTED`).                             |
| `models/`                                                           | Manifest only; binaries never in Git.                                                         |
| `scripts/`                                                          | Supply-chain and docs checks.                                                                 |
| `docs/`                                                             | Architecture, security, privacy, pipeline, model and dev guides; ADRs.                        |

More: `CONTRIBUTING.md`, `docs/DEVELOPMENT.md`, `docs/ARCHITECTURE.md`.
