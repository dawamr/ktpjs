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

## Reviewer gate

The detector's resolved output tensor is validated with `Tensor.Validate()`
inside `buildTensor` before the adapter passes it to the recognizer
(`adapter_native_test.go` covers malformed outputs).
