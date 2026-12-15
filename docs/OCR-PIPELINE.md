# OCR Pipeline

**Status: Phase 4 model spike implemented (2026-12-11).** The image
preprocessing primitives, text-line parser and structural NIK validation
are implemented. The OCR path is real end to end: DB text-box
postprocessing and crop/resize (`internal/detection`), CTC decode
(`internal/recognition`), pipeline orchestration behind
`Detector`/`Recognizer`, the WASM bridge, and ONNX Runtime Web (PP-OCRv6
small det + rec, single-threaded WASM EP) inside the SDK worker. Evidence
boundary: synthetic-only (`cmd/synthgen` fixtures); no accuracy claim;
Node + HeadlessChrome only; Safari/Firefox untested; model license
sign-off open. KTP alignment (stage 2) is not yet implemented.

## Stages

| #   | Stage                                                                  | Package                                | Phase | Status                                                                                                   |
| --- | ---------------------------------------------------------------------- | -------------------------------------- | ----- | -------------------------------------------------------------------------------------------------------- |
| 1   | Image input abstraction (decode, normalize, resize, tensor conversion) | `internal/image`                       | 2     | implemented (primitives)                                                                                 |
| 2   | Preprocessing (alignment, field-region extraction)                     | `internal/image`, `internal/detection` | 2     | crop + shallow deskew implemented; perspective alignment not yet implemented                             |
| 3   | Document detection + text-box postprocessing                           | `internal/detection`                   | 4     | spike implemented (DB postprocess + crop/resize; axis-aligned bounds; opt-in quad crop for tilted lines) |
| 4   | Text recognition (CTC decode)                                          | `internal/recognition`                 | 4     | spike implemented (decodes rec ONNX output; probabilities, no softmax)                                   |
| 5   | Parsing (text to KTP fields)                                           | `internal/parser`                      | 2     | implemented (text lines, plus structured rows for the layout path)                                       |
| 5b  | Row reconstruction (rows, label/value split, continuations)            | `internal/layout`                      | 4     | implemented (pure geometry; runs between decode and parse when `Layout` is on)                           |
| 6   | Validation (NIK structure, dates, region codes, numeric repair)        | `internal/validation`                  | 2–4   | implemented (structural)                                                                                 |
| 7   | Pipeline orchestration behind `Detector`/`Recognizer`                  | `internal/pipeline`                    | 3–4   | implemented; wired to real Go stages and the ORT runner in the Phase 4 spike                             |
| 8   | WASM bridge (Promise return, worker lifecycle)                         | `cmd/wasm`                             | 3     | implemented (promise bridge + production entry; fake runner is legacy-shim only)                         |
| 9   | ONNX Runtime Web integration                                           | adapter                                | 4     | spike implemented (ORT Web 1.26.0, WASM EP, numThreads=1; Node + HeadlessChrome only)                    |

## What is implemented now (Phases 2–4 spike)

- **Image input/preprocessing primitives** (`internal/image`): stdlib PNG/JPEG
  decode to tightly packed RGB8, deterministic nearest-neighbor and bilinear
  resize, CHW float32 normalization in `[0,1]`, tensor adaptation. Generic preprocessing
  only: no document detection or alignment.
- **DB postprocess + crop/resize** (`internal/detection`, Phase 4 spike):
  `Boxes` thresholds the detector probability map, labels 8-connected
  components, unclips axis-aligned boxes and maps them to image space;
  `CropResize` crops, resizes to height 48 with bilinear interpolation,
  pads and normalizes to `[N,3,48,W]` (BGR channel order). Optional quad
  path (`DBDetector.UseQuads`, off by default): `BoxesQuads` fits a rotated
  quad per component (bounds unchanged) and `CropResizeQuads` rectifies it
  into a horizontal crop, so tilted lines reach the recognizer straight
  while returned geometry stays axis-aligned.
- **CTC decode** (`internal/recognition`, Phase 4 spike): `CTCDecoder`
  turns rec output `[N,T,C]` into `parser.TextLine` values with blank/repeat
  collapse and mean confidence; the charset comes from the verified rec ONNX
  metadata, never hardcoded.
- **Normalization** (`internal/parser`): field-specific, deterministic,
  unambiguous whitespace/format/alias normalization. `Raw` is preserved
  verbatim; only `Value` changes.
- **Parser on text lines** (`internal/parser`): `ParseLines` turns
  already-recognized text lines into the full result contract, all 14 fields,
  with duplicate/missing/malformed label handling and status semantics.
  No OCR, no image input, no model calls. `ParseRows` is the structured-row
  form used by the layout path (same semantics, label/value already split).
- **Row reconstruction** (`internal/layout`, Phase 4): pure-Go, geometry
  only. `GroupRows` clusters decoded lines by center-y (tolerance
  0.55 x median box height), `ValueColumn` estimates the value-column x,
  `SplitRow` splits label/value (first colon, else nearest space to the
  proportional cut), and `AttachContinuations` joins label-less continuation
  rows under alamat/nama/pekerjaan. No OCR correction, no vocabulary beyond
  the alamat wrap prefix. The pipeline runs it between decode and parse when
  `Pipeline.Layout` is on (real runs); `Layout: false` keeps the exact
  Phase 4 legacy behavior.
