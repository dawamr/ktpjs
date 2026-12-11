# Node ORT E2E (plan Task 6)

Drives the REAL pipeline end to end in Node: the built production
`dist/wasm/ktp-core.wasm` (`__ktpInit`/`__ktpRecognize`), the ONNX Runtime
Web runner (`packages/js/src/ortRunner.ts`, single-threaded WASM EP), the two
manifest-verified PP-OCRv6 small models, and the rec charset extracted from
the ONNX `character` metadata. Input: the deterministic synthetic fixture
`dist/synthetic/ktp-clean.png` (fictitious `SINTETIS` values only;
`dummy-sample-ktp/` is never read).

```sh
make test-ort-node
```

The target builds the wasm, regenerates the fixtures, bundles the runner with
esbuild into gitignored `gen/ort-runner.mjs`, and runs
`node --test packages/js/test/wasm-integration/ort.test.mjs`. The model
loader fetches over a local `127.0.0.1` HTTP server (same fetch path as the
browser); ORT resolves its bundled wasm from the package's own `file:` URL
(`ortWasmPath` is only set in the browser worker).

## What the pipeline really returned (2026-12-11, Node 26.13.0, go1.25.1,

onnxruntime-web 1.26.0 WASM EP, fixture `ktp-clean.png`)

`meta.status=partial`, `meta.modelVersion=pp-ocrv6-small-spike`,
`meta.durationMs` ~3.2-3.5 s, no warnings. Detection found ALL 14 text lines
(one rec batch of 14 crops), so every `missing` field below is a recognition
text error on this 5x7 bitmap font (the label was misrecognized, so the
parser ignored the line), not a detection miss.

| Field            | value                | raw                     | confidence | status  |
| ---------------- | -------------------- | ----------------------- | ---------- | ------- |
| nik              | null                 | null                    | null       | missing |
| nama             | null                 | null                    | null       | missing |
| tempatLahir      | SINTETIS. 01-01-1990 | " SINTETIS. 01-01-1990" | 0.9915     | ok      |
| tanggalLahir     | null                 | null                    | null       | missing |
| jenisKelamin     | LAKI-LAKI            | " LAKI-LAKI"            | 0.9733     | ok      |
| alamat           | JL. SINTETIS NO. 1   | " JL. SINTETIS NO. 1"   | 0.9873     | ok      |
| rtRw             | null                 | null                    | null       | missing |
| kelurahan        | SINTETIS             | " SINTETIS"             | 0.9865     | ok      |
| kecamatan        | SINTETIS             | " SINTETIS"             | 0.9803     | ok      |
| agama            | null                 | null                    | null       | missing |
| statusPerkawinan | BELUM MENIKAH        | " BELUM MENIKAH"        | 0.9890     | ok      |
| pekerjaan        | PELAJAR MAHASISWA    | " PELAJAR MAHASISWA"    | 0.9876     | ok      |
| kewarganegaraan  | null                 | null                    | null       | missing |
| berlakuHingga    | SEUMUR HIDUP         | " SEUMUR HIDUP"         | 0.9735     | ok      |

Honest caveats:

- Regression gate, not accuracy: the test asserts the known 8-field set
  (`alamat`, `berlakuHingga`, `jenisKelamin`, `kecamatan`, `kelurahan`,
  `pekerjaan`, `statusPerkawinan`, `tempatLahir`) is `ok` on this fixture to
  catch wiring regressions in the detect -> rec -> parse pipeline. It does
  NOT assert the six currently-missing fields stay missing, and it is not an
  accuracy measure. Synthetic-only evidence; no accuracy claim.
- The comma in `TEMPAT/TGL LAHIR: SINTETIS, 01-01-1990` was read as a
  period, so the place/date split produced no `tanggalLahir` value.
- Digit-heavy lines (`NIK`, `RT/RW`) were detected but not parsed; their
  labels or values were misrecognized (raw lines are not exposed by the
  result contract, only per-field outcomes).
- Scale experiments: glyph scale 4 -> 6 fields ok, scale 6 -> 5, scale 5
  (default) -> 8. The fixture generator keeps scale 5.
- The Go wasm runtime keeps the Node event loop alive; the test exits
  explicitly after its assertions.

Raw report: `dist/ort-node/report.json` (gitignored).
