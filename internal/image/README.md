# internal/image

Generic image input and preprocessing primitives: registered PNG/JPEG decode to tightly packed RGB8, deterministic nearest-neighbor (`ResizeNearest`) and bilinear (`ResizeBilinear`, pixel-center, edge-clamped) resize, RGB planar CHW normalization to float32 in `[0,1]`, rectangular `Crop` over a clamped `Box` (inclusive min, exclusive max), exact `Rotate` for quarter turns (`Rotate`: 0/90/180/270 and equivalent angles, width/height swapped, no interpolation, checked allocation), and adaptation to the pipeline tensor placeholder.

This package performs generic preprocessing only. It does not detect, crop, rectify, or align identity documents, nor does it recognize text or make identity judgments. Input image dimensions and decoded byte size are bounded before allocation; unsupported and malformed input return errors.
