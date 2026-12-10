# internal/validation

Structural validation: NIK structure, dates and region codes. Structural
only, never identity verification and never a verdict; every finding is a
warning and a bad field never fails the document. (Phase 2, implemented.)

- `ValidateNIK(raw)` checks exactly 16 ASCII digits, a six-digit region
  prefix from the generated table in `wilayah_data.go` (built from the
  owner-approved `models/wilayah/wilayah.csv`), and a structurally valid
  birth date (month 01-12, day 01-31 male / 41-71 female with 40 subtracted).
- `AddNIKConsistencyWarnings(fields)` appends `NIK_DOB_MISMATCH` /
  `NIK_GENDER_MISMATCH` when a structurally valid NIK conflicts with
  extracted fields. Values, raw text and statuses are never changed.

Known limit: the NIK two-digit year accepts both century readings, 19YY and
20YY (owner decision resolved 2026-12-10, tracked as resolved in
`docs/OPEN-DECISIONS.md` item 9). Month and day checks are
century-independent; 29 Feb is valid when either reading is a leap year; the
consistency check emits `NIK_DOB_MISMATCH` only when day, month, or year
matches neither reading. The birth date is a structural comparison value
(canonical 20YY), not evidence of the birth year.
