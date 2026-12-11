# HeadlessChrome ORT E2E (plan Task 6)

Runs the REAL SDK in a real browser module worker: the built
`packages/js/dist` SDK, `dist/wasm/ktp-core.wasm`, ONNX Runtime Web assets
served self-hosted from `/wasm/ort/`, and the two manifest-verified
PP-OCRv6 small models from `/models/`. Input: the deterministic synthetic
fixture `dist/synthetic/ktp-clean.png` fetched from `/synthetic/`
(fictitious `SINTETIS` values only; `dummy-sample-ktp/` is never read).

```sh
make test-ort-browser
```

The worker runs with `integrity: 'strict'`: the expected det/rec SHA-256
hashes are read from the real `models/manifest.json` (served at
`/models/manifest.json`) and the expected `ktp-core.wasm` hash is computed
from the actual build and served at `/config.json`.

Unattended: a Node-built-in static server binds `127.0.0.1`, an
already-installed `chrome-headless-shell` (ms-playwright cache; `KTP_BROWSER_BIN`
overrides) loads the page, the worker runs init/recognize/dispose probes and
POSTs JSON reports; the driver exits nonzero on any failure. Evidence label:
**HeadlessChrome only** (Safari/Firefox untested). Browser used:
chrome-headless-shell 159.0.8154.6 (Chrome for Testing), macOS arm64.

## What the pipeline really returned (2026-12-11, same run shape as the

Node E2E in `packages/js/test/wasm-integration/README.md`)

`meta.status=partial`, `meta.modelVersion=pp-ocrv6-small-spike`,
recognize ~3.4-3.5 s, no warnings, 14/14 text lines detected (one rec batch
of 14 crops). Identical per-field outcome to the Node run:

- ok (8): `alamat` "JL. SINTETIS NO. 1" (0.9873), `berlakuHingga`
  "SEUMUR HIDUP" (0.9735), `jenisKelamin` "LAKI-LAKI" (0.9733),
  `kecamatan` "SINTETIS" (0.9803), `kelurahan` "SINTETIS" (0.9865),
  `pekerjaan` "PELAJAR MAHASISWA" (0.9876), `statusPerkawinan`
  "BELUM MENIKAH" (0.9890), `tempatLahir` "SINTETIS. 01-01-1990" (0.9915).
- missing (6): `nik`, `nama`, `rtRw`, `agama`, `kewarganegaraan`,
  `tanggalLahir`. Detection found their lines; recognition misread the text
  (the comma in the birth line became a period, so the place/date split
  yielded no date), so the parser left those fields missing.

Honest caveats: synthetic-only smoke, no accuracy claim, 8/14 fields ok, one
browser, one fixture. Full per-field value/raw/confidence/status table:
`packages/js/test/wasm-integration/README.md`.
