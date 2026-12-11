# internal/recognition

Text recognition postprocessing: CTC decode of recognizer output
probabilities into `parser.TextLine` values.

## CTCDecoder

`NewCTCDecoder(labels)` builds a decoder. `Labels` is the charset excluding
blank, with space as the final label (PP-OCR layout: blank is class 0, so
class `k` maps to `Labels[k-1]`). Labels must be non-empty and contain no
empty strings. Duplicate labels are allowed: each class maps to its own
`Labels` entry, so repeated characters decode faithfully. (The upstream
PaddleOCR charset `ppocr_keys_v1.txt` contains no duplicates, but other
charsets may; duplicates are accepted, not rejected.)

`Decode(ctx, tensor)` takes recognizer output of shape `[N,T,C]` and returns
one `parser.TextLine` per batch row:

- per frame: argmax over classes; blank frames are skipped;
- consecutive duplicate classes collapse to one symbol (CTC repeat collapse);
- `Confidence` is the mean of the kept (non-blank) frames' max probabilities;
  an all-blank row yields empty text and nil confidence.

Errors: cancelled context (checked per batch row), invalid tensor, non-3D
shape, `C != len(Labels)+1`, `BlankIndex != 0` (the `Labels[k-1]` mapping is
only valid when blank is class 0), empty label string, non-finite values.

## Caller contract (PP-OCR rec models)

- The rec model's graph already ends in Softmax: the output tensor holds
  probabilities, not logits. Do NOT apply softmax again before `Decode`.
- The caller must append the space label as the LAST element of `Labels`
  when the model metadata charset excludes it (PP-OCR layout: space is the
  final output class, after the blank-prefixed charset).

Imports only `context`, `math`, `strings`, `internal/parser`,
`internal/pipeline`. No `syscall/js`, no ONNX, no external dependency.

Phase 4 spike: synthetic-only evidence, no accuracy claim.
