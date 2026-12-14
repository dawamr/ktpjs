# References

Context for the KTP OCR engine. Every entry is **reference only**: read for
ideas, never a dependency, never copied or ported. Per
`docs/superpowers/specs/2026-12-10-ktp-ocr-engine-design.md` §1, the engine is
an independent implementation; existing projects are technical references. No
code from these projects enters this repository.

## Owner-provided dataset: wilayah region codes

- **Source path:** `models/wilayah/wilayah.csv`.
- **Approval:** The project owner confirmed this is their own data and approved it for NIK region checks and for committing to this repository.
- **Observed:** 2026-12-10. UTF-8 CSV, header exactly `kode,nama`, 98,247 lines including the header (98,246 data rows), 2,167,198 bytes. Codes observed at 2-, 4-, 6-, 8-, and 10-digit lengths; generated NIK region table includes only rows with six ASCII digits.
- **Provenance/license limits:** No upstream origin or license details beyond the owner's confirmation and approval are asserted; those details remain undocumented. This dataset is separate from the `ktp-kit` reference above and is not claimed to originate from it.
- **Use:** `scripts/generate-wilayah.go` validates and generates only the compact six-digit code table in `internal/validation/wilayah_data.go`. The full CSV is not embedded in WASM. No network access is used. Generation logic is shared by the script and the tests via `internal/wilayahgen`.

## WASM binary size baseline

- **Measured:** 2026-12-10. `GOOS=js GOARCH=wasm go build ./cmd/wasm` produces a 1,781,260-byte raw binary (527,543 bytes gzip), before `cmd/wasm` imports the generated region table (`internal/validation/wilayah_data.go`). A same-day re-verification build measured 1,781,265 bytes raw / 527,532 bytes gzip (`gzip -c` default level); the few-byte drift is from intervening commits, not the table.
- **Post-integration measurement (2026-12-10, Task 6):** `cmd/wasm` still does NOT import the region table in Phase 2 (the WASM bridge is Phase 3), so the table was measured with temporary scratch binaries in this module, built with the same toolchain and `GOOS=js GOARCH=wasm go build`, then deleted. gzip is `gzip -c` default level. Raw/gzip bytes, same Go toolchain:

  | Scratch binary                                                             | Raw bytes | gzip bytes |
  | -------------------------------------------------------------------------- | --------- | ---------- |
  | `cmd/wasm` as shipped today (no table, no parser/validation)               | 1,781,265 | 527,548    |
  | harness baseline: `fmt`-only scratch main                                  | 2,495,070 | 727,879    |
  | harness + `internal/validation` (region table, `ValidateNIK`)              | 2,785,168 | 794,024    |
  | harness + `internal/parser` + `internal/validation` (full Phase 2 Go core) | 3,419,796 | 958,817    |

  Reading: the region-table/validation delta over the fmt-only harness is about +290 KB raw / +66 KB gzip; the parser adds about +635 KB raw / +165 KB gzip on top. These scratch numbers include harness overhead (`fmt`/`reflect`, `strconv`, `time`, `regexp`) that the shipped `cmd/wasm` does not import, so they are upper bounds on the Phase 2 core cost, not the shipped WASM size. No size budget exists; these are measurements only.
- **Re-measure required:** when `cmd/wasm` starts importing the parser/validation packages (Phase 3 bridge), re-measure the real `cmd/wasm` binary and update this record.

## ktp-kit

- **Links:** npm <https://www.npmjs.com/package/ktp-kit> · repo
  <https://github.com/Khusyasy/ktp-kit> (package dir `packages/ktp-kit`)
- **Version looked at:** `0.4.2`, latest on npm (published 2026-12-01). As of
  2026-12-11 it is ALSO a pinned devDependency of `examples/react` only, for
  the opt-in Compare mode (same image through our SDK and ktp-kit, agreement
  display). Isolation rules: never imported by `packages/js` or the Go code,
  never in the SDK bundle, no ktp-kit source in this repo. Details in
  `examples/react/README.md` (Compare mode section).
- **License:** Apache-2.0, stated on npm and in the repo `LICENSE`. Bundled
  parts carry their own notices: PP-OCRv6 detector/recognizer and DocAligner
  Apache-2.0, region codes MIT, onnxruntime-web and brotli-dec-wasm MIT,
  jpeg-js BSD-3-Clause (`THIRD_PARTY_NOTICES.md`).
- **What it does:** offline Indonesian KTP OCR in the browser and Node. Guided
  camera capture plus gallery upload, returns JSON with all 16 printed fields,
  issue city/date and the Kemendagri region code. No upload, no API; the photo
  stays on the device.

