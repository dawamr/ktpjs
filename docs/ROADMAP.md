# Roadmap

Phases follow the spec (docs/superpowers/specs/2026-12-10-ktp-ocr-engine-design.md §10). Each phase ends at a stop-and-review gate before the next starts.

## Phase 1 – Foundation (this scope, complete)

Repo layout, Go/TS contracts, tooling, supply-chain scripts, docs, ADRs, CI template, model manifest schema. No OCR behavior, no model binaries, no publish.

## Phase 2 – Core foundation

Image input abstraction, preprocessing, field normalization, NIK/date/region validation, synthetic fixtures, parser on text input.

Gate: stop-and-review after Phase 1 before starting.

## Phase 3 – WASM integration

First the async-bridge spike (goroutine lifecycle, Promise resolve/reject, callbacks, worker termination, deadlocks), decision recorded in ADR-0001 (approach B vs A); then WASM build, JS↔Go comms, memory lifecycle, worker integration.

Gate: stop-and-review after the spike before the WASM build.

## Phase 4 – OCR runtime

ONNX Runtime Web evaluation, model integration, detection/recognition, benchmarks on authorized data.

## Phase 5 – SDK

Public API, worker, model config, examples, browser integration tests.
