# internal/pipeline

Pipeline orchestration: tensor -> Detect -> Recognize -> Decode -> row
reconstruction (layout) -> parse -> numeric repair -> NIK consistency
validation. Depends only on the `Detector`, `Recognizer` and `TextDecoder`
stage interfaces (contracts in Phase 1, orchestration in Phase 3).

## Run

`Pipeline.Run(ctx, in Tensor) ktp.Result` executes the full stage chain over
an already-decoded input tensor (the caller does `image.Decode` +
`image.ToTensor`; `internal/image` imports this package, so the dependency
points this way on purpose):

- pre-cancelled context or invalid input tensor: `ktp.FailedResult` with the
  `CANCELLED` / `PIPELINE_FAILED` warning, no stage invoked;
- detector error: failed result with `PIPELINE_FAILED` (a cancellation maps
  to `CANCELLED`);
- recognizer or decoder error: partial result, every field missing, one
  document-scoped `RECOGNITION_FAILED` warning (cancellation maps to
  `CANCELLED` and a failed result);
- success, `Layout: false` (Phase 4 legacy behavior): `parser.ParseLines`
  output with `validation.AddNIKConsistencyWarnings` applied;
- success, `Layout: true` (real runs; `cmd/wasm` sets this): the decoded
  lines go through `internal/layout` row reconstruction (`GroupRows` ->
  `ValueColumn` -> `SplitRow` -> `AttachContinuations`, continuation rows
  merged) and `parser.ParseRows`, then `validation.RepairNumericFields`
  (conservative, structurally-gated NIK/date digit repair) and finally
  `validation.AddNIKConsistencyWarnings`. Lines without boxes are dropped by
  row grouping: zero rows is not an error, the result is all-missing
  partial. The parser never sees geometry; `meta.status` is `partial` unless
  every field is ok (`complete`).

`meta.durationMs` is measured inside `Run`; `meta.verification` is forced to
`unverified` by `MarshalJSON`. Phase 4 adds the real OCR path: the JS worker
selects an ONNX Runtime Web runner (`runnerSelection.ts`) when `config.models`
is present (PP-OCRv6 small det + rec, charset from the rec ONNX `character`
metadata); otherwise the legacy fake runner is used (synthetic echo, no
accuracy). Status: implemented in Phase 3 over the stage interfaces, Phase 4
adds the real model path; partial extraction only, no verdicts. Evidence:
Go-native tests and Node/headless-Chrome integration through `cmd/wasm`;
Safari/Firefox untested.
