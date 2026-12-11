package ktp

// Warning is one structural or quality finding. Warnings never change a
// field's value: a suggested correction lives in Suggestion and the consumer
// decides what to do with it.
type Warning struct {
	// Code is a stable identifier, one of the Warning* constants.
	Code string `json:"code"`
	// Message is a human-readable description of the finding.
	Message string `json:"message"`
	// Field is the field the warning applies to. Omitted for document-scoped
	// warnings.
	Field FieldName `json:"field,omitempty"`
	// Suggestion is an optional proposed correction. Omitted when there is
	// none. It never replaces Value.
	Suggestion string `json:"suggestion,omitempty"`
}

// Warning codes are stable-by-convention (spec §12a, ADR-0004). The set may
// grow; existing codes are never repurposed.
const (
	// WarningNIKLength: the NIK is not 16 digits.
	WarningNIKLength = "NIK_LENGTH"
	// WarningNIKRegionUnknown: the NIK region-code prefix is not known.
	WarningNIKRegionUnknown = "NIK_REGION_UNKNOWN"
	// WarningNIKBirthdateInvalid: the birth-date part of the NIK is invalid.
	WarningNIKBirthdateInvalid = "NIK_BIRTHDATE_INVALID"
	// WarningNIKDOB: the NIK birth date and tanggalLahir disagree.
	WarningNIKDOB = "NIK_DOB_MISMATCH"
	// WarningNIKGender: the NIK gender digit and jenisKelamin disagree.
	WarningNIKGender = "NIK_GENDER_MISMATCH"
	// WarningNIKRepaired: the NIK value was accepted only after OCR digit
	// repair (separators stripped, confusion characters mapped). The field
	// value is the repaired digits with status invalid; Suggestion carries
	// the original text. This is structural repair, never verification.
	WarningNIKRepaired = "NIK_REPAIRED"
	// WarningFieldLowConfidence: a field score is below the configured
	// threshold.
	WarningFieldLowConfidence = "FIELD_LOW_CONFIDENCE"
	// WarningNoDocumentFound: no KTP was detected in the submitted image.
	WarningNoDocumentFound = "NO_DOCUMENT_FOUND"
	// WarningPipelineFailed: the pipeline could not run at all (detector
	// error or invalid input tensor).
	WarningPipelineFailed = "PIPELINE_FAILED"
	// WarningCancelled: the run was cancelled before it could finish.
	WarningCancelled = "CANCELLED"
	// WarningRecognitionFailed: the recognition or decode stage failed; the
	// document result is partial with every field missing.
	WarningRecognitionFailed = "RECOGNITION_FAILED"
	// WarningUnsupportedInput: the submitted bytes are not a decodable
	// PNG/JPEG image; the document result fails with this warning instead
	// of the call erroring.
	WarningUnsupportedInput = "UNSUPPORTED_INPUT"
)

// WarningCodes lists all warning codes in canonical order. It is shared with
// the TypeScript SDK through tests/contract/warning-codes.json.
var WarningCodes = []string{
	WarningNIKLength,
	WarningNIKRegionUnknown,
	WarningNIKBirthdateInvalid,
	WarningNIKDOB,
	WarningNIKGender,
	WarningNIKRepaired,
	WarningFieldLowConfidence,
	WarningNoDocumentFound,
	WarningPipelineFailed,
	WarningCancelled,
	WarningRecognitionFailed,
	WarningUnsupportedInput,
}
