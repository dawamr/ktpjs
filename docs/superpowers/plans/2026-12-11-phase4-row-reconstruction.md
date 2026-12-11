# KTP OCR Engine: Phase 4 Row Reconstruction Plan

> **For agentic workers:** Execute tasks in order unless marked parallel. Use TDD where applicable. This plan implements row reconstruction and numeric-field repair only: no model change, no card alignment, no fine-tuning, no commit. The coordinator commits.

**Goal:** Reach field-level parity or better than ktp-kit 0.4.2 on the local real samples (`dummy-sample-ktp/`, 6 images, local-only, never committed/copied/printed), with no regression on the synthetic fixtures gated by `make test-ort-node`. The Phase 4 diagnosis (`docs/research/phase4-real-sample-diagnosis.md`) shows the root cause is architectural: no row reconstruction, and the parser demands "LABEL: value" inside one detected box. An out-of-pipeline row-merge experiment lifted the baseline from 1-2/14 to 10-14/14 without touching the parser; the remaining gap is label/value column separation, multi-line alamat, and numeric-field repair.

**Architecture (unchanged):** Approach B. Go owns pre/post-processing and orchestration behind `Detector`/`Recognizer`/`TextDecoder`. Only the neural forward pass crosses the JS runner boundary. The result contract (`pkg/ktp`, ADR-0004) is untouched: 14 fields, `FieldResult` statuses, warning codes, `verification: 'unverified'`.

**Tech Stack:** Go 1.25, Node 26 LTS, TypeScript/Vitest/Biome, `onnxruntime-web` (pinned, existing), WASM EP. No new Go dependency. Evidence: Node + HeadlessChrome only; Safari/Firefox untested.

**Spec:** `docs/research/phase4-real-sample-diagnosis.md` (owner-approved direction); `docs/OCR-PIPELINE.md`; `docs/ARCHITECTURE.md`; ADR-0001/0003/0004; Phase 4 model-spike plan for format.

**Evidence boundary:** `dummy-sample-ktp/` is read only at run time by the LOCAL-ONLY parity harness on the owner's machine. No image, value, or field text from it enters Git, docs, CI, logs, or this plan. Synthetic fixtures stay the only committed evidence.

**Reference only (no code copied):** ktp-kit 0.4.2 under `examples/react/node_modules/ktp-kit/src` (readable, unlicensed-for-copying reference). Ideas described, not ported: (a) row reconstruction: sort items by center-y, merge into rows when |centerY - previous row centerY| < 0.55 x median box height; sort within a row by x; (b) label/value split: estimate a value-column x (median left edge of candidate value boxes; else ~0.237 x card width); boxes starting at/after it are values, boxes ending at/before it are labels, wide boxes are split at the first colon else at the nearest space to the proportional x cut; (c) NIK digit repair: strip separators, map OCR confusions (`OoDQIl|!SsBZzbG` -> digits) in numeric fields only, take 16-digit runs, prefer candidates with ≥8 digits, validate and fall back; (d) region snap: score text against official wilayah names (normalized letters, prefix stripped) with a ratio threshold and pick a child of the already-snapped parent; (e) multi-line address: continuation lines with an empty label are appended to the previous value (wrapped fields: nama, alamat, pekerjaan); (f) layering: rows -> parse -> nik -> wilayah, each skippable with oracle inputs.

## Global Constraints

- `dummy-sample-ktp/` never enters Git, docs, tests, CI, logs, or any report. No values in terminal output; the harness prints counts only (Task 8).
- Result contract unchanged. No new field, no new required status, `meta.verification` stays `'unverified'`. New warning codes are additive and must be added to ADR-0004's list and the shared contract fixtures.
- No invented data. No digit is fabricated: ambiguous NIK repairs stay unreadable/invalid with a warning. No fuzzy snapping of free text.
- No new Go or JS dependency. The layout package is pure Go, importable without OCR.
- Pipeline interfaces are unfrozen and may change here (ADR-0001); the public `pkg/ktp` contract may not.
- Synthetic regression gate: `make test-ort-node` stays green.
- No commit. Coordinator commits path-scoped.

## Decisions recorded by this plan

