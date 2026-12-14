# examples/react (`@internal/example-react`)

React + Vite manual test app for the browser-local KTP OCR SDK
(`ktp-go`, packages/js). Everything runs in the browser: the WASM
core, ONNX Runtime Web, and the two PP-OCRv6 models are self-hosted by the dev
server; no image or value ever leaves the machine.

## Prereqs

From the repo root:

```sh
pnpm install          # installs the workspace, including this package
node scripts/fetch-models.mjs   # downloads + SHA-256-verifies the models into models/ (download-time network only)
make build            # dist/wasm/ktp-core.wasm + wasm_exec.js + the built JS SDK
pnpm --filter ktp-go-models build
```

## Run

```sh
make example-react            # or: pnpm --filter @internal/example-react dev
```

Dev server: http://127.0.0.1:5180 (fixed, `strictPort`). Production build +
preview: `make build-example-react` then `pnpm --filter @internal/example-react
preview` on http://127.0.0.1:5181.

### From a phone on the LAN (`dev:lan`)

`crypto.subtle` (used for the strict SHA-256 verification) only exists in
secure contexts: HTTPS, or `http://localhost`. Opening the plain-HTTP dev
server from another device (`http://192.168.x.x:5180`) makes
`crypto.subtle` unavailable, and initialization fails with a
`KtpInitError` explaining the problem. Use the HTTPS dev server instead:

```sh
pnpm --filter @internal/example-react dev:lan
```

This serves `https://<lan-ip>:5180/` with a self-signed certificate
(`@vitejs/plugin-basic-ssl`). Open the URL on the phone and accept the
one-time certificate warning. Hash verification stays on; nothing is
weakened.

`predev` runs `scripts/copy-assets.mjs`, which delegates to the
`ktp-go assets` CLI to copy the self-hosted assets into
`public/ktp-go/` (gitignored, never committed): `ktp-core.wasm` +
`wasm_exec.js`, the two verified ONNX models under `detection/` and
`recognition/`, the ORT assets under `ort/`, and `manifest.json` with the model SHA-256 hashes. The CLI verifies
hashes and skips files that already match,
so repeated runs are cheap. The app then calls `createKtpOCR()` with no
asset options: the SDK resolves everything from the installed
`ktp-go-models` manifest at the default base `/ktp-go/`, with
`integrity: 'strict'`.

## What it proves

- The SDK runs end to end in a real browser from a React app: module worker,
  strict SHA-256 integrity on the wasm core and both models, real det/rec
  inference (same wiring as `make test-ort-browser`).
- StrictMode-safe lifecycle: one instance per worker, `dispose()` on unmount,
  `AbortSignal` cancel.
- The full result contract in a review UI: 14 fields with editable value,
  raw text, confidence, status badge, per-field warnings, document warnings.
- Error mapping: SDK error classes surface with hints.
- Compare mode: the same selected image through our SDK and through ktp-kit,
  side by side, with field agreement (see below).

## Compare mode (opt-in, ktp-kit)

The result view has two tabs, **Review** and **Compare**. Compare is off until
you tick "Enable ktp-kit"; nothing of ktp-kit loads before that, and it runs
only when you press its button.

**What ktp-kit is.** `ktp-kit` 0.4.2 (Apache-2.0) is an independent, offline
Indonesian KTP OCR library: card-corner detection, straightening, PP-OCRv6
det/rec inference via ONNX Runtime Web, field parsing and region snapping. It
ships its models in the npm package `@ktp-kit/models`; no source code of it is
copied into this repo. It is a devDependency of this example only: it is never
imported by `packages/js` (the SDK) or by the Go code, and `vite build` puts it
in a separate lazy chunk.

**What it fetches and where it stores it.** On first run ktp-kit downloads its
own asset files from the `base` URL, which this app sets to `/ktp-kit/`
(self-hosted: `scripts/copy-assets.mjs` copies the files out of the installed
npm package, locally, with no network) and caches them in the browser Cache
API under `ktp-kit-v8` (about 13 MB of model/runtime/region-table files; the
app shows a "Clear ktp-kit cache" button). Reading the 0.4.2 source confirms
these are the only requests: **the image is never uploaded and the field
values are never sent anywhere or stored**. Install-time network only: the
models arrive as an npm package, not as a runtime download.

**Privacy trade-off.** Compare mode is the one place where this example adds a
browser storage write (the ktp-kit model cache). The SDK path itself still
writes nothing. Both readings happen locally on the picked image.

**Agreement is not accuracy.** Compare shows, per field, our value / confidence
/ status vs ktp-kit's value, and marks `match`, `differ`, `ours missing`,
`ktp-kit missing` or `both missing` using trim + uppercase comparison for
display only. There is no ground truth in this app: a match does not mean the
value is correct, and neither engine is labelled correct. Field mapping lives
in `src/compare/mapping.ts` (one documented mapping for the 14 fields;
ktp-kit-only keys such as `golongan_darah`, `kabupaten_kota`, `provinsi`,
`kode_wilayah` appear in an "extra" list). Timings are wall clock per engine
(ktp-kit excludes image decode). An engine error is shown in its column and
never hides the other one. Unit tests for mapping and diff use synthetic fake
ktp-kit output (`src/compare/*.test.ts`).

## Privacy notes

- No upload, no analytics. At runtime the app makes no off-origin requests:
  it only serves same-origin assets (models, WASM, ORT, manifest from
  `/ktp-go/`; models were downloaded once by `fetch-models.mjs`). Trust
  boundary: `wasm_exec.js` is loaded from this origin before the hash check
  runs, so the host must not be compromised.
- No localStorage/IndexedDB/Cache API writes; nothing persisted (only when
  Compare mode is enabled does ktp-kit cache its own model files, see above).
- OCR output is unverified. The UI says so persistently: it must be reviewed
  by a person and is never an approval or rejection.
- The app reads only the file the user picks or drops in the browser. It never
  reads `dummy-sample-ktp/` or any other pre-existing directory.

## Using your own image

Select or drop any image in the app. For a safe synthetic test image:

```sh
make synthetic-fixtures
```

then pick `dist/synthetic/ktp-clean.png` (fictitious `SINTETIS` values only).
Never commit real KTP images; the repo's gitignored `dummy-sample-ktp/` is
reserved for authorized local images and is never touched by the app or tooling.
