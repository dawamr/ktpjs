# Contributing

Proyek open source di bawah Apache-2.0, lihat `LICENSE`. Kontribusi yang Anda
kirim dilisensikan di bawah lisensi yang sama.

## Test-data policy

Synthetic or explicitly authorized test data only. **Never commit a real
identity document, a scan, a photo, or any personal data** to this repository
or to test fixtures. Accuracy benchmarks run in Phase 4 use authorized data
that stays out of Git.

## No model binaries

Model files (`.onnx`, `.bin`, `.wasm`) are never committed. Models are listed
in `models/manifest.json` and fetched with `scripts/fetch-models.mjs`
(SHA-256-verified, self-hosted). Nothing is downloaded in Phase 1.

## Toolchain

Go 1.25 (standard compiler, no TinyGo, no `go.work`), Node 26 LTS (pinned in
`.nvmrc`, `engines` `>=26 <27`), pnpm 10. See `docs/DEVELOPMENT.md` for setup
and `make` targets.

## Commit style

Conventional Commits, imperative, subject only what changed:

- `feat(scope): ...`, `fix(scope): ...`, `docs: ...`, `build: ...`, `chore: ...`
- Scopes in use: `ktp` (Go contract), `js` (SDK), `pipeline`, `models`.

## Rules

- Every dependency is exact-pinned; a floating range fails `make check`
  (`scripts/check-pins.mjs`). New dependencies need a one-line justification
  in `docs/DEPENDENCIES.md`.
- Never claim a feature implemented without a passing test. Phase 1 has no
  OCR behavior; do not add behavior that implies identity verification.
  NIK validation is structural only and OCR output is unverified.
- `syscall/js` only inside `cmd/wasm` behind the `js && wasm` build tag.
- Run `make lint test check` before opening a change for review.

## Workflow

1. Branch from `main`, small scoped changes.
2. Tests first where the plan asks for TDD (see
   `docs/superpowers/plans/2026-12-10-phase1-foundation.md`).
3. `make lint test check` green.
4. Conventional Commit, no push without coordinator agreement.