1. **Box geometry carrier:** `parser.TextLine` gains optional `Box *Box` (`X0,Y0,X1,Y1`, image coordinates). `Detector` returns boxes alongside the batch; `CropResize` returns the ordered boxes so batch row `i` maps to box `i`. `Recognizer` keeps its signature and order. `TextDecoder` copies box `i` into `TextLine` `i`. This is the minimal carrier that keeps the neural boundary tensor-only.
2. **Row reconstruction lives in a new `internal/layout` package,** called by `pipeline.Run` between `Decode` and parse. The parser never sees geometry.
3. **Parser gains `ParseRows`** for structured rows; `ParseLines` keeps its exact current behavior (single-line form, row-merging NOT implicit) so existing tests and direct parser users see no change.
4. **NIK repair is a separate, opt-in step in `validation`** called by the pipeline after parsing. Repair is accepted only when the repaired string is structurally valid; the repair is always recorded as a warning (see Task 6 and the owner decisions).
5. **Parity harness is a local script,** not a CI target, not in `make ci`.

### Task 1: Carry box geometry Detector -> Decoder [parallel with Tasks 2, 3, 4, 6]

**Files:**
- Modify: `internal/parser/parse.go` (`TextLine` gains `Box`)
- Modify: `internal/pipeline/runtime.go` (`Detector` interface)
- Modify: `internal/detection/dbdetector.go`, `dbdetector_test.go`
- Modify: `internal/detection/crop.go`, `crop_test.go` (`CropResize` returns ordered boxes)
- Modify: `internal/recognition/ctc.go`, `ctc_test.go` (box copy, nil-safe)
- Modify: `cmd/wasm/main.go` (wiring only)
- Modify: `cmd/wasm/adapter_native_test.go` if the fake detector signature is used

**Interfaces - Produces:**

```go
// parser
type Box struct{ X0, Y0, X1, Y1 int } // inclusive min, exclusive max, image coords
type TextLine struct {
    Text       string
    Confidence *float64
    Box        *Box // nil when the source stage has no geometry (legacy/fake)
}

// pipeline
type Detector interface {
    Detect(ctx context.Context, in Tensor) (Tensor, []parser.Box, error)
}
// detection
func CropResize(src imgpkg.Image, boxes []Box, recHeight int) (pipeline.Tensor, []Box, error)
```

`Decode` copies `boxes[row]` into `TextLine.Box` when a box slice was supplied; the decoder must accept an optional order-preserving box list without changing the CTC math. Options: (a) `CTCDecoder` gains `DecodeBoxes(ctx, in, boxes)` and `Decode` delegates with nil; (b) `TextDecoder` interface becomes `Decode(ctx, in, boxes []parser.Box)`. Choose (b) only if no caller breaks; otherwise (a). Record the choice inline.

- [ ] **Step 1: Write failing tests.** `CropResize` returns boxes in the same order as batch rows (sorted top-to-bottom, left-to-right); the returned box for row `i` is the clamped source box. `DBDetector.Detect` returns the boxes from `CropResize` and the same tensor. `CTCDecoder` attaches `Box` for each row; nil boxes stay nil; box count mismatch returns a typed error. Legacy fake detector returns nil boxes and the pipeline still runs.
- [ ] **Step 2:** `go test ./internal/detection ./internal/recognition ./internal/parser ./internal/pipeline ./cmd/wasm` -> FAIL.
- [ ] **Step 3:** Implement the carrier. Update `cmd/wasm/main.go` and any fake detector in tests. Keep the JS boundary unchanged.
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal cmd`; `GOOS=js GOARCH=wasm go build ./cmd/wasm`.
- [ ] **Step 5:** Confirm result JSON on a fixture is byte-identical (contract untouched) except no new fields.

**Checks:** all Go tests; WASM build; contract fixtures unchanged; no `syscall/js` outside `cmd/wasm`.

**Review gate:** Go + contract review. Focus: order preservation batch-row <-> box, no contract change, nil-box legacy path, clamping consistency.

### Task 2: Layout row grouping [parallel with Tasks 1, 3, 4, 6]

**Files:**
- Create: `internal/layout/rows.go`, `rows_test.go`, `README.md`

**Interfaces - Produces:**

```go
// layout
type Row struct {
    Lines []parser.TextLine // x-ordered within the row
    CY    float64           // row center y (mean of box centers)
}
// GroupRows clusters lines by center-y proximity. Tolerance is
// 0.55 * median box height (median over all non-nil boxes). Lines without a
// box are dropped (counted in a returned stats value); rows are sorted by CY
// then by min x. Deterministic: sort is stable with a full tie-break.
func GroupRows(lines []parser.TextLine) ([]Row, Stats)
type Stats struct{ Input, WithoutBox, Rows int }
```

Empty input returns no rows, no error. One line is one row. Rows never merge across a y gap larger than tolerance. Tolerance is relative to median height, never a hardcoded pixel constant, so it scales with image resolution.

- [ ] **Step 1: Write failing tests:** two boxes same y -> one row; vertical gap > tolerance -> two rows; three heights 10/20/60 -> median 20, tolerance 11; empty -> empty; lines without boxes dropped and counted; deterministic order on ties; a tall box does not pull a distant line in.
- [ ] **Step 2:** `go test ./internal/layout` -> FAIL.
- [ ] **Step 3:** Implement `GroupRows`.
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal/layout`.

