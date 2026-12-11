# internal/layout

Pure-Go row reconstruction for detected KTP text lines. No image decoding,
no OCR, no model calls, no `internal/parser` import: everything here is a
function of synthetic text plus box geometry, so it is testable without OCR.

## Why

The recognizer returns text lines in detector order. KTP fields are read in
visual rows: a label box ("Nama") and its value box ("BUDI") sit on the same
center y. The Phase 4 diagnosis showed the old single-box parser missed
almost every real field because label and value are separate detections and
long values wrap onto following lines. Layout rebuilds rows, separates the
label and value columns, and joins wrapped continuations, so the parser can
consume structured rows.

## API

```go
type Line struct {
    Text       string
    Confidence *float64
    Box        *image.Box // nil when the stage had no geometry
}
type Row struct {
    Lines []Line // x-ordered
    CY    float64
}
type Stats struct{ Input, WithoutBox, Rows int }

func GroupRows(lines []Line) ([]Row, Stats)
func ValueColumn(rows []Row) int
func SplitRow(row Row, valueX int) (label, value string, conf *float64)
func AttachContinuations(rows []Row, valueX int) ([]Row, int)
```

Geometry carrier: `image.Box` (inclusive min, exclusive max, image coords).
`parser.TextLine` gains its own `Box` in a parallel task; this package stays
on `image.Box` so it does not depend on that interface landing.

## Rules

- **Rows.** Merge lines when their center y differs by less than
  0.55 x median box height (`rowToleranceFactor`). Median, not mean or max,
  so one very tall box cannot swallow distant lines. The tolerance is
  relative, never a pixel constant.
- **Order.** Deterministic: stable sort with a full tie-break (center y,
  min x, remaining edges, text), both across rows and within a row.
- **Value column.** Median x of the value start of lines containing `:`,
  else `valueColumnFraction` (0.237) x card width.
- **Label/value split.** Start at/after the column: value. End at/before:
  label. Crossing: first `:` (keeps `Tempat/Tgl Lahir` intact), else the
  space nearest the proportional x cut within +/-3 chars. Text is trimmed
  only; no OCR correction here and no field vocabulary.
- **Continuations.** A label-less row starting in the value column under
  `alamat` (prefix) / `nama` / `pekerjaan` joins the previous value with a
  space, y order preserved. Other label-less rows stay separate.

## Limits

- Axis-aligned boxes only; no rotation or perspective.
- No free-text snapping or fuzzy matching.
- Empty/degenerate boxes do not panic; zero-height sets yield tolerance 0,
  so every line stays its own row.
