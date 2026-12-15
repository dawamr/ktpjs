# HeadlessChrome ORT E2E (plan Task 6)

Runs the REAL SDK in a real browser module worker: the built
`packages/js/dist` SDK, `dist/wasm/ktp-core.wasm`, ONNX Runtime Web assets,
and the two manifest-verified PP-OCRv6 small models. Input: the
deterministic synthetic fixture `dist/synthetic/ktp-clean.png` fetched from
`/synthetic/` (fictitious `SINTETIS` values only; `dummy-sample-ktp/` is
never read).

```sh
make test-ort-browser
```

Two modes (chosen by the driver, not the page):

## zero-config (default, the new Task 6 path)

1. The Task 4 CLI builds the served tree exactly like a consumer app:
   `node packages/js/cli.mjs assets <dist>/ktp-go-assets`.
2. The driver verifies the tree against the manifest BEFORE the browser
   starts: every manifest-declared file exists (wasm, wasm_exec.js,
   manifest.json, detection/, recognition/, ort/), each hash matches
   (models/ort from the manifest; the wasm hash comes from the SDK's own
   build via `dist/generated/wasmSha256`), and nothing extra is present.
3. The static server serves that tree at `/ktp-go/` (plus `/boot.json`
   telling the page the mode).
4. The page calls `createKtpOCR()` with NO options: base `/ktp-go/`,
   strict integrity, WASM hash pinned from the SDK build, models from the
   manifest bundled into the build.
5. A wrong-`base` probe: `createKtpOCR({ base: '/ktp-go-missing/' })` must
   reject with the actionable message naming the exact URL, the 404, and
   the `npx ktp-go assets` + `base` hint.

Evidence from the 2026-12-14 run (HeadlessChrome only): `PASS init`
(`mode: "zero-config"`, module worker, ~0.5 s), `PASS recognize`
(`meta.status=partial`, 14 fields, 13 ok + 1 invalid (`nik`,
warning `NIK_REGION_UNKNOWN`), ~3.5 s), `PASS recognize-12mp-photo`
(a 3024x4032 synthetic JPEG is downscaled to 2048 px and recognized
deterministically: two consecutive runs agree on all 14 values; three
fields differ from the small-fixture run because JPEG re-encoding and
resampling change the pixels, which is not a geometry regression), `PASS dispose`, `PASS
wrong-base-hint` (message: `wasmLoader: /ktp-go-missing/ktp-core.wasm
status 404 Not Found run \`npx ktp-go assets\` ...`). Server logs the
served `/ktp-go/ort/*` requests as evidence.

## explicit (legacy, `KTP_ORT_MODE=explicit`)

The pre-zero-config shape kept for comparison: explicit model paths from
`/models/`, wasm from `/wasm/`, integrity hashes fetched at runtime.

## Common

The worker runs with `integrity: 'strict'`. Unattended: a Node-built-in
static server binds `127.0.0.1`, an already-installed
`chrome-headless-shell` (ms-playwright cache; `KTP_BROWSER_BIN` overrides)
loads the page, the worker runs probes and POSTs JSON reports; the driver
exits nonzero on any failure. Evidence label: **HeadlessChrome only**
(Safari/Firefox untested). Browser used: chrome-headless-shell
159.0.8154.6 (Chrome for Testing), macOS arm64.

## What the pipeline really returned (2026-12-11 explicit run, same run shape as the Node E2E in `packages/js/test/wasm-integration/README.md`)

`meta.status=partial`, `meta.modelVersion=pp-ocrv6-small-spike`,
recognize ~3.4-3.5 s, 14/14 text lines detected. The 2026-12-14
zero-config run matches this per-field outcome (see above).

Honest caveats: synthetic-only smoke, no accuracy claim, one browser, one
fixture. Full per-field value/raw/confidence/status table:
`packages/js/test/wasm-integration/README.md`.