**Approach.** Card-corner detection (DocAligner lcnet100, int8) -> straighten
to a fixed 856x540 card -> PP-OCRv6 small text detection -> each line read by a
PP-OCRv6 small recognizer fine-tuned on synthetic KTP lines, output cut to 47
classes (46 KTP characters + blank) -> row reconstruction -> field parsing ->
snapping to official lists and region names -> NIK cross-checks. Runtime is
ONNX Runtime Web (WASM); models are brotli compressed and cached on first load.
Parsing runs in named layers, each independently runnable/skippable with
oracle inputs: `readRows` (OCR items -> raw per-field text) -> `parseFields`
(cleanup) -> `checkNik` (fill/verify from NIK) -> `snapWilayah` (official
region names), then `accept` / `validate`.

**Field set (result keys).** `nik`, `nik_valid`, `nama`, `tempat_lahir`,
`tanggal_lahir`, `jenis_kelamin`, `golongan_darah`, `alamat`, `rt_rw`,
`kelurahan_desa`, `kecamatan`, `kabupaten_kota`, `provinsi`, `agama`,
`status_perkawinan`, `pekerjaan`, `kewarganegaraan`, `berlaku_hingga`,
`kota_terbit`, `tanggal_terbit`, `kode_wilayah`. Dates are `DD-MM-YYYY`;
unreadable fields are `null`; names follow common Indonesian KTP OCR APIs
(VIDA, GLAIR).

**Confidence and errors.** `perlu_dicek` holds per-field reason codes, not
scores: `nik_mismatch`, `from_nik`, `low_confidence`, `unstable`, `not_read`,
`region_mismatch`, `region_unknown`. `info.ktp_score` (0-1) is the share of 10
checks that pass (NIK validity, birth date/sex vs NIK, province/region vs NIK,
kecamatan under kabupaten, agama / status / pekerjaan on official lists,
berlaku_hingga form); below 0.5 the capture element asks for a retake
(`min-ktp-score`). Confidence values exist only for free-text fields (`nama`,
`alamat`, `tempat_lahir`, `rt_rw`); snapped fields are cross-checked instead,
so a confidence number there would be meaningless.

### Observations for our design

1. **Fixed-layout row reconstruction is the key trick.** After straightening,
   labels and values are separated by a value-column x-threshold on the fixed
   card, then lines are grouped into rows by vertical proximity and label
   similarity. Worth reimplementing independently with our own geometry model;
   keep an explicit "no reliable row" path.
2. **Layer separation with oracle inputs is a good testability pattern.** Each
   stage can be skipped and fed known-good input (`rows`, `parsed`), which makes
   parser fixtures cheap. Adopt the same layering (rows -> parse -> cross-check
   -> region snap) under our own contracts.
3. **Restrict the recognizer charset.** ktp-kit cut PP-OCRv6 to 46 KTP
   characters, with a digit-confusion map (`O/o/D/Q -> 0`, `I/l/|/! -> 1`,
   `S -> 5`, `B -> 8`, `Z -> 2`, `G -> 6`). Likely a bigger accuracy lever than
   post-hoc correction; re-derive the set from our own metrics.
4. **NIK anchors validation, not silent filling.** Rules: 16 digits, province
   11-96, day +40 for female, reject trailing `0000`; birth date/sex/province
   checked against the NIK. Filled-from-NIK values are flagged `from_nik` and
   excluded from checks, matching our no-silent-fix anti-goal.
5. **Fuzzy snap to official lists repairs OCR but can mask errors.** Ratios
   ~0.7-0.9 against agama/status/pekerjaan/region vocabularies; raw spacing is
   kept on kecamatan/kelurahan when letters match. A wrong read close to a valid
   value becomes indistinguishable from a correct one: plan per-field provenance.
6. **Network behaviour.** No upload/telemetry claimed; the runtime makes no
   off-origin requests (same-origin assets from `base` only). `wasm_exec.js`
   is a trust boundary: it is loaded from the same origin before the hash
   check can run. Traffic is a one-time
   ~7.1 MB model+runtime download, cached via Cache API, then offline. Multi-core
   needs COOP/COEP (`same-origin` / `require-corp`); without it reads are ~3x
   slower. We self-host with SHA-256 and make any fetch explicit.

### Unverified / cautions

- README benchmark figures (96.2% of NIK lines exact, 85.0% of all text lines
  exact on 2,400 generated lines) are **author-reported**, not independently
  reproduced here; real-photo accuracy is unknown and varies.
- "No upload / no third party" is a README/PRIVACY claim, not an audited code
  path here. Exact model sizes, thresholds and layer behaviour were read from
  the public source for context only; they are not a spec to match.
