# Phase 4 research: candidate ONNX models for in-browser KTP OCR

**Status:** research only, 2026-12-11. Nothing here is downloaded into the repo,
integrated, or committed as a dependency. Every candidate is a proposal for the
Phase 4 spike; model and license sign-off stays owner-needed
(`docs/OPEN-DECISIONS.md` #3). No model binaries exist in the repo (ADR-0003,
`docs/MODEL-MANAGEMENT.md`).

**Verification note:** facts marked **[measured]** were confirmed on 2026-12-11
by downloading the actual ONNX files into a scratch directory _outside this
repo_, inspecting them with onnxruntime 1.26, and deleting them. Nothing was
added to `models/` or Git. Facts marked **[author-reported]** come from the
upstream project and were not independently reproduced. Facts marked
**[unverified]** could not be confirmed from a primary source.

## Constraints recap (from repo docs)

- Pipeline: Go owns pre/post-processing; only the neural forward pass crosses
  the `Detector`/`Recognizer` interfaces (`internal/pipeline/runtime.go`,
  ADR-0001 addendum). Inference = ONNX Runtime Web inside the Worker
  (`docs/ARCHITECTURE.md`).
- Baseline runtime: single-threaded WASM EP; threads/SIMD/WebGPU optional and
  require cross-origin isolation, which is not assumed
  (`docs/OPEN-DECISIONS.md` #7, `docs/OCR-PIPELINE.md` stage 9).
- Models: self-hosted, manifest-described, SHA-256-verified (ADR-0003).
- ORT Web browser support (verified from
  <https://onnxruntime.ai/docs/get-started/with-javascript/web.html>): the
  WASM (CPU) EP works in Chrome/Edge, Safari, Firefox, iOS, Android and Node;
  the WebGPU EP is Chromium-only (Chrome/Edge 113+ on Windows, 121+ on
  Android/macOS), no Safari and no Firefox. **WASM EP is the only safe
  baseline; WebGPU is an optional accelerator only.**

---

## 1. Candidates

### 1a. Text detection: PP-OCR DB detectors (PaddleOCR)

- **Upstream source:** <https://github.com/PaddlePaddle/PaddleOCR>
  (PaddlePaddle/PaddleOCR). Inference weights are published as Paddle `.tar`
  bundles at `https://paddle-model-ecology.bj.bcebos.com/paddlex/official_inference_model/paddle3.0.0/<MODEL>_infer.tar`
  (links verified in the official model list,
  <https://www.paddleocr.ai/latest/en/version3.x/model_list.html>).
- **License:** repo is **Apache-2.0** (verified: license badge and `LICENSE`
  on the repo). The pretrained model weights are distributed inside the same
  repo/ecosystem; there is no separate per-model license file, so the weights
  are treated as Apache-2.0 by inheritance. **[unverified at per-file level:
no standalone model LICENSE was found; legal sign-off still owner-needed.]**
- **ONNX availability:** PaddleOCR publishes Paddle format only. Two routes:
  1. **RapidOCR conversions** (already ONNX, recommended): RapidAI/RapidOCR
     (<https://github.com/RapidAI/RapidOCR>, Apache-2.0, `LICENSE` verified)
     re-publishes converted PP-OCR ONNX models on ModelScope with per-file
     SHA-256 in its manifest (`rapidocr/default_models.yaml`, verified):
     - `https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv6/det/PP-OCRv6_det_small.onnx`
       (SHA-256 `090f04ab...44e1ff94f`, **[measured]** matches the wheel copy)
     - PP-OCRv5/v4 mobile det also available, e.g.
       `.../onnx/PP-OCRv5/det/ch_PP-OCRv5_det_mobile.onnx`.
  2. **Self-conversion** with Paddle2ONNX
     (<https://github.com/PaddlePaddle/Paddle2ONNX>, Apache-2.0) from the
     official `_infer.tar`. Needed only if a variant is missing from RapidOCR.
- **File size (official, from the model list page):** PP-OCRv5 mobile det
  **4.7 MB**; PP-OCRv3 mobile det **2.1 MB**; v5 server det 101 MB (not a
  browser candidate). PP-OCRv6 sizes are not yet published in the official
  table; the RapidOCR ONNX of `PP-OCRv6_det_small` measures **9.9 MB**
  **[measured]**.
- **Tensor shapes [measured]** (PP-OCRv6_det_small ONNX):
  input `x`: float32 `[N, 3, H, W]` (H, W dynamic, multiples of 32);
  output `fetch_name_0`: float32 `[N, 1, H, W]` probability map.
- **Preprocessing (DB det, per RapidOCR implementation, verified from its
  source `rapidocr/ch_ppocr_det/utils.py`):** resize so `min(h, w)` is at
  least `limit_side_len` (default 736, `min` mode), round H/W to multiples of
  32; normalize `(x/255 - 0.5) / 0.5` (mean=std=0.5), CHW, batch dim added.
  See "Preprocessing verified from source" below for exact refs.
- **Postprocessing (DB):** threshold the prob map at `thresh` (default 0.3),
  find contours, per-box score vs `box_thresh` (RapidOCR default 0.5),
  unclip polygons by `unclip_ratio` (RapidOCR default 1.6; PaddleOCR classic
  1.5-2.0), drop boxes with min side < `min_size` (3), map boxes back to the
  original image size. Params are config-level and must be re-tuned on KTP
  captures (labels and values have very different line heights).
- **ORT Web compatibility [measured op scan]:** the det graph uses only
  Conv, ConvTranspose, MaxPool, AveragePool, Relu, Resize, Sigmoid, ReduceMean,
  elementwise ops: all supported by the ORT Web WASM EP. WebGPU EP would also
  handle them but is not a baseline.
- **Accuracy [author-reported, PaddleOCR's own mixed Chinese/English eval
set, not KTP]:** det Hmean: PP-OCRv5 mobile 79.0, PP-OCRv4 mobile 63.8,
  PP-OCRv3 mobile 78.68, PP-OCRv5 server 83.8. PP-OCRv6 metrics not yet
  published in the official table (placeholders "-"). No KTP-specific
  detection numbers exist upstream; ktp-kit's use of PP-OCRv6 small det is
  evidence it works on KTP layouts but no numbers were published per stage.
- **Latin/KTP coverage:** detection is language-independent; the question is
  only box quality on the dense two-column KTP layout.

### 1b. Text recognition: PP-OCRv6/v5/v4/v3 rec (PaddleOCR)

- **Upstream source:** same repo and model list as above. The multilingual
  rec models are the relevant ones: `latin_PP-OCRv3_mobile_rec` (8.7 MB,
  76.93% avg acc on PaddleOCR's multilingual eval set),
  `en_PP-OCRv4_mobile_rec` (7.5 MB, 70.39%), `PP-OCRv5_mobile_rec` (16 MB,
  81.29% on their Chinese eval set), and PP-OCRv6 (sizes/accuracy not yet
  published upstream).
- **License:** Apache-2.0 as above (same caveat: weights inherit the repo
  license; no separate model license file).
- **ONNX availability:** same two routes. RapidOCR ONNX URLs verified:
  - `https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv6/rec/PP-OCRv6_rec_small.onnx`
    (SHA-256 `6f327246...b3c14884`, **[measured]** matches wheel copy),
    **21.2 MB** **[measured]**.
  - `.../onnx/PP-OCRv4/rec/latin_PP-OCRv3_rec_mobile.onnx` and
    `.../onnx/PP-OCRv4/rec/en_PP-OCRv4_rec_mobile.onnx` also published with
    SHA-256 (from `rapidocr/default_models.yaml`).
- **Tensor shapes [measured]** (PP-OCRv6_rec_small ONNX):
  input `x`: float32 `[N, 3, 48, W]` (W dynamic);
  output `fetch_name_0`: float32 `[N, T, 18710]` where `T = W/8` (e.g. W=320
  gives T=40): a CTC logit frame per 8 pixels of width.
- **Charset [measured]:** the ONNX carries the charset in model metadata
  (`character` key): **18,708 classes** + blank + space = 18,710 output dim.
  It is the PP-OCRv6 multilingual dict (~50 languages including Indonesian
  `id`, plus ~200 diacritical characters and even emoji). KTP needs only ~46
  ASCII characters, so the output layer is ~400x larger than needed; cutting
  the head to the KTP charset (or fine-tuning with a 47-class head, as
  ktp-kit does) is a real size/speed lever. Note ktp-kit fine-tunes on
  synthetic KTP lines and cuts to 47 classes (46 chars + blank) with a
  digit-confusion map, per `docs/REFERENCES.md` (reference only).
- **Preprocessing (CTC rec, per RapidOCR source, verified):** crop the
  detected box, resize to height 48 (v4/v5/v6; v3 uses 32) keeping aspect,
  pad/resize width to a multiple that fits `max_wh_ratio` of the batch
  (default `rec_img_shape` [3, 48, 320]), normalize `(x/255 - 0.5) / 0.5`.
- **Postprocessing:** plain CTC greedy decode (argmax per frame, collapse
  repeats, remove blank), confidence = mean of kept-frame max probs. The
  charset file is embedded in the ONNX metadata for the RapidOCR conversions,
  or shipped as `ppocr_keys_v1.txt` / language dict for others.
- **ORT Web compatibility [measured op scan]:** Conv, BatchNormalization,
  MatMul, Softmax, ReduceMean, Reshape/Transpose/Squeeze: all WASM-safe. No
  exotic ops.
- **Fine-tuning need for KTP fonts:** official models are trained on scene
  text, not KTP's fixed Arial-like layout with colon-separated labels.
  Evidence that adaptation helps: ktp-kit fine-tuned PP-OCRv6 small rec on
  synthetic KTP lines and reports (author-reported) 96.2% of NIK lines and
  85.0% of all text lines exact on 2,400 generated lines
  (`docs/REFERENCES.md`, not reproduced here). Expectation: the stock model
  is usable as a baseline, but KTP font fine-tuning is the main accuracy
  lever after preprocessing. Unverified until our own benchmark.

### 1c. Optional angle classifier: PP-OCR cls

- **Model:** `ch_ppocr_mobile_v2.0_cls` (PaddleOCR; PP-LCNet-based), ONNX via
  RapidOCR: `https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv4/cls/ch_ppocr_mobile_v2.0_cls_mobile.onnx`
  (SHA-256 `e47acedf...a89d6215c`, **[measured]** matches wheel copy),
  **0.59 MB** **[measured]**. Input float32 `[N, 3, 48, 192]`, output `[N, 2]`
  (class 0 / 180) **[measured]**. RapidOCR config: `cls_thresh 0.9`,
  `cls_image_shape [3, 48, 192]`.
- **License:** Apache-2.0 (same caveat).
- **Is it needed?** Probably not for v1: KTP photos from a guided capture are
  upright; the repo's own pre-processing (document detection + alignment,
  `internal/detection`, Phase 4) straightens the card before recognition. A
  per-line 180-degree check is cheap insurance for upside-down lines
  (0.59 MB). PP-OCRv5's `PP-LCNet_x0_25_textline_ori` (official table, size
  listed as 7 MB there) is the newer alternative; size figure unverified.

### 1d. Alternatives considered and rejected or deferred

- **DocAligner (card-corner detection, `DocsaidLab/DocAligner`, Apache-2.0,
  verified via GitHub search):** what ktp-kit uses (lcnet100 int8) for card
  straightening. It solves document detection/alignment, not text detection;
  relevant to `internal/detection` (stage 3), not to text det/rec. Reference
  only per `docs/REFERENCES.md` discipline. Worth a separate spike if our own
  alignment geometry underperforms.
- **TrOCR / encoder-decoder transformers (MIT, e.g. microsoft/trocr-base):
  300 MB+ scale, autoregressive decode; far too heavy for the WASM baseline
  and no CTC interface match. Rejected.
- **EasyOCR (Apache-2.0):** PyTorch weights, no maintained ONNX route for
  its recognizer; conversion effort high. Rejected for now.
- **docTR (Apache-2.0, mindee/doctr):** good det/rec but PyTorch/TF; ONNX
  export possible but less battle-tested in-browser; rec is also CTC. Kept
  as fallback if PP-OCR fine-tuning stalls.
- **Surya (GPL-3.0) and other GPL/AGPL OCR stacks:** excluded by license
  trap (see risks).
- **Tesseract LSTM (Apache-2.0):** no ONNX execution path in ORT Web.
  Rejected.
- **PaddleOCR-VL / PP-DocBee (VLM, GB-scale):** rejected, size.

## 1e. Preprocessing verified from source (2026-12-11)

Fetched with `curl` from RapidOCR tag `v3.10.0` (raw.githubusercontent.com).
This section supersedes the earlier "per RapidOCR implementation, verified"
wording above: those statements were correct, but channel order was missing
and the code did not implement the det resize. Corrections to the earlier
text: none of the numeric values were wrong; the missing piece was channel
order (BGR) and the det resize spec was not implemented in our Go code.

Det (`python/rapidocr/ch_ppocr_det/utils.py`):

- `DetPreProcess.__init__` (lines 43-58): default `mean = [0.5,0.5,0.5]`,
  `std = [0.5,0.5,0.5]`, scale `1/255`; `limit_side_len=736`,
  `limit_type="min"`.
- `DetPreProcess.resize` (lines 76-110): if `min(h, w) < limit_side_len`,
  ratio = `limit_side_len / min(h, w)`; else ratio = 1.0. Then
  `resize_h = round(h*ratio/32)*32`, `resize_w = round(w*ratio/32)*32`
  (both >= 32), and a bilinear (`cv2.resize` default INTER_LINEAR) resize to
  that size. There is no max-side cap inside the det preprocess (the
  `min_side_len`/`max_side_len` 30/2000 caps in `config.yaml` Global are a
  separate input-image gate in the main pipeline, not the det resize).
- `normalize` (lines 70-71): `(x/255 - mean)/std` per element, i.e.
  `(x/255 - 0.5)/0.5`; `permute` (73-74) to CHW.
- Config values (det): `python/rapidocr/config.yaml` lines 141-144:
  `limit_side_len: 736`, `limit_type: min`, `std/mean: [0.5,0.5,0.5]`.
- `ch_ppocr_det/main.py` `TextDetector.__call__` (lines 49-68): the prob map
  is postprocessed with `ori_img_shape` = the _original_ H/W, so boxes are
  mapped from the resized frame back to original coordinates.

Rec (`python/rapidocr/ch_ppocr_rec/main.py`):

- `resize_norm_img` (lines 162-183): `img_width = int(48 * max_wh_ratio)`;
  `resized_w = ceil(48 * w/h)`, capped at that `img_width`; bilinear resize
  to `(resized_w, 48)`; `x/255 - 0.5` then `/0.5`; transpose to CHW; pad
  right with zeros to `img_width` **after** normalization (padding value
  0.0, i.e. gray 127.5 pre-normalization). Batch width = max of the batch's
  ratios (lines 115-129).

Channel order (both det and rec): **BGR**.

- `python/rapidocr/utils/load_image.py` `LoadImage.convert_img` (lines
  128-152): every input is converted to BGR — `str`/`Path`/`bytes`/PIL
  inputs go through `cv2.cvtColor(..., COLOR_RGB2BGR)`; `np.ndarray`
  inputs are assumed to already be BGR. The whole pipeline (det preprocess,
  crop, rec preprocess) therefore operates on BGR planes, and `permute`
  (det) / `transpose((2,0,1))` (rec) put B,G,R as planes 0,1,2.
- Because mean=std=0.5 is per-channel symmetric, an RGB/BGR swap produces
  no error anywhere, only silently degraded accuracy. Our Go code was
  feeding RGB planes; it now feeds BGR to match upstream
  (`internal/image/tensor.go` NormalizeBGR/ToTensor, plane order B,G,R;
  `internal/detection/dbdetector.go` tensorToRGB8 converts BGR planes back
  to the internal RGB8 image; `internal/detection/crop.go` CropResize
  emits B,G,R planes for the rec tensor).
- The model's own `inference.yml` (modelscope `PP-OCRv6_det_small.onnx`
  etc.) carries no preprocessing spec — preprocessing lives in the
  RapidOCR python sources above, not in the ONNX metadata.

What our code now does to match (`internal/detection/dbdetector.go`):

- `detResizeTarget`: min side < 736 -> upscale to 736; both sides rounded
  to multiples of 32 (min 32); bilinear `resizeCHW` (pixel-center mapping,
  matching cv2.INTER_LINEAR) before the forward; `Boxes` already maps the
  prob-map coordinates back to the original frame.
- Mean/std stay `(x/255-0.5)/0.5` (0.5/0.5, per channel), CHW.
- Rec crop/resize: height 48, aspect-kept width, right-pad with 0.0 after
  normalization (matches upstream; see `internal/detection/crop.go`).

Not verified empirically: we did not run the ONNX models on a synthetic
text image to compare RGB vs BGR outputs; the BGR conclusion is from
source reading only. No accuracy claim is made.

## 2. How ktp-kit approaches it (reference only, not copied)

From `docs/REFERENCES.md` (already verified there; not re-derived here):
DocAligner lcnet100 int8 card-corner detection -> straighten to a fixed
856x540 card -> PP-OCRv6 small det -> PP-OCRv6 small rec fine-tuned on
synthetic KTP lines, output cut to 47 classes -> fixed-layout row
reconstruction -> field parsing -> snapping to official lists + NIK
cross-checks. Runtime ONNX Runtime Web (WASM), models brotli-compressed and
cached; ~7.1 MB one-time model+runtime download; multi-core needs COOP/COEP
or reads are ~3x slower. Its accuracy figures are author-reported.

For us the transferable ideas (already in the design docs) are: fixed-layout
row reconstruction with an explicit "no reliable row" path, layer separation
with oracle inputs, charset restriction, and NIK-anchored validation. The
model choices themselves are what this document evaluates independently.

## 3. Benchmark plan (Phase 4 spike)

Metrics:

- **Field exact match rate** per KTP field (the 14+ fields of the parser
  contract), primary metric.
- **CER per field** (character error rate on the raw recognized line before
  normalization), secondary, to separate OCR error from parser error.
- Line-level exact match and NIK-line exact match (ktp-kit-style, for
  comparability).
- Detector Hmean (precision/recall of boxes vs hand boxes) on a small labeled
  subset.
- Latency per stage and total, cold and warm, on the target browser matrix;
  WASM size and model download size (budget-setting for ADR-0002).

Dataset needs (privacy-first, per `docs/OPEN-DECISIONS.md` #4):

- **Only synthetic or explicitly authorized data.** Synthetic KTP-like images
  generated from non-real identity data (random names from a name corpus,
  valid-format but fictitious NIKs, generated wilayah codes), rendered with
  KTP-like fonts, camera-ish distortions (blur, glare, perspective, JPEG).
  Never touch or print `dummy-sample-ktp/`; never put real identity data in
  the repo, fixtures, CI, logs, or this document.
- If the owner later authorizes real photos: explicit written authorization,
  minimum necessary count, storage outside Git, and no faces/identities in
  committed fixtures (crops of text regions only, still synthetic preferred).

Protocol sketch:

1. Stock det + stock rec, no KTP adaptation, on synthetic set -> baseline
   field EM / CER.
2. Add charset cut (46 chars + blank) to the rec output -> re-measure.
3. Fine-tune rec on synthetic KTP lines -> re-measure (the ktp-kit path).
4. Tune DB postprocess params (box_thresh, unclip_ratio) on KTP boxes.
5. Quantization trial (int8 dynamic) -> size/latency vs accuracy delta.
6. Only then WebGPU/threads trials on the browser matrix (needs COOP/COEP).

## 4. Risks

- **License traps:** Surya and several other OCR stacks are GPL-3.0; AGPL
  variants exist in the OCR space. Any GPL/AGPL model or conversion would
  contaminate the SDK distribution. Avoid.
- **Weights vs code license:** the Apache-2.0 of PaddleOCR/RapidOCR covers
  their repos; the _weights_ have no standalone license file. Apache-2.0 has
  no patent-grant ambiguity like the old "PaddlePaddle Model Zoo" terms some
  old mirrors carried; but per-file confirmation was not possible. Owner
  legal sign-off required before shipping (ADR-0003 revisit criterion).
- **Training data terms:** the models were trained on public scene-text
  datasets (PaddleOCR's own + public sets). The licenses of those datasets do
  not restrict inference use of the released weights under Apache-2.0, but
  this has not been verified dataset-by-dataset **[unverified]**.
- **ModelScope as a source host:** the ONNX files live on modelscope.cn
  (Chinese service). We self-host after one download and pin SHA-256
  (ADR-0003), so runtime never touches ModelScope. Availability risk is
  download-time only; keep a second pinned copy (e.g. the RapidOCR PyPI wheel
  also bundles the models, verified above).
- **Charset bloat:** the multilingual rec head (18,710 classes) costs size
  and latency in WASM; the cut/fine-tune lever matters more than model choice
  between v5/v6 small rec.
- **PP-OCRv6 metrics unpublished:** official accuracy for v6 is not in the
  model list yet ("-"); v5 numbers are the last published anchor.
- **Dynamic shapes in WASM:** det input is fully dynamic [N,3,H,W]; fixed
  shapes per resize target may help WASM EP planning. Spike item.
- **ktp-kit numbers are author-reported**; do not treat 96.2%/85.0% as
  expected performance for our implementation.

## 5. Ranked recommendation (cheapest-first)

1. **PP-OCRv6 small det + PP-OCRv6 small rec (RapidOCR ONNX, Apache-2.0), WASM
   EP, stock weights, charset cut to 47 classes at decode time.** Total
   ~31 MB raw (9.9 + 21.2), brotli-compressible like ktp-kit does. Cheapest
   path to a working Phase 4 spike: verified ONNX with SHA-256, verified
   shapes, all ops WASM-safe, Go side implements DB postprocess + CTC decode
   (already planned in `internal/detection`/`internal/recognition`).
2. **Then fine-tune rec on synthetic KTP lines** (ktp-kit's proven lever) and
   re-benchmark; consider a 47-class head, which also cuts the rec ONNX.
3. **Fallback rec candidates if fine-tuning stalls:** `latin_PP-OCRv3_mobile_rec`
   (8.7 MB, Latin-focused dict) or `en_PP-OCRv4_mobile_rec` (7.5 MB) from the
   same RapidOCR ModelScope path.
4. **Angle classifier:** defer; add the 0.59 MB cls model only if upside-down
   lines appear in benchmarks.
5. **DocAligner:** separate alignment spike only if our own `internal/detection`
   geometry underperforms.

## 6. Source URLs (verified 2026-12-11)

- PaddleOCR repo + license: https://github.com/PaddlePaddle/PaddleOCR
- Official model list (sizes, accuracy, download links):
  https://www.paddleocr.ai/latest/en/version3.x/model_list.html
- PP-OCRv6 intro: https://www.paddleocr.ai/latest/en/version3.x/algorithm/PP-OCRv6/PP-OCRv6.html
- RapidOCR repo + license: https://github.com/RapidAI/RapidOCR
- RapidOCR ONNX model manifest (URLs + SHA-256):
  https://www.modelscope.cn/models/RapidAI/RapidOCR (files under
  `resolve/v3.10.0/onnx/...`; manifest text verified inside the
  `rapidocr` PyPI wheel 3.10.1, `rapidocr/default_models.yaml`)
- Paddle2ONNX: https://github.com/PaddlePaddle/Paddle2ONNX
- ONNX Runtime Web browser matrix:
  https://onnxruntime.ai/docs/get-started/with-javascript/web.html
- DocAligner: https://github.com/DocsaidLab/DocAligner (Apache-2.0)
- ktp-kit (reference only): https://github.com/Khusyasy/ktp-kit
