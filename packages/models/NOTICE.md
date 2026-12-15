# NOTICE

This package redistributes the DocAligner lcnet100 fp32 ONNX weights
(`lcnet100_h_e_bifpn_256_fp32.onnx`), (c) DocsaidLab, licensed under the
Apache License, Version 2.0.

- Project: https://github.com/DocsaidLab/DocAligner
- Source of these weights: official release 1.1.1,
  https://github.com/DocsaidLab/DocAligner/releases/download/1.1.1/lcnet100_h_e_bifpn_256_fp32.onnx
- License: Apache-2.0, per the project's licensing page
  (https://docsaid.org/en/licensing). The full license text ships as
  `THIRD-PARTY-NOTICES` in this package.
- SHA-256: f4117b786e3a18470f3865c93f3c2bd69d9b998edd60f385574a5c665e79594e
- Byte size: 4767987
- Modifications: none (unmodified official fp32 release artifact; no
  quantization or re-export).

Open provenance items (not cleared; no sign-off is claimed):

- Watermark status of the weights: belum dikonfirmasi pemilik (unconfirmed
  by the owner).
- Training data: a mixed corpus that includes MIDV-500/2019/2020 (research
  datasets whose exact licenses are unverified), SmartDoc 2015 (CC BY 4.0),
  CORD v0 (CC BY 4.0), and synthetic composites. DOCSAID states it does not
  own or control the third-party training datasets and cannot grant rights
  on their providers' behalf. The MIDV licensing risk remains open and
  requires owner sign-off before `ktp-go-models` is published.

The PP-OCRv6 det/rec weights in this package are RapidOCR v3.10.0 ONNX
artifacts, Apache-2.0 by repo inheritance (per-file license unverified);
see `models/manifest.json` for their provenance and
`docs/OPEN-DECISIONS.md` for the open sign-off.

No code from ktp-kit is copied or included.
