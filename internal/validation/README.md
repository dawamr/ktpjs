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

Known limit: the NIK two-digit year is read as 2000-2099 (documented policy
in `nik.go`; owner review tracked in `docs/OPEN-DECISIONS.md` item 9). The
birth date is a structural comparison value, not evidence of the birth year.
