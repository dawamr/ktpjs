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

## Orientation pass (Task 2)

`Run` converts the tensor once through `runStages`, which owns the
Detect -> Recognize -> Decode -> layout/parse chain. That straight result is
scored by `orientationScore`: KTP label text in the decoded lines, a valid
NIK, and the number of `ok` fields, all deterministic and model-free. Only
when the score is below `lowOrientationThreshold` **and** the straight pass
produced at least one line with letters (a real card at a wrong angle still
yields garbled text; a blank frame is not "wrong orientation") does `Run`
try bounded candidates: portrait tensors try 90/180/270 in that fixed order,
landscape tensors try only 180. Each candidate rotates the tensor in place
(`rotateTensor`, exact quarter-turn mapping, same as `image.Rotate`) and
re-runs the same stages. A candidate wins only on a strictly higher score, so
ties keep the straight result; the best candidate is chosen across every angle
that was tried. A candidate ends the search early only when it is readable:
at least one `ok` field and a score above the threshold. Label text alone can
score at the threshold with no parsed field (a wrong quarter turn often does),
so that alone never ends the search; the remaining bounded turn still runs. A
candidate's non-cancellation stage error is ignored and the
straight result is returned; a cancellation while a candidate runs returns
`CANCELLED`. A strong straight card costs no extra inference. Result API and
warning order are unchanged: no new warning codes are added.

`meta.durationMs` is measured inside `Run`; `meta.verification` is forced to
`unverified` by `MarshalJSON`. Phase 4 adds the real OCR path: the JS worker
selects an ONNX Runtime Web runner (`runnerSelection.ts`) when `config.models`
is present (PP-OCRv6 small det + rec, charset from the rec ONNX `character`
metadata); otherwise the legacy fake runner is used (synthetic echo, no
accuracy). Status: implemented in Phase 3 over the stage interfaces, Phase 4
adds the real model path; partial extraction only, no verdicts. Evidence:
Go-native tests and Node/headless-Chrome integration through `cmd/wasm`;
Safari/Firefox untested.
