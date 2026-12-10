# Node wasm integration tests (production entry, plan Task 4)

Drives the **production** `cmd/wasm` entry (`dist/wasm/ktp-core.wasm`) in
Node with the Go toolchain's `wasm_exec.js` and a deterministic fake JS
inference runner (no real OCR, no models, no network). This is not the
spike: the spike harness stays under `test/wasm-spike/`.

## Run

```sh
make test-wasm
```

The target builds the artifact (`build-wasm`) and runs `node --test` over
`wasm-integration.test.mjs` with env `KTP_WASM` and `KTP_WASM_EXEC`.

Recorded environment (Task 4, 2026-12-10):

- Go: `go1.25.1 darwin/arm64` (`go version`)
- Node: `v26.13.0` (`node --version`)
- Command: `make test-wasm`

## Layout

- `runner.mjs`: loads wasm + wasm_exec.js, installs the fake runner for one
  scenario (`--scenario S`), prints one JSON report, exit 0 iff the scenario
  checks pass. Also a `worker_threads` worker mode (`workerData: {scenario,
  wasmPath, wasmExecPath, fixturePath}`) for the termination scenario.
- `wasm-integration.test.mjs`: one node:test scenario per process, plus the
  worker-termination test (terminate mid-call, parent survives, fresh worker
  serves).

## Covered scenarios

- `success`: `__ktpInit` + one `__ktpRecognize` over the synthetic PNG
  fixture `tests/fixtures/tiny.png` (8x12, generated, no identity data).
  Result JSON parses; `meta.verification === "unverified"`; status
  `partial`; all 14 contract fields present and `missing` (stub decoder);
  `modelVersion` echoed.
- `init-order`: `__ktpRecognize` before `__ktpInit` rejects with
  "not initialized"; init then succeeds and recognize works.
- `double-init`: second `__ktpInit` rejects "already initialized"
  (one instance per worker, no resurrection).
- `cancel`: a hanging detect call is abandoned by the bounded runner
  timeout (`bridge: abandoned after timeout` in a `PIPELINE_FAILED`
  result); the instance stays usable and the next recognize succeeds.
  Phase 3 entry-level cancellation is abandonment-only (ADR-0001 rule 6).
- `runner-reject`: JS runner rejection maps to `PIPELINE_FAILED` with the
  cause in the warning message.
- `malformed-shape`: runner resolves `{shape: {}}` -> controlled error
  "malformed result: shape is not an array-like".
- `malformed-rank`: runner resolves a rank-9 shape -> "malformed result:
  shape rank 9 exceeds maximum 8".
- `timeout-abandon`: never-settling runner promise is abandoned after the
  bounded timeout; the call resolves a failed result, never hangs.
- `worker-block` (worker mode): recognize in flight, parent terminates the
  worker mid-call and survives; a fresh worker serves a clean call.

## Scope and honesty

- Fake inference runner only; `meta.verification` is always `unverified`;
  no verdict wording; fields may be missing, that is normal.
- Evidence boundary: Node 26 only. No browser coverage here (Task 6 covers
  HeadlessChrome; Safari/Firefox untested anywhere in Phase 3).
