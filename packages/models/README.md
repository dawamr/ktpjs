# ktp-go-models

Model assets for [ktp-go](../js): the PP-OCRv6 det/rec ONNX weights, the
SHA-256 manifest, and the self-hosted ONNX Runtime Web assets.

**Not published yet.** The weight license is unverified
(`docs/OPEN-DECISIONS.md`, decision 3); this package must not be published
until the per-file weights license is owner-signed-off. While locked, the
repository variable `MODELS_PUBLISH_APPROVED` stays unset and the release
workflow skips this package. `ktp-go` works without it.

## What is inside (after `prepack`)

- `assets/detection/PP-OCRv6_det_small.onnx`, `assets/recognition/PP-OCRv6_rec_small.onnx`:
  fetched and SHA-256-verified at `prepack` by `scripts/fetch-models.mjs`
  (redirect/https rules reused from the repo script). Never committed.
- `assets/ort/`: the exact ONNX Runtime Web 1.26.0 assets the SDK worker
  actually loads (`ort-wasm-simd-threaded.jsep.mjs` + `.wasm`, recorded from
  the HeadlessChrome ORT E2E). Never committed.
- `src/manifest.ts`: generated manifest (model ids, file names, hashes, sizes,
  ORT asset names). Regenerated at `prepack` from the tracked
  `models/manifest.json`. It deliberately records no WASM hash: the WASM core
  belongs to `ktp-go`, which pins it from its own build output.
- `dist/manifest.json`: the same manifest as JSON, exported as
  `./manifest.json` and copied into the web-servable directory by
  `npx ktp-go assets`.

## Install

While the package is unpublished, build it from the repo:

```sh
node scripts/fetch-models.mjs   # downloads + SHA-256-verifies the weights
pnpm --filter ktp-go-models build
```

On npm (after the first publish), it is an `optionalDependency` of `ktp-go`:
`npm i ktp-go` installs it by default; `npm i ktp-go --omit=optional` skips it
(you then serve the models yourself via the explicit `models`/`modelPath`
options).

## API

```ts
import { MODELS_MANIFEST, DEFAULT_BASE, resolveAssetPath } from 'ktp-go-models';

MODELS_MANIFEST.base; // '/ktp-go/'
MODELS_MANIFEST.models[0].sha256; // SHA-256 of the det weights
resolveAssetPath(MODELS_MANIFEST.models[0]); // '/ktp-go/detection/PP-OCRv6_det_small.onnx'
```

## License

Code and the generated manifest: Apache-2.0 (same as the repo). The model
weights keep their upstream licenses; they are **unverified** here and the
package is publish-locked until sign-off. See `LICENSE` and
`docs/OPEN-DECISIONS.md`.
