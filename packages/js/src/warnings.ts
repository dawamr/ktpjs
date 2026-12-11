/**
 * Warning codes, identical to the Go `WarningCodes` list (pkg/ktp/warning.go)
 * and to tests/contract/warning-codes.json. Same codes, same order. The set is
 * stable-by-convention and may grow; existing codes are never repurposed.
 */
export const WARNING_CODES = [
  'NIK_LENGTH',
  'NIK_REGION_UNKNOWN',
  'NIK_BIRTHDATE_INVALID',
  'NIK_DOB_MISMATCH',
  'NIK_GENDER_MISMATCH',
  'NIK_REPAIRED',
  'FIELD_LOW_CONFIDENCE',
  'NO_DOCUMENT_FOUND',
  'PIPELINE_FAILED',
  'CANCELLED',
  'RECOGNITION_FAILED',
  'UNSUPPORTED_INPUT',
] as const satisfies readonly string[];

export type WarningCode = (typeof WARNING_CODES)[number];