**Checks:** synthetic geometry only; determinism; no image/model import.

**Review gate:** algorithm review. Focus: median not mean, tolerance scaling, tie-break determinism, no panics on degenerate boxes.

### Task 3: Label/value column split and colon rules [parallel with Tasks 1, 2, 4, 6]

**Files:**
- Create: `internal/layout/split.go`, `split_test.go`

**Interfaces - Produces:**

```go
// SplitRow classifies a row's lines into a label column and a value column.
// The value column x is estimated from the row set: median of the left edges
// of boxes whose text starts with a field label or ':'; fallback 0.237 * card
// width (card width = max box X1 across all rows). A line starting at/after
// the column is a value; a line ending at/before it is a label; a line that
// crosses it is split at the first ':' after the label part, else at the
// space nearest the proportional x cut. Returns label text, value text, and
// the confidence of the line that carried the value.
func SplitRow(row Row, valueX int) (label, value string, conf *float64)
func ValueColumn(rows []Row) int
```

Rules: only the first colon splits; "Tempat/Tgl Lahir" keeps its slash label intact before the colon; colon-less wide lines split proportionally by character count over box width at the nearest space within +/-3 chars; a row with no label yields `label=""`, value from the value column. Text is returned verbatim (trim only); no OCR correction here.

- [ ] **Step 1: Write failing tests:** label box at x=35 and value box at x=189 -> `nama`/value; one wide box "Nama: BUDI" -> split at colon; colon-less "Nama BUDI" -> split at nearest space to the proportional cut; label-only row -> value empty; value-only row -> label empty; two value boxes in one row (left/right columns) joined with a space in x order; valueX fallback when no evidence.
- [ ] **Step 2:** `go test ./internal/layout` -> FAIL.
- [ ] **Step 3:** Implement `ValueColumn` and `SplitRow`.
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal/layout`.

**Checks:** pure functions; synthetic text/boxes; no vocabulary list here (field mapping stays in parser).

**Review gate:** algorithm review. Focus: no per-image constants, colon rules, verbatim text, deterministic join.

### Task 4: Multi-line continuation (alamat and wrapped fields) [parallel with Tasks 1, 2, 3, 6]

**Files:**
- Create: `internal/layout/join.go`, `join_test.go`

**Interfaces - Produces:**

```go
// AttachContinuations appends a row with an empty label to the previous
// labeled row when the previous field is in wrapFields (alamat, nama,
// pekerjaan) and the row starts in the value column. A continuation row under
// a non-wrapping field is left as its own row (parser ignores it). Joining is
// " " + trimmed text, x order preserved. Returns rows and the count joined.
func AttachContinuations(rows []Row, valueX int) ([]Row, int)
```

Wrapping is a policy set in layout, not in the parser. Synthetic fixtures decide the field-by-label lookup: the layout package may only use the raw label text prefix for "alamat" (case-insensitive) to decide wrapping; label-to-field mapping stays in parser. Continuations for nama/pekerjaan are allowed by policy but only alamat is required by this plan's evidence.

- [ ] **Step 1: Write failing tests:** alamat row + label-less row below -> one row, value joined; label-less row under `nik` -> separate row; two continuation rows -> all joined in y order; continuation in the label column (x < valueX) -> not joined; empty label-less row ignored.
- [ ] **Step 2:** `go test ./internal/layout` -> FAIL.
- [ ] **Step 3:** Implement `AttachContinuations`.
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal/layout`.

**Checks:** synthetic; no field vocabulary beyond the alamat prefix; deterministic.

