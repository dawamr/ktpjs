package pipeline

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ktp-ocr/internal/parser"
	"ktp-ocr/pkg/ktp"
)

// countingDetector counts calls and returns a configured tensor or error.
type countingDetector struct {
	calls int
	err   error
	out   Tensor
	boxes []parser.Box
}

func (f *countingDetector) Detect(ctx context.Context, in Tensor) (Tensor, []parser.Box, error) {
	f.calls++
	if f.err != nil {
		return Tensor{}, nil, f.err
	}
	if f.out.Shape != nil {
		return f.out, f.boxes, nil
	}
	return in, f.boxes, nil
}

// countingRecognizer counts calls and returns a configured tensor or error. A
// non-nil block channel makes it wait on ctx.Done before returning the
// configured error, to simulate cancellation mid-recognize.
type countingRecognizer struct {
	calls int
	err   error
	block bool
}

func (f *countingRecognizer) Recognize(ctx context.Context, in Tensor) (Tensor, error) {
	f.calls++
	if f.block {
		<-ctx.Done()
		return Tensor{}, ctx.Err()
	}
	if f.err != nil {
		return Tensor{}, f.err
	}
	return in, nil
}

// countingDecoder counts calls and returns configured text lines or error.
type countingDecoder struct {
	calls    int
	err      error
	lines    []parser.TextLine
	gotBoxes []parser.Box
}

func (f *countingDecoder) Decode(ctx context.Context, in Tensor, boxes []parser.Box) ([]parser.TextLine, error) {
	f.calls++
	f.gotBoxes = boxes
	if f.err != nil {
		return nil, f.err
	}
	return f.lines, nil
}

// validTensor is a minimal internally consistent tensor.
func validTensor() Tensor {
	return Tensor{Shape: []int{1}, Data: []float32{0}}
}

// happyLines carry a NIK whose birth date (1980) disagrees with the
// extracted tanggalLahir (1990), so the NIK consistency check must append
// NIK_DOB_MISMATCH.
func happyLines() []parser.TextLine {
	return []parser.TextLine{
		{Text: "NIK : 3201010101800001"},
		{Text: "Nama : BUDI SANTOSO"},
		{Text: "Tempat/Tgl Lahir : BANDUNG, 01-01-1990"},
		{Text: "Jenis Kelamin : LAKI-LAKI"},
	}
}

func newPipeline(d Detector, r Recognizer, dec TextDecoder) Pipeline {
	return Pipeline{Detector: d, Recognizer: r, Decoder: dec, ModelVersion: "test-model"}
}

func TestRunHappyPath(t *testing.T) {
	d := &countingDetector{}
	r := &countingRecognizer{}
	dec := &countingDecoder{lines: happyLines()}
	p := newPipeline(d, r, dec)

	result := p.Run(context.Background(), validTensor())

	if result.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("status = %q, want partial (some fields missing)", result.Meta.Status)
	}
	if result.Meta.ModelVersion != "test-model" {
		t.Errorf("modelVersion = %q, want test-model", result.Meta.ModelVersion)
	}
	if result.Meta.DurationMs < 0 {
		t.Errorf("durationMs = %v, want >= 0", result.Meta.DurationMs)
	}
	if result.Meta.Verification != ktp.VerificationUnverified {
		t.Errorf("verification = %q, want unverified", result.Meta.Verification)
	}
	nik := result.Fields[ktp.FieldNIK]
	if nik.Status != ktp.StatusOK {
		t.Errorf("nik status = %q, want ok", nik.Status)
	}
	if nik.Value == nil || *nik.Value != "3201010101800001" {
		t.Errorf("nik value = %v, want 3201010101800001", nik.Value)
	}
	foundDOB := false
	for _, w := range result.Fields[ktp.FieldTanggalLahir].Warnings {
		if w.Code == ktp.WarningNIKDOB {
			foundDOB = true
		}
	}
	if !foundDOB {
		t.Errorf("nik warnings = %v, want a NIK_DOB_MISMATCH warning", nik.Warnings)
	}
	if d.calls != 1 || r.calls != 1 || dec.calls != 1 {
		t.Errorf("stage calls = %d/%d/%d, want 1/1/1", d.calls, r.calls, dec.calls)
	}
}

