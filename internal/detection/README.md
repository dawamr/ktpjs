# internal/detection

Document text-box postprocessing for the DB (Differentiable Binarization)
detector output, plus recognition crop preparation.

- `db.go`: `Boxes` thresholds the detector probability map at `Thresh`,
  labels 8-connected components, scores each by mean probability, drops
  components below `BoxThresh` or `MinSize`, unclips each axis-aligned box
  by `delta = UnclipRatio * area / perimeter`, and maps boxes back to the
  original image size. Zero boxes yields `ErrNoTextBoxes`, which callers
  must map to a failed document, not a fake partial result. Non-finite
  (NaN/Inf) probabilities fail closed with an error. At most `MaxBoxes`
  (default 1000) components are considered, in scan order (top-to-bottom,
  left-to-right); components beyond the cap are dropped deterministically.
  The cap bounds peak memory on adversarial masks (a checkerboard map can
  produce one component per pixel); scan-order capping rather than
  score-based selection is what keeps the cap O(1) extra memory.
- `crop.go`: `CropResize` crops each box from the RGB8 source, resizes to
  the recognition height (48) keeping aspect, right-pads the batch to a
  common width, normalizes to `(x/255 - 0.5) / 0.5`, and returns a
  `[N,3,48,W]` tensor. Boxes are sorted top-to-bottom then left-to-right
  (defensively; input from `Boxes` is already sorted). Each crop's target
  size is computed from the box before any allocation and checked against
  a running batch budget of `MaxTotalBytes/4` float32 elements, so an
  oversized batch fails early instead of allocating crop by crop. A crop
  wider than `MaxRecWidth` (1280) after scaling is clamped to that width,
  so one wide line cannot pad the whole batch to its width. Padding is
  0.0: PaddleOCR pads the already-normalized recognition tensor with
  zeros (gray 127.5 pre-normalization), not black — verified against
  RapidOCR v3.10.0 `ch_ppocr_rec/main.py` `resize_norm_img` (padding is
  applied after normalization; see `docs/research/phase4-model-candidates.md`,
  "Preprocessing verified from source"). Channel order in the output
  tensor is B,G,R to match the upstream BGR preprocessing.

- `quad.go`: rotated text geometry. `Quad` is four corners ordered TL,
  TR, BR, BL; `QuadOrder` applies the DB extreme-point rule (TL min x+y,
  BR max x+y, TR max x-y, BL min x-y) and is stable under corner
  shuffling. `Area` is the shoelace area, `Valid` rejects zero-area or
  sub-minimum-edge polygons, `Bounds` rounds and clamps the axis-aligned
  hull to the frame, and `Contains` tests a point by edge sign.
- `dbquad.go`: `BoxesQuads` returns the legacy `Boxes` result unchanged
  plus a fitted quad per component. Both come from one labeling pass:
  components are thresholded and 8-connected-labeled once, each is filtered
  and unclipped with exactly the `Boxes` rules, and the surviving
  component's pixels feed the fit (centroid, covariance principal axis,
  point extents, same `delta`). Bounds therefore stay byte-identical to the
  legacy path; only the fit is new. A component whose covariance fit
  degenerates (round blob, collinear pixels) falls back to its axis-aligned
  bounds, so the quad is never degenerate. Fails closed exactly like
  `Boxes`; the accepted-pixel indices are kept only on this path.
- `quadcrop.go`: `CropResizeQuads` rectifies each quad into a horizontal
  crop of the recognition height (48) by inverse-mapping destination
  pixels onto the quad's bilinear surface, sampling the source with the
  same pixel-center scheme and edge clamping as `image.ResizeBilinear`.
  Widths, sorting, zero padding, `MaxRecWidth`, batch budget and channel
  order match `CropResize` so the `[N,3,48,W]` layout is unchanged.
- `DBDetector.UseQuads` switches crop preparation to the quad path (off
  by default). The returned boxes remain the legacy axis-aligned bounds
  in crop-row order, so layout and the detector contract are unaffected;
  only the recognizer crop is straightened.

Recognition crops use bilinear interpolation; nearest-neighbor remains
available as `image.ResizeNearest` for other primitives. The `Box` type is
re-exported from `internal/image`. No
external Go dependency. Evidence is synthetic-only; no accuracy claim.