**Review gate:** review with Task 3 (same package). Focus: no wrong-field merging, y order, empty-row handling.

### Task 5: Structured-row parser (label+value and legacy single-line) [sequential, after Tasks 2, 3, 4]

**Files:**
- Modify: `internal/parser/parse.go`, `parse_test.go`
- Modify: `internal/parser/README.md`

**Interfaces - Produces:**

```go
type Row struct {
    Label      string
    Value      string
    Confidence *float64
}
// ParseRows extracts fields from structured rows. Semantics mirror
// ParseLines: unknown labels ignored; empty value -> unreadable; duplicate
// labels same-value accepted once, conflicting values -> unreadable with no
// guessed value; "tempat/tgl lahir" splits at the comma into tempatLahir and
// tanggalLahir; meta stays partial, unverified.
func ParseRows(rows []Row) ktp.Result
```

`ParseLines` is unchanged: it keeps `splitLabelValue` on the raw text so single-line input and old tests behave identically. The row path bypasses `splitLabelValue` (layout already split label from value) but must re-validate the label against the same `fieldLabel` map. A label with a trailing ":" is trimmed before lookup. `Raw` for a row-parsed field is the value text verbatim.

- [ ] **Step 1: Write failing tests.** Row `{Label:"nama", Value:"BUDI"}` -> ok; `{Label:"", Value:"BUDI"}` -> ignored; `{Label:"tempat/tgl lahir", Value:"BANDUNG, 01-01-1990"}` -> tempatLahir ok + tanggalLahir ok; value without comma -> tempatLahir only; label with trailing ":" -> ok; duplicate conflicting labels -> unreadable; unknown label ignored; empty value -> unreadable; the full `ParseLines` regression suite passes unchanged.
- [ ] **Step 2:** `go test ./internal/parser` -> FAIL.
- [ ] **Step 3:** Implement `ParseRows`; keep `ParseLines` behavior byte-identical (run its full suite).
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal/parser`.

**Checks:** parser tests; contract fixtures unchanged; no geometry import in parser.

**Review gate:** parser-contract review. Focus: no behavior change in `ParseLines`, duplicate/conflict semantics, tempat/tgl split, verbatim `Raw`.

### Task 6: NIK/date digit repair and region snap [parallel with Tasks 1-5]

**Files:**
- Modify: `internal/validation/nik.go`, `nik_test.go` (or new `repair.go`, `repair_test.go`)
- Modify: `docs/adr/0004-result-contract-and-field-confidence.md` (additive warning codes only)
- Modify: shared contract fixtures for any new warning code

**Interfaces - Produces:**

```go
// repair.go (package validation)
// RepairNIK cleans one candidate NIK string: strips spaces/separators, maps
// OCR confusions (O->0, I->1, and a small explicit set) ONLY in numeric
// fields, and extracts 16-digit runs. Returns candidates; never inserts a
// digit. A candidate is accepted only when ValidateNIK passes (length,
// region prefix in the wilayah table, valid birth-date component). If exactly
// one candidate passes, the caller may use it as the field value with a
// NIK_REPAIRED warning carrying the original as suggestion. If zero or
// several pass, no value is changed: the field stays unreadable (no
// candidate) or invalid (length fails) with the existing warning codes.
func RepairNIK(raw string) (candidates []string)
// SnapNIKRegion checks the NIK region prefix against the wilayah table and
// returns the known 6-digit code for the prefix, or "" when unknown; it never
// rewrites the prefix from a fuzzy match alone.
func SnapNIKRegion(code6 string) string
```

Honesty rules: structural validation only, never identity verification; the repaired value is not "verified" and the warning says so. `VALUE` status `invalid` (not `ok`) whenever the accepted NIK needed repair; `unreadable` when no candidate exists and text was present; `missing` when no text. Region snap of printed kecamatan/kelurahan names is explicitly OUT of scope here (free-text snapping violates the no-fuzzy rule for v1; owner decision below).

- [ ] **Step 1: Write failing tests:** "3 2 1 4..." with spaces -> 16 digits; "O" -> 0, "I"/"l" -> 1 only inside numeric candidate context; a repaired string that passes `ValidateNIK` is accepted; a repaired string that fails region/date stays rejected; two passing candidates -> none accepted; no digits inserted ever (property: output length 16 only from existing characters + confusion map); `SnapNIKRegion` known prefix returns it, unknown returns "".
- [ ] **Step 2:** `go test ./internal/validation` -> FAIL.
- [ ] **Step 3:** Implement `RepairNIK`/`SnapNIKRegion`; add the `NIK_REPAIRED` warning code to ADR-0004 and the contract fixtures (Go + TS, one change).
- [ ] **Step 4:** `go test ./... && go vet ./... && gofmt -l internal/validation`; contract fixture sync test green.

**Checks:** validation tests; no fuzzy free-text snapping; warning codes additive and synced.

**Review gate:** contract + honesty review. Focus: no invented digits, repair gated by structural validity, warning wording never claims verification, ADR-0004 updated additively.

### Task 7: Wire layout into the pipeline [sequential, after Tasks 1, 2, 3, 4, 5, 6]

**Files:**
- Modify: `internal/pipeline/run.go`, `run_test.go`
- Modify: `internal/pipeline/README.md`
- Modify: `docs/OCR-PIPELINE.md` (stage 5 rows layer), `docs/ARCHITECTURE.md` (layout package)

**Interfaces - Produces:**

`Pipeline.Run` gains a `Layout bool` switch (default true for real runs; false keeps the exact Phase 4 behavior for the legacy fake and regression). With layout on:

```go
rows := layout.GroupRows(lines)
valueX := layout.ValueColumn(rows)
split := make([]parser.Row, 0, len(rows))
for _, r := range rows {
    label, value, conf := layout.SplitRow(r, valueX)
    split = append(split, parser.Row{Label: label, Value: value, Confidence: conf})
}
split, _ = layout.AttachContinuations(split, valueX) // continuation rows already merged
result := parser.ParseRows(split)
result.Warnings = append(result.Warnings, validation.RepairNumericFields(result.Fields)...)
```

`RepairNumericFields` applies `RepairNIK` to `nik` and confusion cleanup to numeric-only values of `tanggalLahir`/`berlakuHingga` (dates go through the existing normalizer first; repair is structural-validity-gated), then `AddNIKConsistencyWarnings` as today. Zero rows (no boxes at all) is not an error: the parser result is all-missing partial, per contract.

- [ ] **Step 1: Write failing pipeline tests** with a fake detector that returns boxes and a fake decoder: label+value in two boxes on one y -> field ok; no boxes (legacy) -> unchanged behavior; NIK box with confusions + structurally valid repair -> ok with warning; invalid NIK -> invalid with warning; empty lines -> all-missing partial.
- [ ] **Step 2:** `go test ./internal/pipeline` -> FAIL.
- [ ] **Step 3:** Implement the layout branch and `RepairNumericFields`.
- [ ] **Step 4:** `go test ./... && go vet ./... && GOOS=js GOARCH=wasm go build ./cmd/wasm && GOOS=js GOARCH=wasm go vet ./cmd/wasm`.

**Checks:** pipeline tests; legacy path byte-identical; WASM build; contract fixtures unchanged except new warnings.

**Review gate:** architecture review. Focus: layout only after decode, parser input never geometry, legacy switch, no contract change.

### Task 8: LOCAL-ONLY parity harness [sequential, after Task 7]

**Files:**
- Create: `packages/js/test/parity/parity-local.mjs` (driver), `packages/js/test/parity/README.md`
- Modify: `Makefile` (target `parity-local`, NOT in `ci`/`test`)
- Modify: `.gitignore` (`dist/parity/` if not covered)
- Reuse: `packages/js/test/wasm-integration/wasm-integration.test.mjs` patterns (wasm build, ORT runner, `createKtpOCR`)

**Interfaces - Produces:**

`parity-local.mjs` (run only on the owner's machine, never in CI):

1. Reads `dummy-sample-ktp/` at run time (path from `--samples-dir`, default `dummy-sample-ktp/`; refuses to run if the directory is absent or listed in Git: `git check-ignore` / `git ls-files` guard).
2. Runs our pipeline on each image through the production `createKtpOCR` (models + wasm, same path as `make test-ort-node`).
3. Runs ktp-kit 0.4.2 (devDependency of `examples/react`) on the same images.
4. Prints ONLY: per sample, our ok-count, ktp-kit ok-count, and per-field agreement categories `match | differ | missing` (field-level, no values, no names, no NIK). Output JSON under `dist/parity/` (gitignored) with the same categories only.
5. Exits nonzero if our ok-count < ktp-kit ok-count for any sample, once `--gate` is passed (gate off by default during bring-up).

Success definition: ours >= ktp-kit ok-count on every sample AND, on fields both engines read, agreement (same normalized value) is reviewed by the owner; differences are judged manually because there is no ground truth. The harness reports categories, the owner judges.

- [ ] **Step 1: Write failing schema tests** (`tests/scripts/parity-report.test.ts`): report contains only allowed keys (`sample`, `ours`, `ktpkit`, `fields.{fieldname: category}`), categories are only the three literals, no `value`/`raw`/text field anywhere, sample keys are indices not filenames.
- [ ] **Step 2:** `pnpm exec vitest run tests/scripts/parity-report.test.ts` -> FAIL.
- [ ] **Step 3:** Implement the driver; run it locally WITHOUT `--gate` to get baseline counts. Iterate Tasks 2-7 rules only against the printed categories.
- [ ] **Step 4:** Add the Makefile target (never in `ci`); README states the local-only boundary and the privacy rules.
- [ ] **Step 5:** Confirm `git status --porcelain` shows no new sample-derived file; `dist/parity/` ignored.

**Checks:** report schema tests; driver runs only locally; zero sample data in output or repo; gate semantics.

**Review gate:** privacy review. Focus: no value leaves the process except counts, path guard, gitignored output, gate opt-in.

### Task 9: Synthetic regression, overfitting guard, docs [sequential, last]

**Files:**
- Modify: `docs/research/phase4-real-sample-diagnosis.md` (follow-up note: implemented, counts categories only)
- Modify: `docs/OCR-PIPELINE.md`, `docs/ARCHITECTURE.md`, `docs/OPEN-DECISIONS.md`, `internal/layout/README.md`, `packages/js/test/parity/README.md`

**Overfitting guard:** the 6 local samples are few. Rules:
1. No per-image constant. Every threshold (tolerance ratio, column fraction, confusion map, ratio cutoffs) is a named constant with a justification, not tuned per sample.
2. Holdout: develop on 4 samples, keep 2 unseen; run the parity harness on the holdout only at the end (owner picks which 2 before Task 8's first run). A rule that improves the 4 but not the 2 is rejected.
3. No vocabulary expansion beyond the existing normalizer aliases and the wilayah table.
4. Any fix that only works on one sample is recorded as a limitation, not shipped.

- [ ] **Step 1:** Run `make test-ort-node` -> must stay green (synthetic regression). Fix regressions before continuing.
- [ ] **Step 2:** Run the parity harness on the holdout; record pass/fail per sample in the research doc (categories and counts only).
- [ ] **Step 3:** Full sweep:

```sh
go vet ./... && go test ./...
gofmt -l cmd internal
GOOS=js GOARCH=wasm go build ./cmd/wasm && GOOS=js GOARCH=wasm go vet ./cmd/wasm
make check && make lint && make test
make test-wasm && make test-ort-node
node scripts/check-docs.mjs
pnpm exec vitest run tests/scripts/parity-report.test.ts
```

- [ ] **Step 4:** Fix findings within 2 repair rounds; if a third would fail, stop and report the blocking assumption.
- [ ] **Step 5:** Self-review below; hand outcomes to the coordinator.

**Checks:** synthetic gate green; holdout result recorded honestly (pass or fail); docs updated; no sample data committed.

**Review gate:** final honesty review. Focus: overfitting guard applied, no per-image hacks, no accuracy claim beyond the defined parity metric, no sample data.

## Parallelism

- Task 1 ∥ Task 2 ∥ Task 3 ∥ Task 4 ∥ Task 6: box carrier (detection/recognition/pipeline), layout rows, layout split, layout join, validation repair. No shared files (Task 1 touches `parser.TextLine`; Tasks 2-4 only read it, so Task 1's `Box` type lands first in review order but tasks can proceed against the declared type).
- Task 5 after Tasks 2-4 (needs the `Row` shape from layout's output contract, declared here; the parser task only depends on the declared type, so it may start with Tasks 2-4 if the type is agreed).
- Task 7 after Tasks 1-6: wires everything.
- Task 8 after Task 7. Task 9 last.

**Shared files to coordinate:** `internal/parser/parse.go` (Task 1 `Box` type, Task 5 `Row`/`ParseRows`), `internal/pipeline/run.go` (Task 1 interface, Task 7 wiring), `docs/adr/0004` + contract fixtures (Task 6 only), `Makefile` (Task 8 only).

## Risks

- **Interface change ripples:** `Detector` signature change touches every fake in tests. Mitigation: nil-box legacy path kept; Task 1 is first in merge order.
- **Threshold overfitting:** 6 samples; the 0.55 tolerance and 0.237 column fraction are reference heuristics, not tuned constants. Mitigation: Task 9 holdout and named-constant rule.
- **Model differences:** our rec model is stock PP-OCRv6, ktp-kit's is fine-tuned. Text-level differences remain; the plan only removes the architectural gap. Any residual `differ` is owner-judged.
- **Repair ambiguity:** confusion mapping can turn one misread into several candidates. Mitigation: only a structurally valid candidate is accepted; otherwise unreadable/invalid, never a guess.
- **Region snap scope creep:** snapping printed kecamatan names to the wilayah table is fuzzy free-text rewriting, deferred as an owner decision. Only the NIK prefix check uses the table here.
- **Parity metric is not ground truth:** ok-count parity plus owner judgment is the defined success; no accuracy claim is made.
- **WASM budget:** layout adds negligible compute; no new memory risk. The batch tensor budget is unchanged.
- **Privacy:** the harness handles real identity data locally. Mitigation: counts-only output, path guard, gitignored dist, gate off by default.

## Explicitly NOT done

- Card alignment / rectification (proven not the root cause on these samples).
- Rotated or perspective boxes (axis-aligned only).
- Model fine-tuning, charset restriction, rec head cuts.
- Region-name snapping of kecamatan/kelurahan free text.
- Fuzzy vocabulary snapping of nama/alamat/pekerjaan.
- Ground truth or accuracy percentage claims.
- CI integration of the parity harness.
- Any change to ADR-0004's contract shape.

## Self-review

- **Spec coverage:** box geometry carrier (Task 1); row grouping, x ordering, column split, colon rules, alamat continuation (Tasks 2-4); dual-form parser (Task 5); NIK/date repair with honesty rules (Task 6); pipeline wiring (Task 7); local parity harness with counts-only output and gate (Task 8); synthetic regression, holdout, docs, not-done list (Task 9). Covered.
- **Failure modes:** box/order mismatch (Task 1 tests); degenerate boxes and missing boxes (Task 2); ambiguous splits (Task 3); wrong-field continuation (Task 4); legacy behavior change (Task 5 regression suite); invented digits (Task 6 property test); legacy pipeline path (Task 7); privacy leak (Task 8 schema tests); overfitting (Task 9 holdout). No known gap without a test or an explicit blocker.
- **Honesty guardrails:** no accuracy claim, no verification claim, counts-only local evidence, owner judges differences, every limitation labeled.

## Decisions for the owner

1. **Repaired NIK as field value:** accept the repaired NIK as `value` (status `invalid`, warning `NIK_REPAIRED` with the original as `suggestion`) when it passes structural validation, instead of only a suggestion. Recommended yes: this is what closes the parity gap on samples with a misread NIK; the contract stays honest because the status and warning say so. Alternative: suggestion-only, field stays unreadable, parity target likely unreachable on those samples.
2. **Region snap of printed names:** defer kecamatan/kelurahan fuzzy snapping (recommended; it is free-text rewriting). Only the NIK region prefix uses the table in this plan.
3. **Holdout choice:** pick the 2 holdout samples before the first parity run (recommended: owner's choice by image quality spread, recorded in the local notes only, never in Git).
4. **Gate activation:** run the parity harness without `--gate` during bring-up, enable `--gate` only when both engines' counts are stable across two runs.
5. **Box carrier shape:** `Detect` returning `(Tensor, []parser.Box, error)` vs a result struct. Recommended the tuple: smallest change, no new type.

## Verification commands (whole plan)

```sh
go vet ./... && go test ./...
gofmt -l cmd internal
GOOS=js GOARCH=wasm go build ./cmd/wasm && GOOS=js GOARCH=wasm go vet ./cmd/wasm
make check && make lint && make test
make test-wasm && make test-ort-node
node scripts/check-docs.mjs
pnpm exec vitest run tests/scripts/parity-report.test.ts
# local only, never in CI:
make parity-local            # without --gate during bring-up
```