func TestRunCompleteWhenEveryFieldOK(t *testing.T) {
	conf := 0.9
	lines := []parser.TextLine{
		{Text: "NIK : 3201010101800001", Confidence: &conf},
		{Text: "Nama : BUDI SANTOSO"},
		{Text: "Tempat/Tgl Lahir : BANDUNG, 01-01-1980"},
		{Text: "Jenis Kelamin : LAKI-LAKI"},
		{Text: "Alamat : JL. MERDEKA NO. 1"},
		{Text: "Rt/Rw : 001/002"},
		{Text: "Kel/Desa : SUKAMAJU"},
		{Text: "Kecamatan : CIBEUNYING"},
		{Text: "Agama : ISLAM"},
		{Text: "Status Perkawinan : BELUM MENIKAH"},
		{Text: "Pekerjaan : KARYAWAN"},
		{Text: "Kewarganegaraan : WNI"},
		{Text: "Berlaku Hingga : SEUMUR HIDUP"},
	}
	p := newPipeline(&countingDetector{}, &countingRecognizer{}, &countingDecoder{lines: lines})

	result := p.Run(context.Background(), validTensor())

	if result.Meta.Status != ktp.ProcessingComplete {
		t.Errorf("status = %q, want complete", result.Meta.Status)
	}
	for _, name := range ktp.AllFields {
		if result.Fields[name].Status != ktp.StatusOK {
			t.Errorf("field %q status = %q, want ok", name, result.Fields[name].Status)
		}
	}
}

func TestRunDetectorError(t *testing.T) {
	p := newPipeline(&countingDetector{err: errors.New("no document")}, &countingRecognizer{}, &countingDecoder{})

	result := p.Run(context.Background(), validTensor())

	if result.Meta.Status != ktp.ProcessingFailed {
		t.Errorf("status = %q, want failed", result.Meta.Status)
	}
	assertAllFieldsMissing(t, result)
	assertDocWarning(t, result, ktp.WarningPipelineFailed)
	if result.Meta.ModelVersion != "test-model" {
		t.Errorf("modelVersion = %q, want test-model", result.Meta.ModelVersion)
	}
}

func TestRunDetectorErrorUnknownModelVersion(t *testing.T) {
	p := Pipeline{Detector: &countingDetector{err: errors.New("boom")}, Recognizer: &countingRecognizer{}, Decoder: &countingDecoder{}}

	result := p.Run(context.Background(), validTensor())

	if result.Meta.ModelVersion != "unknown" {
		t.Errorf("modelVersion = %q, want unknown", result.Meta.ModelVersion)
	}
}

func TestRunPreCancelledContext(t *testing.T) {
	d := &countingDetector{}
	r := &countingRecognizer{}
	dec := &countingDecoder{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := newPipeline(d, r, dec)

	result := p.Run(ctx, validTensor())

	if result.Meta.Status != ktp.ProcessingFailed {
		t.Errorf("status = %q, want failed", result.Meta.Status)
	}
	assertAllFieldsMissing(t, result)
	assertDocWarning(t, result, ktp.WarningCancelled)
	if d.calls != 0 || r.calls != 0 || dec.calls != 0 {
		t.Errorf("stage calls = %d/%d/%d, want 0/0/0", d.calls, r.calls, dec.calls)
	}
}

func TestRunRecognizerError(t *testing.T) {
	p := newPipeline(&countingDetector{}, &countingRecognizer{err: errors.New("inference failed")}, &countingDecoder{})

	result := p.Run(context.Background(), validTensor())

	if result.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("status = %q, want partial", result.Meta.Status)
	}
	assertAllFieldsMissing(t, result)
	assertDocWarning(t, result, ktp.WarningRecognitionFailed)
}

func TestRunDecoderError(t *testing.T) {
	p := newPipeline(&countingDetector{}, &countingRecognizer{}, &countingDecoder{err: errors.New("decode failed")})

	result := p.Run(context.Background(), validTensor())

	if result.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("status = %q, want partial", result.Meta.Status)
	}
	assertAllFieldsMissing(t, result)
	assertDocWarning(t, result, ktp.WarningRecognitionFailed)
}

func TestRunInvalidInputTensor(t *testing.T) {
	d := &countingDetector{}
	p := newPipeline(d, &countingRecognizer{}, &countingDecoder{})
	invalid := Tensor{Shape: []int{2}, Data: []float32{1}} // 1 value for 2 dimensions

	result := p.Run(context.Background(), invalid)

	if result.Meta.Status != ktp.ProcessingFailed {
		t.Errorf("status = %q, want failed", result.Meta.Status)
	}
	assertAllFieldsMissing(t, result)
	assertDocWarning(t, result, ktp.WarningPipelineFailed)
	if d.calls != 0 {
		t.Errorf("detector calls = %d, want 0", d.calls)
	}
}

