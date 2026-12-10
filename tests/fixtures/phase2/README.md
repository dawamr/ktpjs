# Phase 2 synthetic fixtures

Text-only fixtures for the parser-to-validation integration tests. Every file
in this directory is **fully synthetic**: it encodes no real person, no real
document, and no real identity data. Every NIK string is a SYNTHETIC
structural test vector chosen only for digit structure, never a real identity
number. These are recognized-text-line fixtures, not images: the parser input
is already-recognized text lines, per the Phase 2 scope (no OCR).

Format: one recognized line per line, `Label : value` for known labels,
matching `internal/parser/testdata/synthetic-ktp-lines.txt`.

- `full-valid.txt`: every contract field present with a structurally valid
  synthetic NIK; no validation warnings expected.
- `invalid-nik-region.txt`: synthetic NIK whose six-digit prefix is not in
  the approved region dataset; expects `NIK_REGION_UNKNOWN` on the NIK field
  only.
- `conflicting-dob-gender.txt`: structurally valid synthetic NIK whose birth
  date and gender digit conflict with the extracted `tanggalLahir` and
  `jenisKelamin`; expects `NIK_DOB_MISMATCH` and `NIK_GENDER_MISMATCH`
  warnings with values and raw text unchanged.
- `duplicate-nik.txt`: the NIK label appears twice with conflicting values;
  the parser leaves the field unreadable with no guessed value, and
  validation produces no warning from a missing value.
