# OCR Pipeline (planned)

**Status: not yet implemented.** Phase 1 ships only the contracts and
interfaces; every stage below is planned work for Phases 2–4 and must not be
described as done anywhere else.

## Planned stages

| #   | Stage                                                                  | Package                                | Phase | Status              |
| --- | ---------------------------------------------------------------------- | -------------------------------------- | ----- | ------------------- |
| 1   | Image input abstraction (decode, normalize, resize, tensor conversion) | `internal/image`                       | 2     | not yet implemented |
| 2   | Preprocessing (alignment, field-region extraction)                     | `internal/image`, `internal/detection` | 2     | not yet implemented |
| 3   | Document detection + text-box postprocessing                           | `internal/detection`                   | 4     | not yet implemented |
| 4   | Text recognition (CTC decode)                                          | `internal/recognition`                 | 4     | not yet implemented |
| 5   | Parsing (text to KTP fields)                                           | `internal/parser`                      | 2     | not yet implemented |
| 6   | Validation (NIK structure, dates, region codes)                        | `internal/validation`                  | 2     | not yet implemented |
| 7   | Pipeline orchestration behind `Detector`/`Recognizer`                  | `internal/pipeline`                    | 3–4   | interfaces only     |
| 8   | WASM bridge (Promise return, worker lifecycle)                         | `cmd/wasm`                             | 3     | stub only           |
| 9   | ONNX Runtime Web integration                                           | adapter                                | 4     | not yet implemented |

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
6. **Validation.** NIK: 16 digits, plausible region-code prefix, valid birth
   date (female day +40), consistency with `tanggalLahir` and `jenisKelamin`
   as warnings. Structural only; never proof of identity.
7. **Orchestration.** Approach B: Go owns the pipeline behind
   `Detector`/`Recognizer`; fallback A (JS orchestration, Go function
   library) if the Phase 3 spike fails. See `docs/ARCHITECTURE.md` and
   ADR-0001 once written.
8. **WASM bridge.** First the async-bridge spike (goroutine lifecycle,
   Promise resolve/reject, callbacks, worker termination, deadlocks),
   recorded in ADR-0001.
9. **ONNX Runtime Web.** Baseline single-threaded WASM; threads/SIMD/WebGPU
   optional and require cross-origin isolation, which is not assumed.

## Failure semantics (contracted in Phase 1)

- A failed field never fails the document; `partial` is a normal outcome.
  `failed` means the pipeline could not run at all (e.g. no document found).
- Extraction failure (`missing`/`unreadable`) is distinct from structural
  validation failure (`invalid` + a `Warning` with a stable code).
- Uncertain values are never auto-corrected; a suggestion, if ever offered,
  is a separate `warning.suggestion`, not a replaced `value`.
- No document-level confidence in v1.
- Output is unverified; NIK validation is structural only.
