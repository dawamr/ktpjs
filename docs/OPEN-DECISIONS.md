# Open decisions

Outstanding items carried from spec §12. Resolve with the named evidence or review before the relevant implementation is committed.

1. **Exact `Detector`/`Recognizer` signatures and tensor type** — **spike** after the Phase 3 async-bridge spike and benchmark. Keep the placeholder contracts unstable until then.
2. **WASM size and cold-start budgets; target browsers/devices (minimum browser matrix)** — **measure-first** on target devices; establish budgets and minimum versions from the first benchmark.
3. **Which models, their licenses, and whether KTP-specific preprocessing suffices** — **owner-needed** model and license sign-off; evaluate preprocessing with authorized data before integration.
4. **Authorized/synthetic test data source for accuracy fixtures** — **owner-needed** source and authorization; only synthetic or explicitly authorized data may be used.
5. **Package scope/name and internal registry** — **owner-needed**; `@internal/ktp-ocr` is a placeholder.
6. **Source control hosting and CI provider** — **owner-needed** hosting decision. Git is initialized without a remote; GitHub Actions is only a template, with no secrets or publishing.
7. **ORT Web execution provider strategy** — **spike**; establish baseline and measure WASM-SIMD/threads and optional WebGPU. Threads/SIMD require cross-origin isolation; do not assume it.
8. **License for the repo itself (internal/proprietary vs OSS)** — **owner-needed**; `LICENSE` remains a placeholder until decided.
9. **NIK two-digit-year century policy** — **owner review needed before the behavior is frozen.** A NIK encodes only the last two digits of the birth year, so the century cannot be inferred structurally. The implemented policy (documented in `internal/validation/nik.go`) reads YY as 20YY (2000-2099): deterministic, and it keeps every February 29 with YY divisible by 4 valid. The resulting birth date is a structural comparison value only, never evidence of the person's birth year. Month/day checks are independent of the century; only leap-day handling uses the year.

## Environment defaults (§12a)

- Browser matrix: evergreen Chrome, Edge, Safari, Firefox; **measure-first** minimum browser versions from the first benchmark.
- WASM size and cold-start budgets: **measure-first**, then set in ADR-0002.
- ONNX Runtime Web baseline: single-threaded WASM. Threads, SIMD, and WebGPU are optional and require cross-origin isolation; cross-origin isolation is not assumed.
- Node baseline: Node 26 LTS; fallback to Node 24 only via an ADR note if a dependency blocks Node 26.

## Additional repository issue

- **`models/wilayah/wilayah.csv` provenance and license** — **resolved for use** (2026-12-10). The owner confirmed the file is their own data and approved both its use for NIK region checks and committing it. Source is retained unchanged as a tracked dataset; the compact generated table lives in `internal/validation/wilayah_data.go`. Upstream provenance and license details beyond owner approval are still unknown and are not asserted anywhere.
