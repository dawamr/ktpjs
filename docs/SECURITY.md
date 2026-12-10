# Security

Threat model and security mechanisms for the KTP OCR engine. Mechanisms are
proposed per spec §8; the requirements are confirmed.

## Threat model

Assets: the user's KTP image, extracted field values, model files, the WASM
core, and the host app's form data.

Threats:

1. **Image exfiltration.** Any path that sends the image (or a derivative)
   off the device. Mitigation: no network calls at runtime; models and WASM
   load only from configured, self-hosted paths; no default remote URL.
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
`cmd/wasm` behind the `js && wasm` build tag. The adapter exposes one
Promise-returning entry point; the SDK never exposes Go or ORT objects to
the host app. ONNX Runtime Web runs inside a worker the SDK manages.

## Model integrity

`models/manifest.json` records id, kind, version, https URL, filename,
SHA-256, size, license and input/output spec for every model. The SDK verifies
the hash (WebCrypto) before handing the file to the runtime; strict mode
fails closed. `scripts/fetch-models.mjs` verifies SHA-256 on download and
deletes the file on mismatch. Binaries never enter Git.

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
