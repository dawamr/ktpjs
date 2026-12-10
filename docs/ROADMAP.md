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

ONNX Runtime Web evaluation, model integration, detection/recognition, benchmarks on authorized data.

## Phase 5 – SDK

Public API, worker, model config, examples, browser integration tests.
