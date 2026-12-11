# internal/eval

CER and field-exact-match harness skeleton for the KTP OCR engine.

## Privacy boundary

This package runs **only on explicitly authorized evaluation data**, approved
by the owner. It contains no dataset loader, no network access, and no real
identity data. It must never be run on synthetic fixtures to produce an
accuracy claim, and it must never read `dummy-sample-ktp/`. Any accuracy
number produced by this package is meaningless without authorized ground
truth.

## API

- `FieldExactMatch(cases []FieldCase) []bool`: exact, case-sensitive,
  no-normalization comparison of `Actual.Value` against `Expected`.
- `CER(expected, actual string) float64`: Levenshtein distance divided by
  `max(len(expected), 1)`. Empty/empty = 0, empty/non-empty = 1.
- `Summary(cases []FieldCase) map[ktp.FieldName]float64`: per-field score
  `0.5 * (fieldExactMatchRate + (1 - meanRawLineCER))`, where raw-line CER
  compares `Actual.Raw` against `Expected`.

## Authorized-data layout (planned)

When authorized data is approved, a future loader reads a dataset directory
(kept outside Git, gitignored):

```
evaldata/<dataset-name>/          # gitignored, never committed
  images/                         # authorized document images
  gold.json                       # ground truth, schema below
```

`gold.json` schema:

```json
{
  "version": 1,
  "dataset": "<dataset-name>",
  "cases": [
    {
      "image": "images/<file>",
      "fields": {
        "nik": "<authorized ground truth>",
        "nama": "<authorized ground truth>"
      }
    }
  ]
}
```

Field keys are `ktp.FieldName` values (`pkg/ktp/fields.go`). The loader that
turns this directory into `[]FieldCase` is future work; this package ships
metrics only.
