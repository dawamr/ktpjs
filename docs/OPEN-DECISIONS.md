# Open decisions

Outstanding items carried from spec §12. Resolve with the named evidence or review before the relevant implementation is committed.

1. **Exact `Detector`/`Recognizer` signatures and tensor type** — **Resolved by decision (2026-12-10): approach B approved by the owner** (ADR-0001 addendum accepted); the Phase 3 async-bridge spike implemented the existing `Detect`/`Recognize` signatures unchanged across the Go↔JS bridge. The signatures still **unfrozen** pending the first real benchmark (Phase 4). Keep the placeholder contracts unstable until then.
2. **WASM size and cold-start budgets; target browsers/devices (minimum browser matrix)** — **measure-first** on target devices; establish budgets and minimum versions from the first benchmark.
3. **Which models, their licenses, and whether KTP-specific preprocessing suffices** — **owner-needed** model and license sign-off; evaluate preprocessing with authorized data before integration.
4. **Authorized/synthetic test data source for accuracy fixtures** — **owner-needed** source and authorization; only synthetic or explicitly authorized data may be used.
5. **Package scope/name and internal registry** — **owner-needed**; `@internal/ktp-ocr` is a placeholder.
6. **Source control hosting and CI provider** — **owner-needed** hosting decision. Git is initialized without a remote; GitHub Actions is only a template, with no secrets or publishing.
7. **ORT Web execution provider strategy** — **spike**; establish baseline and measure WASM-SIMD/threads and optional WebGPU. Threads/SIMD require cross-origin isolation; do not assume it.
8. **License for the repo itself (internal/proprietary vs OSS)** — **owner-needed**; `LICENSE` remains a placeholder until decided.
9. **NIK two-digit-year century policy** — **Resolved by the owner, 2026-12-10.** A NIK encodes only the last two digits of the birth year, so the century cannot be inferred structurally. The owner decision: accept BOTH century readings, 19YY and 20YY. Month and day checks stay century-independent; leap-day (29 Feb) is valid when either reading is a leap year; the consistency check against `tanggalLahir` (canonical DD-MM-YYYY) emits `NIK_DOB_MISMATCH` only when the day, month, or year matches neither 19YY nor 20YY. No field value is altered. Implemented and tested in `internal/validation/nik.go`; the structural birth date keeps the canonical 20YY reading as a comparison value only, never evidence of the person's birth year.

**Phase 3 status note (2026-12-10):** no new decisions resolved by Phase 3.
The integration (pipeline + wasm adapter + TS SDK with a fake inference
runner) is complete; real OCR and the first benchmark are Phase 4. Evidence
so far is Node plus HeadlessChrome Worker only; Safari/Firefox untested.
Decision 2 (size/cold-start budgets, browser matrix) stays measure-first
until the Phase 4 benchmark; the Phase 3 WASM size numbers are recorded in
`cmd/wasm/README.md` without budget claims.

## Environment defaults (§12a)

- Browser matrix: evergreen Chrome, Edge, Safari, Firefox; **measure-first** minimum browser versions from the first benchmark.
- WASM size and cold-start budgets: **measure-first**, then set in ADR-0002.
- ONNX Runtime Web baseline: single-threaded WASM. Threads, SIMD, and WebGPU are optional and require cross-origin isolation; cross-origin isolation is not assumed.
- Node baseline: Node 26 LTS; fallback to Node 24 only via an ADR note if a dependency blocks Node 26.

## Additional repository issue

- **`models/wilayah/wilayah.csv` provenance and license** — **resolved for use** (2026-12-10). The owner confirmed the file is their own data and approved both its use for NIK region checks and committing it. Source is retained unchanged as a tracked dataset; the compact generated table lives in `internal/validation/wilayah_data.go`. Upstream provenance and license details beyond owner approval are still unknown and are not asserted anywhere.
