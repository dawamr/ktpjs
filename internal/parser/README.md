# internal/parser

Text to KTP field parsing (Phase 2, implemented).

- `ParseLines([]TextLine) ktp.Result` consumes **already-recognized text
  lines**. No OCR, no image input, no model calls.
- `ParseRows([]Row) ktp.Result` (Phase 4) consumes **structured rows** whose
  label and value were already split by the layout stage
  (`GroupRows` -> `SplitRow` -> `AttachContinuations`). It re-validates the
  label against the same label map, trims a trailing ":", and mirrors the
  `ParseLines` duplicate/conflict and tempat/tgl rules. `Raw` is the value
  text verbatim.
- `NormalizeField` performs only field-specific, deterministic, unambiguous
  normalization; `Raw` is preserved verbatim and only `Value` changes.
- Duplicate conflicting labels leave the field unreadable with no guessed
  value; a bad field never fails other fields or the document; parser-only
  output is always meta.status `partial`, modelVersion `none`.

Known limit: multi-line alamat is not joined; the value stops at the next
recognized label.

Synthetic fixtures live in `testdata/` and `tests/fixtures/phase2/`. All NIK
values there are SYNTHETIC structural test vectors.
