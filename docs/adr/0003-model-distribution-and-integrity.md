# ADR-0003: Model distribution and integrity

## Status

Proposed

## Context

The engine needs ONNX model binaries for detection and recognition. Principles
from spec §§8–9: model binaries never live in Git; corrupted or swapped models
must be detected before inference; configured paths are self-hosted; there is
no default remote URL or hidden runtime fetch. Phase 1 downloads nothing. The
npm package ships JS, declarations, WASM, runtime assets and docs; models are
separate artifacts.

## Decision

Distribute models as **self-hosted, manifest-described,
SHA-256-verified artifacts**:

- `models/manifest.json` is validated against `models/manifest.schema.json`
  and records each model's id, kind, version, URL, file, SHA-256, size,
  license and input/output specs.
- `scripts/fetch-models.mjs` downloads entries into `models/<kind>/<file>`,
  verifies SHA-256, deletes a mismatching file and exits non-zero. `--dry-run`
  prints the plan without network use.
- The browser SDK verifies each model's SHA-256 (WebCrypto) before handing it
  to ONNX Runtime Web; `integrity: 'strict'` refuses on mismatch.
- Models load only from configured, self-hosted paths; no default remote URL.

No model candidate is selected by this ADR. PP-OCR is an initial candidate
for Phase 4 evaluation, not a dependency or an endorsement.

## Alternatives

- **Commit binaries to Git (rejected):** bloats the repo and violates the
  no-binaries constraint.
- **Ship models in the npm package (rejected):** couples code and data
  releases and complicates model licensing.
- **Fetch from a default CDN without verification (rejected):** hidden
  network behaviour and no integrity guarantee.
- **Host models centrally at runtime (rejected):** prevents self-hosting and
  creates a default network dependency.

## Consequences

- Hosts control model delivery and can operate without a project-controlled
  CDN.
- SHA-256 protects integrity, not authenticity of the manifest or its
  distribution channel; hosts must protect manifest updates.
- Model binaries stay out of Git and npm package payloads.
- Licenses are recorded in the manifest and generated license inventory.

## Unresolved risks

- Model choice, license compatibility and sign-off remain open until Phase 4.
- A compromised manifest and its matching hash can authorize a malicious
  model; distribution of trusted manifest updates remains host responsibility.
- Exact model sizes and hosting/cache behavior are not established yet.

## Revisit criteria

- Revisit immediately if a configured model's computed SHA-256 differs from
  its manifest digest (metric: integrity mismatch count; any mismatch blocks
  loading and triggers investigation).
- Revisit when a selected model's license changes or legal review does not
  approve its use (metric: documented license/sign-off state; any change or
  missing approval blocks adoption).
- Revisit before Phase 4 model integration when the model, license and
  self-hosted artifact workflow are selected and recorded.
