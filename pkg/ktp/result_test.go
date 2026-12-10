package ktp

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the shared contract fixtures in tests/contract")

const contractDir = "../../tests/contract"

// specFieldOrder is the field order fixed by spec §6.
var specFieldOrder = []FieldName{
	FieldNIK,
	FieldNama,
	FieldTempatLahir,
	FieldTanggalLahir,
	FieldJenisKelamin,
	FieldAlamat,
	FieldRtRw,
	FieldKelurahan,
	FieldKecamatan,
	FieldAgama,
	FieldStatusPerkawinan,
	FieldPekerjaan,
	FieldKewarganegaraan,
	FieldBerlakuHingga,
}

type jsonResult struct {
	Fields   map[string]json.RawMessage `json:"fields"`
	Warnings json.RawMessage            `json:"warnings"`
	Meta     struct {
		Status       string  `json:"status"`
		DurationMs   float64 `json:"durationMs"`
		ModelVersion string  `json:"modelVersion"`
		Verification string  `json:"verification"`
	} `json:"meta"`
}

func marshalResult(t *testing.T, r Result) ([]byte, jsonResult) {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out jsonResult
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return b, out
}

func TestZeroResultMarshalsFullContract(t *testing.T) {
	b, out := marshalResult(t, Result{})

	if len(out.Fields) != len(specFieldOrder) {
		t.Fatalf("field count = %d, want %d: %s", len(out.Fields), len(specFieldOrder), b)
	}
	for _, name := range specFieldOrder {
		raw, ok := out.Fields[string(name)]
		if !ok {
			t.Fatalf("missing field %q in %s", name, b)
		}
		var fr struct {
			Value      *string   `json:"value"`
			Raw        *string   `json:"raw"`
			Confidence *float64  `json:"confidence"`
			Status     string    `json:"status"`
			Warnings   []Warning `json:"warnings"`
		}
		if err := json.Unmarshal(raw, &fr); err != nil {
			t.Fatalf("field %q: %v", name, err)
		}
		if fr.Status != string(StatusMissing) {
			t.Errorf("field %q status = %q, want %q", name, fr.Status, StatusMissing)
		}
		if fr.Value != nil || fr.Raw != nil || fr.Confidence != nil {
			t.Errorf("field %q must keep nil value/raw/confidence", name)
		}
		if fr.Warnings == nil {
			t.Errorf("field %q warnings = null, want []", name)
		}
	}
	if string(out.Warnings) != "[]" {
		t.Errorf("document warnings = %s, want []", out.Warnings)
	}
	if out.Meta.Verification != VerificationUnverified {
		t.Errorf("meta.verification = %q, want %q", out.Meta.Verification, VerificationUnverified)
	}
	if bytes.Contains(b, []byte(`"warnings":null`)) {
		t.Errorf("null warnings leaked into %s", b)
	}
}

func TestConfidenceNullVsZero(t *testing.T) {
	zero := 0.0
	r := Result{Fields: map[FieldName]FieldResult{
		FieldNama:         {Status: StatusOK},
		FieldTanggalLahir: {Value: ptr("2000-01-01"), Status: StatusOK, Confidence: &zero},
	}}
	b, _ := marshalResult(t, r)

	var decoded struct {
		Fields map[string]struct {
			Confidence *float64 `json:"confidence"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	fields := decoded.Fields
	if fields["nama"].Confidence != nil {
		t.Errorf("nama confidence = %v, want null", *fields["nama"].Confidence)
	}
	if fields["tanggalLahir"].Confidence == nil || *fields["tanggalLahir"].Confidence != 0 {
		t.Errorf("tanggalLahir confidence = %v, want 0", fields["tanggalLahir"].Confidence)
	}
	if !bytes.Contains(b, []byte(`"confidence":null`)) {
		t.Errorf("expected a null confidence in %s", b)
	}
	if !bytes.Contains(b, []byte(`"confidence":0`)) {
		t.Errorf("expected a zero confidence in %s", b)
	}
}

func TestFailedResult(t *testing.T) {
	reason := Warning{Code: WarningNoDocumentFound, Message: "no document detected"}
	_, out := marshalResult(t, FailedResult("", reason))

	if out.Meta.Status != string(ProcessingFailed) {
		t.Errorf("status = %q, want %q", out.Meta.Status, ProcessingFailed)
	}
	if out.Meta.ModelVersion != "unknown" {
		t.Errorf("modelVersion = %q, want unknown", out.Meta.ModelVersion)
	}
	if out.Meta.Verification != VerificationUnverified {
		t.Errorf("verification = %q, want %q", out.Meta.Verification, VerificationUnverified)
	}
	var warnings []Warning
	if err := json.Unmarshal(out.Warnings, &warnings); err != nil {
		t.Fatalf("warnings: %v", err)
	}
	if len(warnings) != 1 || warnings[0].Code != WarningNoDocumentFound {
		t.Errorf("warnings = %+v, want one %s", warnings, WarningNoDocumentFound)
	}
	for name, raw := range out.Fields {
		var fr struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(raw, &fr); err != nil {
			t.Fatalf("field %q: %v", name, err)
		}
		if fr.Status != string(StatusMissing) {
			t.Errorf("field %q status = %q, want missing", name, fr.Status)
		}
	}

	_, named := marshalResult(t, FailedResult("m1", reason))
	if named.Meta.ModelVersion != "m1" {
		t.Errorf("modelVersion = %q, want m1", named.Meta.ModelVersion)
	}
}

func TestAllFieldsMatchSpec(t *testing.T) {
	if !reflect.DeepEqual(AllFields, specFieldOrder) {
		t.Fatalf("AllFields = %v, want %v", AllFields, specFieldOrder)
	}
	seen := make(map[FieldName]bool, len(AllFields))
	for _, f := range AllFields {
		if seen[f] {
			t.Errorf("duplicate field %q", f)
		}
		seen[f] = true
	}
}

func TestContractFixtures(t *testing.T) {
	failed, err := json.MarshalIndent(FailedResult("", Warning{
		Code:    WarningNoDocumentFound,
		Message: "No document detected in the submitted image.",
	}), "", "  ")
	if err != nil {
		t.Fatalf("marshal failed result: %v", err)
	}
	failed = append(failed, '\n')

	codes, err := json.MarshalIndent(WarningCodes, "", "  ")
	if err != nil {
		t.Fatalf("marshal warning codes: %v", err)
	}
	codes = append(codes, '\n')

	goldens := map[string][]byte{
		"failed-result.json": failed,
		"warning-codes.json": codes,
	}
	for name, want := range goldens {
		path := filepath.Join(contractDir, name)
		if *update {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v (run with -update to generate)", path, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale (run with -update):\n got: %s\nwant: %s", name, got, want)
		}
	}
}

func ptr(s string) *string { return &s }
