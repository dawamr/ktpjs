# THROWAWAY — Node wasm spike runner

Task 1 only. `runner.mjs` loads a Go-generated WASM artifact and the copied standard `wasm_exec.js`, installs the deterministic fake inference runner, and emits one JSON result. No package dependencies, network, models, or identity-like data.

Run via `make test-wasm-spike`. The companion `runner.test.mjs` contract tests cover missing artifacts, timeout, Go-side failure, JS Promise rejection, and clean success using the built fixture produced by the Make target. The runner's `hang` scenario exists only to prove bounded timeout handling. These files are experiment scaffolding, not production package tests or API.
