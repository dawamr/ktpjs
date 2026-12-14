# Development

Toolchain, setup and commands. Pins are enforced; do not "just bump" them.

## Toolchain

| Tool          | Version                    | Where pinned                                                               |
| ------------- | -------------------------- | -------------------------------------------------------------------------- |
| Go            | 1.25.1 (standard compiler) | `go.mod` (`go 1.25`), no `go.work`, no TinyGo                              |
| Node          | 26.13.0 LTS                | `.nvmrc`, root `package.json` `engines` `>=26 <27`                         |
| pnpm          | 10.17.1                    | `packageManager` in root `package.json`                                    |
| golangci-lint | pinned                     | `.tool-versions.env`, installed into `.bin/` by `scripts/install-tools.sh` |
| govulncheck   | pinned                     | `.tool-versions.env`, same installer                                       |
| TypeScript    | 7.0.2                      | `packages/js` devDependency                                                |
| Vitest        | 5.1.2                      | `packages/js` devDependency                                                |
| Biome         | 2.6.10                     | root devDependency, `biome.json`                                           |

## Setup

```sh
nvm use              # Node 26.13.0 from .nvmrc
pnpm install         # workspace install
make tools           # golangci-lint + govulncheck into .bin/
```

## Two-package workspace

| Package      | Path              | npm name        | Contents                                                              |
| ------------ | ----------------- | --------------- | --------------------------------------------------------------------- |
| SDK          | `packages/js`     | `ktp-go`        | TS SDK, worker, `ktp-core.wasm`, `wasm_exec.js`, CLI `ktp-go assets`  |
| Model assets | `packages/models` | `ktp-go-models` | PP-OCRv6 det/rec weights (fetched at `prepack`), manifest, ORT assets |

`ktp-go-models` is an `optionalDependency` of `ktp-go` (workspace pin
`workspace:*` in the repo; a synchronized version range on npm). Weights never
enter Git: `packages/models/assets/` is gitignored and refilled by
`node scripts/fetch-models.mjs` with SHA-256 verification. `ktp-go-models`
publish is license-locked (repository variable `MODELS_PUBLISH_APPROVED`,
`docs/OPEN-DECISIONS.md` decision 3); while locked, take the models from the
repo via `node scripts/fetch-models.mjs`.

## Make targets

| Target                    | What it does                                                                |
| ------------------------- | --------------------------------------------------------------------------- |
| `make help`               | List targets                                                                |
| `make test`               | `go test ./...` + `pnpm -r test`                                            |
| `make lint`               | `golangci-lint run` + `biome check .`                                       |
| `make fmt`                | `golangci-lint fmt` + `biome check --write .`                               |
| `make build`              | `build-wasm` + `build-native` + `make build-js`                             |
| `make build-wasm`         | `dist/wasm/ktp-core.wasm` + `wasm_exec.js` copy                             |
| `make build-native`       | `dist/native/ktp-native` from `cmd/native`                                  |
| `make build-js`           | `tsc -p packages/js/tsconfig.build.json`                                    |
| `make check`              | `check-pins` + `check-manifest` + `check-docs`                              |
| `make licenses`           | regenerate `docs/LICENSES.md`                                               |
| `make audit`              | `govulncheck ./...` + `pnpm audit --prod` (network, dev/CI only)            |
| `make clean`              | remove `dist/`, `packages/js/dist/`, coverage output                        |
| `make distclean`          | `clean` + remove `.bin/`                                                    |
| `make tools`              | install the pinned linters                                                  |
| `make synthetic-fixtures` | deterministic synthetic KTP fixtures into `dist/synthetic/` (Phase 4 spike) |
| `make test-ort-node`      | Node E2E over the real ORT pipeline + synthetic fixture (spike)             |
| `make test-ort-browser`   | HeadlessChrome E2E of the ORT pipeline (spike; Node only otherwise)         |
| `make measure-ort`        | Node + HeadlessChrome measurement harness into `dist/measure/` (spike)      |

## Verification commands

```sh
make check            # pins, manifest, docs
pnpm vitest run       # script tests (tests/scripts/)
go test ./...         # Go contract tests
pnpm --filter ktp-go exec tsc --noEmit
GOOS=js GOARCH=wasm go build -o /tmp/ktp-core.wasm ./cmd/wasm
```

## Rules

- Node 26 LTS; fall back to 24 only via an ADR note, never silently.
- Dependencies exact-pinned; floating ranges fail `make check`.
- `syscall/js` only in `cmd/wasm`, behind `js && wasm`.
- See `CONTRIBUTING.md` for commit style and the test-data policy.

## Release

Release is tag-driven: pushing `vX.Y.Z` triggers `.github/workflows/release.yml`, which publishes both npm packages (`ktp-go` from `packages/js`, `ktp-go-models` from `packages/models`) with synchronized versions — the tag must match both `package.json` versions. Publishing uses npm Trusted Publishing (GitHub OIDC, no token); each npm package must list `dawamr/ktpjs` + `release.yml` as its Trusted Publisher.

- `ktp-go` tarball is gated to 5 MB max and must contain no `.onnx` and no `dummy-sample` files.
- `ktp-go-models` tarball (about 33 MB packed, 57 MB unpacked) is gated to a 20-70 MB packed range and must contain exactly the two expected `.onnx` weights plus the ORT Web assets. While the license lock is closed these checks are skipped; the first approved release is their first real run, so run `npm pack --dry-run` in `packages/models` locally before flipping the variable.
- `ktp-go-models` publish is locked by the repository variable `MODELS_PUBLISH_APPROVED` (fail closed; see `docs/OPEN-DECISIONS.md` decision 3). While unset or not `true`, the job logs a skip and exits 0; `ktp-go` publishing is unaffected.
- Both jobs publish with `pnpm publish --no-git-checks`, which rewrites the workspace `optionalDependencies` pin (`ktp-go-models: workspace:*`) into a real version range; plain `npm publish` would publish the literal pin.

Prerequisites recorded for the owner (not automatable from this repo):

1. `ktp-go-models` is unscoped and not yet on npm; its first publish must be done manually (it creates the npm name).
2. After the first publish, configure the npm Trusted Publisher entry for `ktp-go-models` (GitHub `dawamr/ktpjs`, workflow `release.yml`).
3. When the weights license sign-off is done (decision 3), set the repository variable `MODELS_PUBLISH_APPROVED=true` to unlock model publishing.
