# Security

Threat model and security mechanisms for the KTP OCR engine. Mechanisms are
proposed per spec §8; the requirements are confirmed.

## Threat model

Assets: the user's KTP image, extracted field values, model files, the WASM
core, and the host app's form data.

Threats:

1. **Image exfiltration.** Any path that sends the image (or a derivative)
   off the device. Mitigation: the runtime makes no off-origin requests; it
   only fetches same-origin assets from the configured `base` (models, WASM,
   ORT, manifest), each SHA-256-verified before use; no default remote URL.
   Residual risk: `wasm_exec.js` (the Go runtime shim) is loaded from your
   own origin before the hash check can run, so it must be served from a
   non-compromised host; a hijacked origin is outside this guarantee.
2. **Malicious or tampered model.** A substituted model file could alter
   extraction behavior. Mitigation: SHA-256 manifest verified with WebCrypto
   before a model reaches the runtime; `integrity: 'strict'` refuses on
   mismatch.
3. **Malicious dependency / supply chain.** Mitigation: exact-pinned
   dependencies (enforced by `scripts/check-pins.mjs`), lockfiles,
   `pnpm audit` and `govulncheck` in CI, generated license inventory
   (`docs/LICENSES.md`), pinned tool versions installed by
   `scripts/install-tools.sh` from official release sources.
4. **XSS to run code in the page context** (could read the image or results).
   Mitigation: no `eval`/dynamic code from remote origins; see the CSP
   recommendation below.
5. **Memory inspection of a shared device.** Residual image data in memory
   after a call. See honest limits below.

## WASM execution boundary

The Go core runs as WASM in the browser. `syscall/js` appears only in
`cmd/wasm` behind the `js && wasm` build tag. The adapter exposes two
Promise-returning entry points (`__ktpInit`, `__ktpRecognize`); the SDK
never exposes Go or ORT objects to the host app. The SDK manages a classic
Web Worker that fetches and instantiates the WASM core (`worker.ts`,
`wasmLoader.ts`); the worker terminates on `dispose()`, and a crashed
worker is terminated and the instance becomes unusable. Since the Phase 4 spike the worker runs the
real inference path: with the `models` option it loads manifest-verified
PP-OCRv6 models and runs ONNX Runtime Web (single-threaded WASM EP) inside
the same worker, wrapped as a small TS `InferenceRunner`. Without `models`
it falls back to the explicit legacy fake shim (no models, no network),
kept only for legacy tests and to be removed before promotion.

## ORT Web asset integrity (residual risk, 2026-12-16 audit)

The integrity scope covers `ktp-core.wasm` (wasmLoader), the det/rec/corner
ONNX files (modelLoader) and nothing else. Three JS/WASM assets loaded by the
worker are fetched or imported WITHOUT a hash check:

1. `wasm_exec.js`: imported dynamically by `worker.ts` before the WASM
   integrity check (documented above). It defines `globalThis.Go` and runs
   the Go instance, so a tampered copy has full control of the core.
2. `ort-wasm-simd-threaded.mjs` (and its `.wasm` sibling): ONNX Runtime Web
   fetches these itself from `env.wasm.wasmPaths` (`ortRunner.ts`); the SDK
   never sees the bytes, so `modelLoader`/`wasmLoader` cannot hash them. The
   manifest lists the file names (`ort.files`) but no hashes.
3. `ort.env.wasm.wasmPaths` itself is app config, same trust level as
   `base`/`modelPath` (not attacker-controlled).

Attack prerequisite: control of the origin serving these assets (the app's
own host or the configured CDN). Same prerequisite as the existing
`wasm_exec.js` residual risk (threat 1). A hijacked origin can also rewrite
the HTML page, so per-asset hashing is defense in depth, not a boundary.

Proposed fix (not implemented, needs an API decision): add optional
`ortIntegrity: { mjsSha256, wasmSha256 }` (or an `ort.files[].sha256`
manifest extension), pre-fetch and verify the `.wasm` the same way as
`ktp-core.wasm`, and verify the `.mjs` bytes before the dynamic import by
replacing the plain `import(url)` with a verified-blob module
(`import(URL.createObjectURL(new Blob([bytes], {type:'text/javascript'})))`,
module workers allow this) or by fetching + `import('data:text/javascript;base64,...')`
for the glue. Requires T1's asset-list work as a base; do not ship a partial
hash list that gives false assurance.

## Model integrity

`models/manifest.json` records id, kind, version, https URL, filename,
SHA-256, size, license and input/output spec for every model. The SDK verifies
the hash (WebCrypto) before handing the file to the runtime; strict mode
fails closed; `off` skips the check; strict without a recorded hash is an
init error, never a silent pass. The same mechanics now guard the WASM core
itself: `wasmLoader.ts` compares the fetched `ktp-core.wasm` bytes against
the configured SHA-256 with WebCrypto (fetch uses `redirect: 'error'`), and
`wasm_exec.js` is imported before the integrity check and outside its
scope. `scripts/fetch-models.mjs` verifies SHA-256 on download and deletes
the file on mismatch. Binaries never enter Git.

## Browser memory lifecycle

`dispose()` releases WASM memory references and terminates the worker.
**Honest limits:** JavaScript cannot guarantee memory zeroing. A
`ArrayBuffer` that becomes unreachable may be reused by the allocator before
being overwritten, and a worker termination does not scrub freed pages. The
SDK drops references and terminates promptly, but a hostile process with
memory access on the same device is out of scope for these mitigations.

## Privacy guarantees

See `docs/PRIVACY.md`. Summary: image buffers held only for the duration of
a call; no IndexedDB/localStorage/Cache API writes of images; OCR output is
unverified and NIK validation is structural only. Model caching is HTTP
cache only, controlled by the host app's headers.

## Vulnerability management

`make audit` runs `govulncheck ./...` and `pnpm audit --prod` (network, dev/
CI only). Findings are triaged before the next release; no silent
suppressions.

## Recommended CSP

```
default-src 'self';
script-src 'self' 'wasm-unsafe-eval';
worker-src 'self';
connect-src 'self';
img-src 'self' blob:;
```

`wasm-unsafe-eval` is required for WASM compilation; `worker-src 'self'` for
the SDK worker; `connect-src 'self'` for self-hosted model and WASM fetches.
No remote origins are needed at runtime.

**Custom CDN via `base`:** when assets are served from a CDN origin instead
of the app origin, add that origin to `connect-src` (asset fetches) and
`script-src` (`wasm_exec.js` and the ORT `.mjs` module loaded by the worker),
keeping `'wasm-unsafe-eval'`:

```
script-src 'self' https://cdn.example.com 'wasm-unsafe-eval';
connect-src 'self' https://cdn.example.com;
worker-src 'self';
```

Asset fetches use `redirect: 'error'`, so the CDN must not redirect them.
