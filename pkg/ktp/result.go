package ktp

import "encoding/json"

// FieldResult is the extraction result for one field.
type FieldResult struct {
	// Value is the normalized value. It is nil unless Status is StatusOK or
	// StatusInvalid, and it is never silently altered.
	Value *string `json:"value"`
	// Raw is the text exactly as recognized, untouched.
	Raw *string `json:"raw"`
	// Confidence is the recognizer score in [0,1], or nil when no meaningful
	// score exists. A real score of 0 stays 0.
	Confidence *float64 `json:"confidence"`
	// Status is the extraction outcome for this field.
	Status FieldStatus `json:"status"`
	// Warnings are field-scoped findings. Always serialized as a list, never
	// null.
	Warnings []Warning `json:"warnings"`
}

// ProcessingStatus describes what the pipeline managed to do. It says nothing
// about the identity document itself.
type ProcessingStatus string

const (
	// ProcessingComplete means every field was extracted.
	ProcessingComplete ProcessingStatus = "complete"
	// ProcessingPartial means at least one field failed. This is a normal
	// outcome; a failed field never fails the document.
	ProcessingPartial ProcessingStatus = "partial"
	// ProcessingFailed means the pipeline could not run at all, for example
	// because no document was found.
	ProcessingFailed ProcessingStatus = "failed"
)

// VerificationUnverified is the only value meta.verification ever carries. It
// states that the output is unverified; no API in this module can change it.
const VerificationUnverified = "unverified"

// Meta describes how the result was produced.
type Meta struct {
	// Status is the processing status of the pipeline run.
	Status ProcessingStatus `json:"status"`
	// DurationMs is the wall-clock processing time in milliseconds.
	DurationMs float64 `json:"durationMs"`
	// ModelVersion is the configured model version, or "unknown" when no model
	// was loaded.
	ModelVersion string `json:"modelVersion"`
	// Verification is always VerificationUnverified, regardless of what the
	// caller set.
	Verification string `json:"verification"`
}

// Result is the complete output of one recognition run. Its zero value is a
// valid contract value: marshalling it yields all fields with status
// "missing", an empty warning list and meta.verification "unverified".
type Result struct {
	// Fields maps field names to their extraction result.
	Fields map[FieldName]FieldResult `json:"fields"`
	// Warnings are document-scoped findings.
	Warnings []Warning `json:"warnings"`
	// Meta describes the run.
	Meta Meta `json:"meta"`
}

// resultJSON is the on-the-wire shape of Result. It exists only so
// MarshalJSON can emit the normalized form without mutating the receiver.
type resultJSON struct {
	Fields   map[FieldName]FieldResult `json:"fields"`
	Warnings []Warning                 `json:"warnings"`
	Meta     Meta                      `json:"meta"`
}

// MarshalJSON emits the full result contract, whatever the receiver's state:
// every field of AllFields is present (absent or zero entries become
// StatusMissing), every warning list is a list rather than null, and
// meta.verification is forced to VerificationUnverified. Values, raw text and
// confidence pointers are copied untouched.
func (r Result) MarshalJSON() ([]byte, error) {
	fields := make(map[FieldName]FieldResult, len(AllFields))
	for _, name := range AllFields {
		fields[name] = FieldResult{Status: StatusMissing, Warnings: []Warning{}}
	}
	for name, fr := range r.Fields {
		if fr.Status == "" {
			fr.Status = StatusMissing
		}
		if fr.Warnings == nil {
			fr.Warnings = []Warning{}
		}
		fields[name] = fr
	}

	warnings := r.Warnings
	if warnings == nil {
		warnings = []Warning{}
	}

	meta := r.Meta
	meta.Verification = VerificationUnverified

	return json.Marshal(resultJSON{
		Fields:   fields,
		Warnings: warnings,
		Meta:     meta,
	})
}

// FailedResult builds the result used when the pipeline could not run at all:
// status "failed", every field missing, and reason as the single
// document-scoped warning. An empty modelVersion is reported as "unknown".
func FailedResult(modelVersion string, reason Warning) Result {
	if modelVersion == "" {
		modelVersion = "unknown"
	}
	fields := make(map[FieldName]FieldResult, len(AllFields))
	for _, name := range AllFields {
		fields[name] = FieldResult{Status: StatusMissing, Warnings: []Warning{}}
	}
	return Result{
		Fields:   fields,
		Warnings: []Warning{reason},
		Meta: Meta{
			Status:       ProcessingFailed,
			ModelVersion: modelVersion,
			Verification: VerificationUnverified,
		},
	}
}
