# internal/alignment

Card corner postprocessing for the DocAligner lcnet100 heatmap model
(Apache-2.0, DocsaidLab), plan Task 5. The model input is a letterboxed
`[1,3,256,256]` RGB-planar CHW float32 tensor in `[0,1]`; its output is four
`128x128` heatmaps in corner order TL, TR, BR, BL. The ONNX forward pass
runs in the JS ORT runner adapter; this Go package owns the deterministic
geometry around it:

- `corners.go`: `PreprocessCorners` letterboxes an RGB8 source to the model
  input with pixel-center bilinear resize, black padding, and returns the
  geometry (scale, offsets) needed to map detections back to source pixels.
  `CornerDetector.DetectFromHeatmaps` extracts each corner from its heatmap
  peak, gates it on `ConfidenceThreshold` (default 0.5, tunable only on
  permitted synthetic tuning samples 0-3), maps the peak back through the
  letterbox geometry, clamps to the frame, and validates the quad (non-zero
  shoelace area). Any failure: empty/NaN/out-of-range heatmaps, a
  sub-threshold corner, a degenerate quad, or a malformed image/shape fails
  closed with an error so callers fall back to classic localization; an
  alignment failure is never an OCR failure. No accuracy claim; status
  stays `unverified`.

All tests use synthetic fixtures with known peaks; no owner data is read on
CI and `dummy-sample-ktp/` is never touched.
