//go:build js && wasm

// Command wasm is the browser adapter entry point built with
// GOOS=js GOARCH=wasm (Phase 4 spike). Go owns the pipeline (approach B,
// ADR-0001): this is the only package that touches syscall/js, and it
// exposes exactly one Promise-returning API plus a config hook:
//
//	__ktpInit({ detect: fn, recognize: fn, charset: string, modelVersion: string }) -> Promise<void>
//	__ktpRecognize(pngOrJpegBytes: Uint8Array) -> Promise<string /* ktp.Result JSON */>
//
// charset is the newline-separated rec labels excluding blank (the worker
// extracts them from the ONNX metadata and appends the final space label).
// The pipeline is built once at __ktpInit: detection.DBDetector over the JS
// det forward, the JS rec forward, and the recognition.CTCDecoder; one WASM
// instance per worker, no resurrection (ADR-0001 addendum rule 7).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"syscall/js"
	"time"

	"ktp-ocr/internal/detection"
	"ktp-ocr/internal/image"
	"ktp-ocr/internal/pipeline"
	"ktp-ocr/internal/recognition"
	"ktp-ocr/pkg/ktp"
)

const (
	// defaultRunnerTimeout bounds each runner (detect/recognize) call.
	defaultRunnerTimeout = 5 * time.Second
	// recognizeTimeout bounds one __ktpRecognize call: past it the call is
	// abandoned and the promise rejects (the JS promise stays pending).
	recognizeTimeout = 30 * time.Second
)

var (
	mu             sync.Mutex
	pipelineConfig *pipeline.Pipeline
)

func main() {
	js.Global().Set("__ktpInit", js.FuncOf(ktpInit))
	js.Global().Set("__ktpRecognize", js.FuncOf(ktpRecognize))
	js.Global().Set("__ktpGoReady", js.ValueOf(true))
	select {} // block forever; JS drives the adapter
}

// ktpInit installs the JS runner and builds the pipeline exactly once.
// It never blocks inside the js.FuncOf callback: the work runs on a
// goroutine and the promise executor returns immediately (rule 1).
func ktpInit(this js.Value, args []js.Value) interface{} {
	return newPromise(func(resolve, reject js.Value) {
		defer func() {
			if r := recover(); r != nil {
				reject.Invoke(js.ValueOf(recoverMessage("__ktpInit", r)))
			}
		}()
		if len(args) < 1 || args[0].Type() != js.TypeObject {
			reject.Invoke(js.ValueOf("ktp: __ktpInit expects a config object"))
			return
		}
		cfg := args[0]
		detect := cfg.Get("detect")
		recognize := cfg.Get("recognize")
		if detect.Type() != js.TypeFunction {
			reject.Invoke(js.ValueOf("ktp: __ktpInit config.detect must be a function"))
			return
		}
		if recognize.Type() != js.TypeFunction {
			reject.Invoke(js.ValueOf("ktp: __ktpInit config.recognize must be a function"))
			return
		}
		modelVersion := ""
		if mv := cfg.Get("modelVersion"); mv.Type() == js.TypeString {
			modelVersion = mv.String()
		}
		charset := ""
		if cs := cfg.Get("charset"); cs.Type() == js.TypeString {
			charset = cs.String()
		}
		// quadCrop opts into the rotated-quad recognition crop (default off:
		// the legacy axis-aligned crop stays the production default until the
		// owner tunes it). deskew defaults on; the key exists so a measurement
		// run can hold deskew constant while comparing crop paths.
		quadCrop := false
		if q := cfg.Get("quadCrop"); q.Type() == js.TypeBoolean {
			quadCrop = q.Bool()
		}
		deskew := true
		if d := cfg.Get("deskew"); d.Type() == js.TypeBoolean {
			deskew = d.Bool()
		}
		labels := parseCharset(charset)
		decoder, err := recognition.NewCTCDecoder(labels)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("ktp: __ktpInit charset: %v", err)))
			return
		}

		mu.Lock()
		defer mu.Unlock()
		if pipelineConfig != nil {
			reject.Invoke(js.ValueOf("ktp: already initialized (one instance per worker, no resurrection)"))
			return
		}
		jsDet := &jsDetector{fn: detect, timeout: defaultRunnerTimeout}
		pipelineConfig = &pipeline.Pipeline{
			Detector: &detection.DBDetector{
				Forward: func(ctx context.Context, in pipeline.Tensor) (pipeline.Tensor, error) {
					t, _, err := jsDet.Detect(ctx, in)
					return t, err
				},
				Params:    detection.DefaultDBParams(),
				RecHeight: 48,
				UseQuads:  quadCrop,
			},
			Recognizer:   &jsRecognizer{fn: recognize, timeout: defaultRunnerTimeout},
			Decoder:      decoder,
			ModelVersion: modelVersion,
			// Real runs use row reconstruction (Phase 4 layout path).
			Layout: true,
		}
		if deskew {
			// Shallow-skew deskew: one bounded rescan on a weakly-read,
			// clearly leaning card. No perspective claim.
			pipelineConfig.Deskewer = &detection.Deskewer{}
		}
		resolve.Invoke()
	})
}

