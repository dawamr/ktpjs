# Browser/Worker integration test (production SDK)

Plan Task 6 (`docs/superpowers/plans/2026-12-10-phase3-integration.md`).

Runs the **production built SDK** (`packages/js/dist` from
`pnpm --filter ktp-go run build`, plus `dist/wasm` from
`make build-wasm`) in a real Web Worker in headless Chrome. This is the
first time the SDK worker runs for real; the Node integration tests
(`make test-wasm`) drive the Go entry directly and never exercise the
`worker.ts` / `ktpOcrImpl.ts` bridge.

Run:

```
make test-wasm-browser-core
```

The Makefile target builds both artifacts (wasm + SDK), starts a Node
built-ins static server on 127.0.0.1 (correct `application/wasm` MIME), and
drives an already-installed Chrome/Chromium headless shell (no new
dependency; `KTP_BROWSER_BIN` overrides the binary; otherwise the
Playwright cache is used). The driver waits for the page's JSON report,
prints the summary, and exits nonzero on any failing probe. Manual
alternative: `node packages/js/test/browser/browser-server.mjs`, then open
the printed URL (append `?auto=1` to run unattended).

## Files

- `index.html` - probe page; renders the results table.
- `browser-worker.mjs` - page driver: imports the built SDK from
  `/sdk/index.js` and runs the probes below, POSTing each result to
  `/report`.
- `browser-server.mjs` - static server (Node built-ins only): serves the
  built SDK at `/sdk/`, the wasm core at `/wasm/`, the synthetic fixture at
  `/fixture/tiny.png`; collects results into
  `dist/browser-core/browser-results.jsonl`.
- `browser-run.mjs` - unattended driver: finds/launches the headless
  browser, waits for the `done` report, exits nonzero on failure.

## Probes

1. `init-ready+recognize-e2e` - `createKtpOCR` resolves; one
   `recognize()` over the synthetic PNG fixture returns a contract-valid
   `KtpResult` (status `partial`, verification `unverified`, all 14 fields
   `missing`, `modelVersion: phase3-fake`).
2. `camera-sized-photo-3024x4032` - a synthetic 12.19 MP JPEG built in the
   page is accepted and downscaled to the 2048 px working long side before
   recognition (regression guard for `KtpUnsupportedInputError` on plain
   phone photos).
3. `abort-during-recognize` - aborting a call in flight rejects with
   `AbortError` (retried across a few attempts because the fake runner is
   fast).
4. `dispose-then-recognize` - `dispose()` then `recognize()` and
   `initialize()` both reject `KtpDisposedError`.
5. `worker-terminate-mid-call-fresh-worker` - the production worker
   (`/sdk/worker.js`, raw protocol) is terminated with 20 recognizes
   queued; the page stays alive and a fresh SDK instance serves a
   contract-valid call afterwards. **Honest limit:** the termination
   currently lands before the first WASM call completes (mid-queue), not
   strictly mid-call. The Node suite's `worker-terminate` probe covers the
   deterministic mid-call case (it terminates only after the fake detect
   reports it was invoked).
6. `main-thread-responsiveness` - rAF frame gaps and `setTimeout` drift
   stay within 200 ms over a 700 ms window spanning a worker recognize.

## Evidence

Environment (verbatim `navigator.userAgent`):

```
Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/159.0.8154.6 Safari/537.36
```

Browser binary: `chrome-headless-shell` 159.0.8154.6 from the Playwright
cache (`chromium_headless_shell-1255`), macOS (darwin, arm64).

**HeadlessChrome only; Safari/Firefox untested.** Three consecutive
`make test-wasm-browser-core` runs passed 5/5 probes (2026-12-10). Raw
results: `dist/browser-core/browser-results.jsonl` (regenerated per run),
console log: `dist/browser-core/browser-console.log`.

## Real bug found and fixed (packages/js/src)

The first real run failed all recognize probes with `meta.status: failed`
(`UNSUPPORTED_INPUT`): the SDK worker forwarded the raw RGBA pixel buffer
from `normalizeInput`, but the Go core's `__ktpRecognize` expects an
encoded PNG/JPEG stream (`image.Decode`). Fix (JS side only):

- `protocol.ts`: the `recognize` inbound message carries optional
  `width`/`height` pixel dimensions.
- `ktpOcrImpl.ts`: posts `width`/`height` with the recognize message.
- `worker.ts`: `toEncodedImage()` draws the RGBA pixels into an
  `OffscreenCanvas` and re-encodes to PNG before calling
  `__ktpRecognize`; buffers without dimensions pass through unchanged,
  and a dimension/byte-length mismatch is a `RECOGNITION` error.

Nothing in `cmd/wasm`, the spike (`cmd/wasm/spike/`,
`packages/js/test/wasm-spike/`), or `dummy-sample-ktp/` was touched.