- **Numeric repair** (`internal/validation`, Phase 4): `RepairNIK` strips
  separators, maps a small explicit OCR confusion set to digits, and accepts
  a candidate only when it passes structural `ValidateNIK`; no digit is ever
  inserted. The pipeline's `RepairNumericFields` applies it to the NIK
  (repaired value keeps status `invalid` with a `NIK_REPAIRED` warning, the
  original as suggestion) and a structurally-gated confusion cleanup to
  numeric-only date values. Free text is never touched.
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
   The SDK scales oversized frames down before transfer (`packages/js/src/normalizeInput.ts`):
   the long side is clamped to 2048 px with aspect ratio preserved and
   deterministic integer rounding. This keeps 12 MP phone photos (~3024x4032)
   working while the detector still gets far more than its 736 px short-side
   requirement, and it bounds main-thread RGBA memory (~33 MB instead of
   ~48 MB). Blobs decode with EXIF orientation applied. Hard DoS caps
   (64 MP, 16384 px per side, matching Go `image.MaxDimension`) reject with
   `KtpUnsupportedInputError`. Detector boxes are mapped to the frame the Go
   core receives; the SDK result contract exposes no coordinates.
2. **Preprocessing.** Straighten the card, extract field regions. Orientation
   is handled without a model: `image.Rotate` provides exact 90/180/270
   quarter turns (pure Go, checked allocation) and the pipeline runs a
   bounded, deterministic orientation pass described next. Homography/perspective
   alignment (DocAligner + warp) is still not yet implemented.
   The
   fixed-layout row reconstruction trick (labels/values split by a value-column
   threshold, lines grouped by proximity) is a reference idea from
   `docs/REFERENCES.md`, to be reimplemented independently with our own
   geometry model and an explicit "no reliable row" path.
   **Orientation pass (implemented, text score only).** `Pipeline.Run`
   scores the straight result from OCR output that already exists: KTP label
   text in the decoded lines, a valid NIK, and the count of `ok` fields,
   model-free and deterministic. Only when that score is low and the straight
   pass actually decoded letters does it try bounded rotation candidates:
   portrait tensors try 90/180/270 in a fixed order, landscape tensors try
   only 180. Each candidate rotates the tensor in place and re-runs the same
   stages; a candidate wins only on a strictly higher score (ties keep the
   straight result), the best candidate is chosen across every tried angle, and
   the pass stops early only at a readable candidate (at least one ok field and
   a non-low score). Label text alone can reach the threshold with no parsed
   field, so a label-hit-only candidate never ends the search and the remaining
   bounded turn still runs. Candidate stage failures are ignored (the straight result survives); cancellation
   returns `CANCELLED`. A strong straight card pays no extra inference, and
   the result API and warning order are unchanged (no new warning codes).
   Evidence: synthetic pipeline tests only; no accuracy claim, and rotated
   photo results stay `unverified`.
   **Deskew pass (implemented, shallow skew only).** After the orientation
   pass picks the winning tensor, `Pipeline.Deskewer` (when set) estimates the
   text-baseline lean from the decoded line boxes and, if the lean is
   measurable (at least 2 degrees and inside 45), rotates the tensor about its
   center by the opposite angle and rescans it once. The estimate is robust by
   construction, not by luck: it takes the weighted mode of the slopes between
   box centers of similar height (same-row pairs; a far pair is weighted by its
   horizontal span), so a card that is a grid of rows and columns does not
   collapse to a zero lean the way a single global line fit would. Rotation
   keeps the canvas size and fills out-of-source samples with a constant white
   pad, never wrapping or cropping, so text near a rotated edge survives. The
   straightened rescan replaces the winning result only when it scores strictly
   higher; a tie, a weak estimate, or a stage error keeps the winning result
   untouched, and cancellation returns `CANCELLED`. This is a rotation
   primitive: it does not model perspective, and a photo taken at an angle
   still needs the (not yet implemented) homography stage.
   **Corner detector (implemented, postprocessing only).** `internal/alignment`
   postprocesses the DocAligner lcnet100 corner model (Apache-2.0, DocsaidLab;
   ONNX forward via the JS ORT runner, not Go). `PreprocessCorners` letterboxes
   an RGB8 frame to the model's `[1,3,256,256]` planar input with bilinear
   resize and black padding; `CornerDetector.DetectFromHeatmaps` reads the four
   `128x128` heatmaps in TL, TR, BR, BL order, takes each corner's peak, gates
   it on a tunable confidence threshold, maps it back through the letterbox
   geometry to source pixels, and validates a non-zero-area quad. Empty, NaN,
   out-of-range, low-confidence, or degenerate output fails closed so the
   pipeline keeps the current path with a warning rather than failing OCR;
   results stay `unverified`, evidence is synthetic-only, and the homography
   warp is a separate stage.
   **Card warp (implemented, geometry only).** `alignment.WarpCard` maps four
   card corners (TL, TR, BR, BL, source pixels) onto the corners of the
   canonical `856x540` canvas through a projective homography solved with
   partial-pivoting Gauss elimination, and samples the source bilinearly at
   each destination pixel center with edge clamping. The quad is validated
   before any allocation: duplicate, crossed, collinear or zero-area corners
   and sliver quads are rejected, as is a homography whose projective
   denominator is not positive on the canvas, and the output size is bounded
   and budget-checked like the image primitives. Alignment failure returns an
   error for the caller's fallback path, never an OCR failure; results stay
   `unverified`, evidence is synthetic-only, and no accuracy claim is made.
3. **Detection.** Text-box detection on the aligned card; postprocessing to
   line boxes. The Phase 4 spike uses the PP-OCRv6 small det model with
   `detection.DefaultDBParams()` (thresh 0.3, box thresh 0.5, unclip 1.6,
   min size 3) with axis-aligned line boxes by default (opt-in quad crop
   straightens tilted lines without changing the returned boxes). KTP alignment is still not
   implemented; the detector runs on the input image as-is.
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