// parseCharset splits the newline-separated rec labels (excluding blank) and
// drops empty segments so a trailing newline does not produce an empty label.
func parseCharset(charset string) []string {
	segments := strings.Split(charset, "\n")
	labels := make([]string, 0, len(segments))
	for _, s := range segments {
		if s != "" {
			labels = append(labels, s)
		}
	}
	return labels
}

// ktpRecognize runs image.Decode -> ToTensor -> pipeline.Run over the
// submitted PNG/JPEG bytes and resolves with the ktp.Result JSON. It
// rejects only when the instance is not initialized or the call is
// abandoned by timeout. Un-decodable input resolves with a FailedResult
// (warning code UNSUPPORTED_INPUT), never a rejection.
func ktpRecognize(this js.Value, args []js.Value) interface{} {
	// Capture the input bytes synchronously, before returning to the event
	// loop, so the typed array cannot be mutated or detached mid-call.
	input, argErr := recognizeInput(args)

	return newPromise(func(resolve, reject js.Value) {
		defer func() {
			if r := recover(); r != nil {
				reject.Invoke(js.ValueOf(recoverMessage("__ktpRecognize", r)))
			}
		}()
		mu.Lock()
		p := pipelineConfig
		mu.Unlock()
		if p == nil {
			reject.Invoke(js.ValueOf("ktp: not initialized; call __ktpInit first"))
			return
		}
		if argErr != nil {
			resolve.Invoke(js.ValueOf(unsupportedInputJSON(p.ModelVersion, argErr.Error())))
			return
		}

		res, err := runRecognize(p, input)
		if err != nil {
			if isAbandoned(err) {
				reject.Invoke(js.ValueOf(err.Error()))
				return
			}
			reject.Invoke(js.ValueOf(err.Error()))
			return
		}
		text, err := json.Marshal(res)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("ktp: marshal result: %v", err)))
			return
		}
		resolve.Invoke(js.ValueOf(string(text)))
	})
}

// recognizeInput validates and copies the Uint8Array argument.
func recognizeInput(args []js.Value) ([]byte, error) {
	if len(args) < 1 {
		return nil, errors.New("ktp: __ktpRecognize expects a Uint8Array")
	}
	v := args[0]
	if v.Type() != js.TypeObject || !v.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, errors.New("ktp: __ktpRecognize expects a Uint8Array")
	}
	size := v.Get("length").Int()
	raw := make([]byte, size)
	js.CopyBytesToGo(raw, v)
	return raw, nil
}

// runRecognize executes the pipeline over the decoded input. A deadline
// context is NOT passed to the pipeline: cancellation in Phase 3 only
// abandons (rule 6), and the select below enforces the bounded timeout.
func runRecognize(p *pipeline.Pipeline, input []byte) (ktp.Result, error) {
	decoded, err := image.Decode(bytes.NewReader(input))
	if err != nil {
		return unsupportedInputResult(p.ModelVersion, err.Error()), nil
	}
	tensor, err := image.ToTensor(decoded)
	if err != nil {
		return unsupportedInputResult(p.ModelVersion, err.Error()), nil
	}

	type outcome struct {
		res ktp.Result
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- outcome{res: ktp.FailedResult(p.ModelVersion, ktp.Warning{
					Code:    ktp.WarningPipelineFailed,
					Message: recoverMessage("pipeline.Run", r),
				})}
			}
		}()
		done <- outcome{res: p.Run(context.Background(), tensor)}
	}()

	select {
	case o := <-done:
		return o.res, nil
	case <-time.After(recognizeTimeout):
		return ktp.Result{}, errBridgeAbandoned
	}
}

// unsupportedInputResult builds the failed result for input the decoder
// cannot read: the document result fails with UNSUPPORTED_INPUT instead of
// the call rejecting.
func unsupportedInputResult(modelVersion string, cause string) ktp.Result {
	return ktp.FailedResult(modelVersion, ktp.Warning{
		Code:    ktp.WarningUnsupportedInput,
		Message: "wasm: unsupported input: " + cause,
	})
}

// unsupportedInputJSON marshals the unsupported-input failed result.
func unsupportedInputJSON(modelVersion, cause string) string {
	text, err := json.Marshal(unsupportedInputResult(modelVersion, cause))
	if err != nil {
		// MarshalJSON of a failed result cannot fail in practice; fall back
		// to a minimal valid result rather than rejecting.
		return `{"fields":{},"warnings":[{"code":"UNSUPPORTED_INPUT"}],"meta":{"status":"failed","modelVersion":"unknown","verification":"unverified"}}`
	}
	return string(text)
}

// newPromise builds a JS Promise whose executor runs its body on a
// goroutine, so no js.FuncOf callback ever blocks the event loop (rule 1).
// The executor js.Func is released before the promise is returned (rule 5).
func newPromise(body func(resolve, reject js.Value)) js.Value {
	executor := js.FuncOf(func(this js.Value, pargs []js.Value) interface{} {
		resolve := pargs[0]
		reject := pargs[1]
		go body(resolve, reject)
		return nil
	})
	defer executor.Release()
	return js.Global().Get("Promise").New(executor)
}
