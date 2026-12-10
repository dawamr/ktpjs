# cmd/wasm

Browser/WASM adapter entry point, built with `GOOS=js GOARCH=wasm`. The only
place `syscall/js` may appear, and only behind the `js && wasm` build tag.
Not imported by native code.

## Layout

| File                 | Build tag    | Role                                                                   |
| -------------------- | ------------ | ---------------------------------------------------------------------- |
| `main.go`            | `js && wasm` | Entry point: `__ktpInit` / `__ktpRecognize` Promise API                |
| `bridge.go`          | untagged     | Pure bridge helpers: error mapping, malformed/abandoned classification |
| `bridge_js_wasm.go`  | `js && wasm` | `awaitPromise`: promise bridge, shape validation, bounded timeout      |
| `adapter.go`         | untagged     | Pure tensor payload helpers: byte<->float32, `buildTensor` validation  |
| `adapter_js_wasm.go` | `js && wasm` | `jsDetector`/`jsRecognizer` over a JS runner + `stubDecoder`           |
| `*_native_test.go`   | untagged     | Native tests for the pure helpers (no `syscall/js`)                    |

The pure helpers live in untagged files so `go test ./...` exercises them
natively, mirroring the spike's split; `syscall/js` stays confined to the
tagged files.

## JS protocol (Phase 3)

```js
__ktpInit({ detect: fn, recognize: fn, modelVersion: string }) -> Promise<void>
__ktpRecognize(pngOrJpegBytes: Uint8Array) -> Promise<string /* ktp.Result JSON */>
```

- The runner functions are `(payload) => Promise<payload>` where a payload is
  `{ shape: number[], data: Uint8Array }` (little-endian float32 bytes). A
  runner declaring a second parameter also receives an `AbortSignal` tied to
  the Go ctx (cooperative cancellation; abandonment is still the rule).
- The inference runner is a fake/mock in Phase 3. No real OCR model, no ONNX
  Runtime Web, no network at runtime.
- `__ktpRecognize` rejects only when the instance is not initialized or the
  call is abandoned by timeout (30 s); un-decodable input resolves with a
  `ktp.Result` whose `meta.status` is `failed` and whose single warning code
  is `UNSUPPORTED_INPUT`.
- The pipeline is built once at `__ktpInit` and cannot be replaced: one WASM
  instance per worker, no resurrection (ADR-0001 addendum rule 7).
- `stubDecoder` returns no lines until the Phase 4 neural decode lands, so
  every field is honestly missing (`meta.status: "partial"`).

## ADR-0001 addendum rules (all enforced here)

1. No blocking inside a `js.FuncOf` callback: every promise body and every
   runner call spawns a goroutine; callbacks return immediately.
2. `recover` inside every callback body and around every synchronous JS call.
3. Resolved runner results are shape-validated before conversion; null,
   wrong-type, missing fields and shape/data mismatches become controlled
   errors (`bridge: malformed result` / `adapter: payload ...`), never panics.
4. Bulk typed-array copies: `js.CopyBytesToJS` / `js.CopyBytesToGo`.
5. Every `js.Func` is released on every terminal path (success, rejection,
   cancellation, panic, timeout).
6. Cancellation abandons; it never interrupts a non-cooperative runner.
7. One instance per worker; initializing twice rejects.
## Evidence boundary

All recorded evidence for this entry comes from Node (`make test-wasm`,
fake runner, no model) and headless Chrome (`make test-wasm-browser-core`,
production SDK in a real Web Worker). Safari/Firefox untested. Verbatim
environment and probe results: `packages/js/test/browser/README.md`.

## Reviewer gate

The detector's resolved output tensor is validated with `Tensor.Validate()`
inside `buildTensor` before the adapter passes it to the recognizer
(`adapter_native_test.go` covers malformed outputs).

## WASM size (Task 7, measured 2026-12-10)

Same machine, same Go toolchain, same command for both binaries:

- Go: `go1.25.1 darwin/arm64` (`go version`)
- Node (harness only): `v26.13.0` (`node --version`)
- Command (spike): `GOOS=js GOARCH=wasm go build -o dist/spike/ktp-spike.wasm ./cmd/wasm/spike`
- Command (production): `GOOS=js GOARCH=wasm go build -o dist/wasm/ktp-core.wasm ./cmd/wasm`
- Compression command (both): `gzip -9 -c <file> | wc -c`

| Binary               | Raw bytes | gzip -9 bytes |
| -------------------- | --------- | ------------- |
| `ktp-spike.wasm`     | 3,721,006 | 1,019,737     |
| `ktp-core.wasm`      | 4,483,945 | 1,209,593     |
| delta (whole binary) | +762,939  | +189,856      |

Region note (honest): the delta is a whole-binary number only. The
production entry adds the pipeline orchestration, image decode, parser,
validation, adapter and bridge on top of the spike's probe surface, plus Go
runtime overhead; no byte-level attribution between regions is claimed.
There is no size budget: ADR-0002 stays measure-first.

## Memory lifecycle checks (Task 7)

`packages/js/test/wasm-integration/memory.test.mjs` is the regression gate
for ADR-0001 addendum rule 5. It runs 20,500 `__ktpRecognize` calls against
the production entry in Node (fake runner) and watches the instance's
linear memory (`instance.exports.mem`), the only leak signal observable
from Node without production instrumentation:

- 20,500 calls: the wasm heap plateaus (measured: 197 pages flat across
  every 4,000-call sample); runner call counts stay exact (one detect and
  one recognize per call); the result contract still holds after the run.
- Teardown: worker termination (the Phase 3 dispose path) releases the
  whole instance with its linear memory; a fresh worker serves immediately.
- Proven leak sensitivity: a scratch build of this adapter with the
  bridge's `js.Func.Release` calls removed grows 197 -> 512 pages over the
  same 20,000-call run and fails the test (assertions: total growth <= 8
  pages, second-half growth <= 4 pages). At fewer than ~10,000 calls a leak
  of this size hides inside the instance's initial heap reserve, which is
  why the loop is long.

Retained JS results stay JS-side (spike Task 5 limitation, unchanged): the
`ktp.Result` JSON handed to JS is a string copy; Go keeps no reference to
it after the promise resolves. The timeout/abandonment path is covered
functionally by `timeout-abandon` in `wasm-integration.test.mjs`, not in
the memory loop (one 5 s runner timeout per abandoned call).
