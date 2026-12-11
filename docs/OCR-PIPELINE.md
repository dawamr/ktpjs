# OCR Pipeline

**Status: Phase 2 core implemented (Go-native, no OCR).** The image
preprocessing primitives, text-line parser and structural NIK validation are
implemented and tested. No OCR, no model inference, no ONNX Runtime Web and
no WASM bridge exist yet: those are Phases 3-4. The parser consumes
already-recognized text lines; nothing in this repo reads text from an image.

## Stages

| #   | Stage                                                                  | Package                                | Phase | Status                                                                                |
| --- | ---------------------------------------------------------------------- | -------------------------------------- | ----- | ------------------------------------------------------------------------------------- |
| 1   | Image input abstraction (decode, normalize, resize, tensor conversion) | `internal/image`                       | 2     | implemented (primitives)                                                              |
| 2   | Preprocessing (alignment, field-region extraction)                     | `internal/image`, `internal/detection` | 2     | not yet implemented                                                                   |
| 3   | Document detection + text-box postprocessing                           | `internal/detection`                   | 4     | not yet implemented                                                                   |
| 4   | Text recognition (CTC decode)                                          | `internal/recognition`                 | 4     | not yet implemented                                                                   |
| 5   | Parsing (text to KTP fields)                                           | `internal/parser`                      | 2     | implemented (text lines)                                                              |
| 6   | Validation (NIK structure, dates, region codes)                        | `internal/validation`                  | 2     | implemented (structural)                                                              |
| 7   | Pipeline orchestration behind `Detector`/`Recognizer`                  | `internal/pipeline`                    | 3–4   | interfaces only                                                                       |
| 8   | WASM bridge (Promise return, worker lifecycle)                         | `cmd/wasm`                             | 3     | stub only; async-bridge spike done (ADR-0001 addendum), production bridge not started |
| 9   | ONNX Runtime Web integration                                           | adapter                                | 4     | not yet implemented                                                                   |

## What is implemented now (Phase 2)

- **Image input/preprocessing primitives** (`internal/image`): stdlib PNG/JPEG
  decode to tightly packed RGB8, deterministic nearest-neighbor resize, CHW
  float32 normalization in `[0,1]`, tensor adaptation. Generic preprocessing
  only: no document detection or alignment.
- **Normalization** (`internal/parser`): field-specific, deterministic,
  unambiguous whitespace/format/alias normalization. `Raw` is preserved
  verbatim; only `Value` changes.
- **Parser on text lines** (`internal/parser`): `ParseLines` turns
  already-recognized text lines into the full result contract, all 14 fields,
  with duplicate/missing/malformed label handling and status semantics.
  No OCR, no image input, no model calls.
- **Structural NIK validation** (`internal/validation`): 16 ASCII digits,
  six-digit region prefix from the generated wilayah table, birth-date
  structure (female day +40, two-digit year with both centuries 19YY/20YY
  accepted per the resolved owner decision), and consistency warnings
  against `tanggalLahir`/`jenisKelamin`. Structural
  only; never proof of identity. Known limits: the NIK encodes a two-digit
  year, so the century is not structural evidence (leap-day 29 Feb is valid
  when either 19YY or 20YY is a leap year; DOB mismatch only when day,
  month, or year matches neither reading); and
  multi-line alamat is not joined (the value stops at the next recognized
  label).

## Stage details

1. **Input abstraction.** File/Blob/ImageBitmap/HTMLCanvasElement to a
   normalized pixel buffer. Buffer lives only for the duration of the call.
2. **Preprocessing.** Straighten the card, extract field regions. The
   fixed-layout row reconstruction trick (labels/values split by a value-column
   threshold, lines grouped by proximity) is a reference idea from
   `docs/REFERENCES.md`, to be reimplemented independently with our own
   geometry model and an explicit "no reliable row" path.
3. **Detection.** Text-box detection on the aligned card; postprocessing to
   line boxes. Model and thresholds are decided in Phase 4.
4. **Recognition.** CTC decode per line. The recognizer charset restriction
   (46 KTP characters + blank, with a digit-confusion map) is a candidate
   lever to re-derive from our own metrics.
5. **Parsing.** Named layers, each independently runnable/skippable with
   oracle inputs: rows -> parse -> cross-check. Keeps parser fixtures cheap.
   Implemented in Phase 2 at the text-line level: the parser takes
   already-recognized lines (its input is not OCR output produced here).
6. **Validation.** NIK: 16 digits, plausible region-code prefix, valid birth
   date (female day +40), consistency with `tanggalLahir` and `jenisKelamin`
   as warnings. Structural only; never proof of identity. Implemented in
   Phase 2 against the generated wilayah table.
7. **Orchestration.** Approach B: Go owns the pipeline behind
   `Detector`/`Recognizer`; fallback A (JS orchestration, Go function
   library) if the Phase 3 spike fails. See `docs/ARCHITECTURE.md` and
   ADR-0001 once written.
8. **WASM bridge.** First the async-bridge spike (goroutine lifecycle,
   Promise resolve/reject, callbacks, worker termination, deadlocks),
   recorded in ADR-0001.
9. **ONNX Runtime Web.** Baseline single-threaded WASM; threads/SIMD/WebGPU
   optional and require cross-origin isolation, which is not assumed.

## Evaluation harness (skeleton)

`internal/eval` is a skeleton for the CER and field-exact-match harness: pure
metrics (`FieldExactMatch`, `CER`, `Summary`), no dataset loader, no network.
It runs only on explicitly authorized evaluation data later (directory layout
and gold JSON schema in `internal/eval/README.md`). It must never be run on
synthetic fixtures to produce an accuracy claim, and it never reads
`dummy-sample-ktp/`. See also `internal/eval/README.md`.

## Failure semantics (contracted in Phase 1)

- A failed field never fails the document; `partial` is a normal outcome.
  `failed` means the pipeline could not run at all (e.g. no document found).
- Extraction failure (`missing`/`unreadable`) is distinct from structural
  validation failure (`invalid` + a `Warning` with a stable code).
- Uncertain values are never auto-corrected; a suggestion, if ever offered,
  is a separate `warning.suggestion`, not a replaced `value`.
- No document-level confidence in v1.
- Output is unverified; NIK validation is structural only.