func TestRunCancelledMidRecognize(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &countingRecognizer{block: true}
	p := newPipeline(&countingDetector{}, r, &countingDecoder{})

	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()

	result := p.Run(ctx, validTensor())

	if result.Meta.Status != ktp.ProcessingFailed {
		t.Errorf("status = %q, want failed", result.Meta.Status)
	}
	assertAllFieldsMissing(t, result)
	assertDocWarning(t, result, ktp.WarningCancelled)
	if r.calls != 1 {
		t.Errorf("recognizer calls = %d, want 1", r.calls)
	}
}

func assertAllFieldsMissing(t *testing.T, result ktp.Result) {
	t.Helper()
	for _, name := range ktp.AllFields {
		fr := result.Fields[name]
		if fr.Status != ktp.StatusMissing {
			t.Errorf("field %q status = %q, want missing", name, fr.Status)
		}
		if fr.Value != nil {
			t.Errorf("field %q value = %v, want nil", name, *fr.Value)
		}
	}
}

func assertDocWarning(t *testing.T, result ktp.Result, code string) {
	t.Helper()
	for _, w := range result.Warnings {
		if w.Code == code {
			if w.Field != "" {
				t.Errorf("warning %s has field %q, want document-scoped", code, w.Field)
			}
			if !strings.Contains(w.Message, "pipeline:") {
				t.Errorf("warning %s message %q, want pipeline prefix", code, w.Message)
			}
			return
		}
	}
	t.Errorf("warnings = %v, want a %s warning", result.Warnings, code)
}

func TestRunPassesDetectorBoxesToDecoder(t *testing.T) {
	boxes := []parser.Box{
		{X0: 0, Y0: 0, X1: 40, Y1: 10},
		{X0: 0, Y0: 20, X1: 60, Y1: 30},
	}
	d := &countingDetector{boxes: boxes}
	dec := &countingDecoder{lines: happyLines()}
	p := newPipeline(d, &countingRecognizer{}, dec)

	p.Run(context.Background(), validTensor())

	if len(dec.gotBoxes) != len(boxes) {
		t.Fatalf("decoder boxes = %v, want %v", dec.gotBoxes, boxes)
	}
	for i := range boxes {
		if dec.gotBoxes[i] != boxes[i] {
			t.Errorf("decoder box[%d] = %+v, want %+v", i, dec.gotBoxes[i], boxes[i])
		}
	}
}

// boxedLine builds one decoded text line with geometry.
func boxedLine(text string, x0, y0, x1, y1 int) parser.TextLine {
	return parser.TextLine{Text: text, Box: &parser.Box{X0: x0, Y0: y0, X1: x1, Y1: y1}}
}

// layoutPipeline builds a pipeline with the layout row-reconstruction path on.
func layoutPipeline(d Detector, r Recognizer, dec TextDecoder) Pipeline {
	p := newPipeline(d, r, dec)
	p.Layout = true
	return p
}

func TestRunLayoutLabelValueTwoBoxes(t *testing.T) {
	lines := []parser.TextLine{
		boxedLine("NIK", 40, 10, 150, 30),
		boxedLine("3201010101800001", 300, 10, 700, 30),
		boxedLine("Nama", 40, 40, 150, 60),
		boxedLine("BUDI SANTOSO", 300, 40, 700, 60),
	}
	p := layoutPipeline(&countingDetector{}, &countingRecognizer{}, &countingDecoder{lines: lines})

	result := p.Run(context.Background(), validTensor())

	nik := result.Fields[ktp.FieldNIK]
	if nik.Status != ktp.StatusOK || nik.Value == nil || *nik.Value != "3201010101800001" {
		t.Errorf("nik = %q %v, want ok 3201010101800001", nik.Status, nik.Value)
	}
	nama := result.Fields[ktp.FieldNama]
	if nama.Status != ktp.StatusOK || nama.Value == nil || *nama.Value != "BUDI SANTOSO" {
		t.Errorf("nama = %q %v, want ok BUDI SANTOSO", nama.Status, nama.Value)
	}
}

