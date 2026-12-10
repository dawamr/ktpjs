# ADR-0002: Standard Go vs TinyGo for the WASM core

## Status

Proposed

## Context

The Go core compiles to WebAssembly for the browser. Two toolchains can
produce WASM from Go source:

- **Standard Go compiler** with `GOOS=js GOARCH=wasm`: full language and
  standard-library support, `syscall/js` bridge, mature tooling, but larger
  binaries and a runtime shim.
- **TinyGo**: much smaller WASM output, but a reduced standard library,
  different `syscall/js` support, and a separate toolchain to pin, audit and
  install in CI.

The project constraints (spec §3) already select Go 1.25 standard compiler.
The remaining question is whether binary size or cold start might later force
a switch. No budget exists yet: spec §12a says “measure first, then set”.

## Decision

Use the **standard Go compiler** (`GOOS=js GOARCH=wasm`, Go 1.25) for the
WASM core. No TinyGo in the Phase 1 toolchain.

## Alternatives

- **TinyGo (rejected for now):** smaller binaries, but reduced stdlib,
  different `syscall/js` behaviour, and a second toolchain to pin and audit.
  Reconsider only if measured budgets fail.
- **AssemblyScript/Rust core (rejected):** abandons the Go core, the native
  `cmd/native` target and the single-language pipeline (ADR-0001).

## Consequences

- One toolchain; CI and `scripts/install-tools.sh` stay simple.
- WASM output may be larger than TinyGo's; the size budget must account for
  the standard runtime and `wasm_exec.js`.
- `syscall/js` usage is confined to `cmd/wasm` under the `js && wasm` build
  tag, so the native build is unaffected.

## Unresolved risks

- Gzip'd WASM size may exceed what a browser-first SDK finds acceptable;
  unknown until measured.
- Cold start may be slow on target devices. Target browser minimum versions
  and budgets are intentionally unset pending measurement.

## Revisit criteria

- Revisit if measured gzip'd WASM size exceeds the agreed budget; budget:
  `TBD after first benchmark` (metric: gzip'd WASM bytes).
- Revisit if measured cold initialization exceeds the agreed budget; budget:
  `TBD after first benchmark` (metric: cold initialization milliseconds on
  the target browser/device matrix).
- Establish the browser/device matrix and both budgets from the first
  benchmark before selecting optimization work; do not invent thresholds.
