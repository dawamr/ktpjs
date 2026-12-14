# Roadmap

Phases follow the spec (docs/superpowers/specs/2026-12-10-ktp-ocr-engine-design.md §10). Each phase ends at a stop-and-review gate before the next starts.

## Phase 1 – Foundation (this scope, complete)

Repo layout, Go/TS contracts, tooling, supply-chain scripts, docs, ADRs, CI template, model manifest schema. No OCR behavior, no model binaries, no publish.

## Phase 2 – Core foundation

Image input abstraction, preprocessing, field normalization, NIK/date/region validation, synthetic fixtures, parser on text input.

Gate: stop-and-review after Phase 1 before starting.

## Phase 3 – WASM integration

**Status: complete (2026-12-10), pending the Phase 4 stop-and-review gate.**
The async-bridge spike was followed by the production integration: Go
pipeline orchestration (`internal/pipeline`), the promise bridge and JS
adapter (`cmd/wasm`), the worker-based TS SDK (`packages/js`), Node and
real-browser Worker integration tests, and memory/size measurements. The
inference runner is a fake; there are no real OCR models and no ONNX
Runtime Web. Extraction is partial only (the decoder stub yields
all-missing fields). Evidence boundary: Node plus HeadlessChrome Worker
only; Safari/Firefox untested. See `cmd/wasm/README.md`,
`internal/pipeline/README.md` and `packages/js/src/README.md` for the
recorded commands, versions and size numbers. Spike gate: done; the owner
approved approach B (ADR-0001 addendum).

## Phase 4 – OCR runtime

**Status: spike complete (2026-12-11), pending the stop-and-review gate.**
The Phase 4 model spike is implemented: PP-OCRv6 small det + rec ONNX
models (RapidOCR v3.10.0) run end to end through the Go pipeline and the
JS runner protocol — manifest-verified model delivery with SHA-256
integrity, ONNX Runtime Web (1.26.0, single-threaded WASM EP) inside the
SDK worker, Go DB postprocessing + crop/resize (`internal/detection`), Go
CTC decode (`internal/recognition`, `stubDecoder` deleted), synthetic-only
E2E in Node and HeadlessChrome, and honest measurements
(`docs/research/phase4-measurements.md`).

Honesty boundary: synthetic-only evidence; **no accuracy claim** (real KTP
accuracy is unmeasured); Node + HeadlessChrome only (Safari/Firefox
untested); stock weights with the per-file license sign-off still open; no
budget claims. Benchmarks on authorized data, model shipping, and the
remaining production gaps (fake-runner shim removal, bilinear resize in
recognition crops, rotated boxes, multi-line alamat, KTP alignment,
authorized-data benchmark, license sign-off, Safari/Firefox, threaded ORT)
are still open — see `docs/OPEN-DECISIONS.md`.

## Phase 5 – SDK

Public API, worker, model config, examples, browser integration tests.

## Easy integration (2026-12-14, in progress)

Two-package SDK: `ktp-go` gains zero-config `createKtpOCR()` (defaults from
the installed `ktp-go-models` manifest: `base: '/ktp-go/'`, strict SHA-256
integrity) plus the idempotent CLI `npx ktp-go assets [dir]`;
`packages/models` (`ktp-go-models`) becomes its `optionalDependency` (no-model
path: `npm i ktp-go --omit=optional` + explicit `models`/`modelPath`). The
0.1.x explicit-options API stays byte-for-byte unchanged. See
`docs/superpowers/specs/2026-12-14-easy-integration-design.md` and
`docs/superpowers/plans/2026-12-14-easy-integration.md`.