func TestRunLayoutNoBoxesIsAllMissingPartial(t *testing.T) {
	// Layout on but the legacy fake detector supplies no geometry: every
	// line is dropped by row grouping and the result is all-missing partial.
	p := layoutPipeline(&countingDetector{}, &countingRecognizer{}, &countingDecoder{lines: happyLines()})

	result := p.Run(context.Background(), validTensor())

	if result.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("status = %q, want partial", result.Meta.Status)
	}
	assertAllFieldsMissing(t, result)
}

func TestRunLayoutNIKRepair(t *testing.T) {
	lines := []parser.TextLine{
		boxedLine("NIK : 3ZO1O1O1O1800OO1", 40, 10, 500, 30),
		boxedLine("Nama : BUDI", 40, 40, 400, 60),
		boxedLine("Tempat/Tgl Lahir : BANDUNG, 01-01-1990", 40, 70, 600, 90),
		boxedLine("Jenis Kelamin : LAKI-LAKI", 40, 100, 400, 120),
	}
	p := layoutPipeline(&countingDetector{}, &countingRecognizer{}, &countingDecoder{lines: lines})

	result := p.Run(context.Background(), validTensor())

	nik := result.Fields[ktp.FieldNIK]
	if nik.Status != ktp.StatusInvalid {
		t.Errorf("nik status = %q, want invalid (repaired)", nik.Status)
	}
	if nik.Value == nil || *nik.Value != "3201010101800001" {
		t.Errorf("nik value = %v, want repaired 3201010101800001", nik.Value)
	}
	found := false
	for _, w := range nik.Warnings {
		if w.Code == ktp.WarningNIKRepaired && w.Suggestion == "3ZO1O1O1O1800OO1" {
			found = true
		}
	}
	if !found {
		t.Errorf("nik warnings = %v, want NIK_REPAIRED with the original as suggestion", nik.Warnings)
	}
	if result.Fields[ktp.FieldNama].Status != ktp.StatusOK {
		t.Errorf("nama status = %q, want ok", result.Fields[ktp.FieldNama].Status)
	}
}

func TestRunLayoutNIKInvalidRegion(t *testing.T) {
	lines := []parser.TextLine{
		boxedLine("NIK : 9999990101010001", 40, 10, 500, 30),
	}
	p := layoutPipeline(&countingDetector{}, &countingRecognizer{}, &countingDecoder{lines: lines})

	result := p.Run(context.Background(), validTensor())

	nik := result.Fields[ktp.FieldNIK]
	if nik.Status != ktp.StatusInvalid {
		t.Errorf("nik status = %q, want invalid", nik.Status)
	}
	if nik.Value == nil || *nik.Value != "9999990101010001" {
		t.Errorf("nik value = %v, want the invalid value kept", nik.Value)
	}
	found := false
	for _, w := range nik.Warnings {
		if w.Code == ktp.WarningNIKRegionUnknown {
			found = true
		}
	}
	if !found {
		t.Errorf("nik warnings = %v, want %s", nik.Warnings, ktp.WarningNIKRegionUnknown)
	}
}

func TestRunLayoutEmptyLinesAllMissing(t *testing.T) {
	p := layoutPipeline(&countingDetector{}, &countingRecognizer{}, &countingDecoder{})

	result := p.Run(context.Background(), validTensor())

	if result.Meta.Status != ktp.ProcessingPartial {
		t.Errorf("status = %q, want partial", result.Meta.Status)
	}
	assertAllFieldsMissing(t, result)
}

func TestRunLegacyPathIgnoresBoxes(t *testing.T) {
	// Layout off is the Phase 4 behavior: parser.ParseLines on the text,
	// geometry never used even when boxes are attached.
	lines := []parser.TextLine{
		boxedLine("NIK : 3201010101800001", 40, 10, 900, 30),
		boxedLine("Nama : BUDI SANTOSO", 40, 40, 900, 60),
	}
	p := newPipeline(&countingDetector{}, &countingRecognizer{}, &countingDecoder{lines: lines})

	result := p.Run(context.Background(), validTensor())

	if got := result.Fields[ktp.FieldNIK]; got.Status != ktp.StatusOK || got.Value == nil || *got.Value != "3201010101800001" {
		t.Errorf("nik = %q %v, want ok 3201010101800001", got.Status, got.Value)
	}
	if got := result.Fields[ktp.FieldNama]; got.Status != ktp.StatusOK {
		t.Errorf("nama status = %q, want ok", got.Status)
	}
}
