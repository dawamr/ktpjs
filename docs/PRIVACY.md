# Privacy

Data lifecycle for the KTP OCR engine. Everything processes in the user's
browser; there is no backend.

## Data lifecycle

1. The user captures or uploads a KTP image in the host app.
2. The SDK normalizes the input to a pixel buffer, held only for the duration
   of the `recognize()` call.
3. The Go WASM core and ONNX Runtime Web process the buffer in a worker.
4. The SDK returns a structured `KtpResult` to the host app and drops the
   image references; `dispose()` releases WASM memory references and
   terminates the worker.
5. The host app shows the fields for the user to review and correct, then
   sends the confirmed data to its own backend.

## What is and is not persisted

Persisted by the SDK: **nothing**. No IndexedDB, no localStorage, no Cache
API writes of images. The image exists only in memory during a call.

Not persisted by the SDK, but the host app controls:

- The form fields the user reviews and submits (host app responsibility).
- Model and WASM files, cached by the **HTTP cache only**, under the host
  app's cache headers. The SDK makes no other cache writes.

## Browser cache behavior

Model files and `ktp-core.wasm` are fetched from self-hosted paths configured
by the host app and cached only via the standard HTTP cache. Clearing the
browser cache removes them. The SDK never writes them to Cache API or
IndexedDB. The default path serves them from the app's own origin
(`npx ktp-go assets` into `public/ktp-go/`, base `/ktp-go/`); no third-party
host is contacted by default. When the host serves assets from its own CDN
via the `base` option, the requests go to that CDN origin instead; the SDK
still adds no tracking and makes no other requests.

## What the output is, and is not

OCR output is **unverified**. `meta.verification` is the constant
`"unverified"` on every result. NIK validation is **structural** only: it
checks format (16 digits, plausible region prefix, valid birth date) and
consistency with other fields, producing warnings. A structurally valid NIK
does not prove the document is genuine, and the engine never performs identity
verification, liveness, forgery detection, or any approve/reject decision. The host app must keep the user-review step; pre-filled values are
suggestions, not confirmed facts.

## Guarantees and limits

- No image transmission, no telemetry. At runtime the engine makes **no
  off-origin requests**: it only fetches same-origin assets from `base`
  (WASM core, models, ONNX Runtime, manifest), each verified by SHA-256
  before use. Trust boundary: `wasm_exec.js` (the Go runtime shim) is loaded
  from your own origin **before** the hash check can run, so it must be
  served from a non-compromised host; a compromised origin (XSS or hijacked
  host) is outside this guarantee (see `docs/SECURITY.md`).
- No automatic persistence of images or results (see above).
- JS cannot guarantee memory zeroing; see the honest limits in
  `docs/SECURITY.md` ("Browser memory lifecycle").
