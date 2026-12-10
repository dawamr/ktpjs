# THROWAWAY — Node wasm spike runner

Task 1 only. `runner.mjs` loads a Go-generated WASM artifact and the copied standard `wasm_exec.js`, installs the deterministic fake inference runner, and emits one JSON result. No package dependencies, network, models, or identity-like data.

Run via `make test-wasm-spike`. The companion `runner.test.mjs` contract tests cover missing artifacts, timeout, Go-side failure, JS Promise rejection, and clean success using the built fixture produced by the Make target. The runner's `hang` scenario exists only to prove bounded timeout handling. These files are experiment scaffolding, not production package tests or API.

## Task 2 — Promise bridge probes (2026-12-10)

`runner.test.mjs` grows one test per Task 2 scenario; `runner.mjs` grows matching fake-runner behaviors (resolve/reject/sync-throw/concurrent/nested/timeout/callback-release/panic). See `cmd/wasm/spike/README.md` for raw outcomes.

## Task 3 — Cancellation, AbortSignal, termination, goroutine lifecycle (2026-12-10)

`runner.mjs` adds lifecycle fake-runner behaviors with observable counters on `globalThis.__ktpLifecycle` (`runnerCalls`, `signalSeen`, `abortedObserved`, `lateSettles`) and a `worker_threads` worker mode: when launched as a Worker with `workerData` `{wasmPath, wasmExecPath, scenario}`, it loads the wasm, runs the scenario, posts `{kind:'report', report}` to the parent, and stays alive until terminated. Node-only: `worker_threads` has no browser equivalent; the browser analog is a real Web Worker (Task 6, optional).

New contract tests in `runner.test.mjs`:

- `lifecycle-cancel-before`: cancelled context never invokes the runner.
- `lifecycle-cancel-pending`: cancel returns promptly; JS Promise left pending; late JS settle still fires but Go no longer observes it.
- `lifecycle-race-cancel-resolve` / `lifecycle-race-cancel-reject`: cancel (50ms) beats a late JS settle (200ms); late settle fires exactly once unobserved.
- `lifecycle-abort-signal`: AbortSignal is passed to and observed by the fake runner, which settles early (cooperative cancellation); either ctx.Done or the abort rejection wins Go's select race.
- `lifecycle-goroutine-accounting`: 16 tracked goroutines (8 normal, 8 pre-cancelled) all exit; `spawned == exited`, `leaked == 0`, NumGoroutine growth within tolerance.
- `lifecycle-worker-terminate`: Go reports `blocked`, parent terminates the worker mid-call, survives, a fresh worker runs a clean call, and postMessage to the terminated worker is silently dropped (Node 26 behavior).

Every probe runs in its own Node process (or worker) with a parent timeout, so a hanging probe fails instead of wedging the suite.
