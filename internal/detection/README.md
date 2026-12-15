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

Spike scope: axis-aligned boxes only; rotated boxes are out of scope.
Recognition crops use bilinear interpolation; nearest-neighbor remains
available as `image.ResizeNearest` for other primitives. The `Box` type is
re-exported from `internal/image`. No
external Go dependency. Evidence is synthetic-only; no accuracy claim.
