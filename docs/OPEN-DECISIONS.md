# Open decisions

Outstanding items carried from spec §12. Resolve with the named evidence or review before the relevant implementation is committed.

1. **Exact `Detector`/`Recognizer` signatures and tensor type** — **Resolved by decision (2026-12-10): approach B approved by the owner** (ADR-0001 addendum accepted); the Phase 3 async-bridge spike implemented the existing `Detect`/`Recognize` signatures unchanged across the Go↔JS bridge. The signatures still **unfrozen** pending the first authorized-data
   benchmark (the Phase 4 spike used the same shapes end to end on synthetic
   fixtures; it does not freeze them). Keep the placeholder contracts unstable
   until then.
2. **WASM size and cold-start budgets; target browsers/devices (minimum browser matrix)** — **measure-first** on target devices; establish budgets and minimum versions from the first benchmark.
3. **Which models, their licenses, and whether KTP-specific preprocessing suffices** — **partially resolved for the spike (2026-12-11):** the owner approved the PP-OCRv6 small det + rec set (RapidOCR v3.10.0 ONNX, stock weights) for the Phase 4 spike; the spike ran end to end on synthetic fixtures only. The per-file weights license is unverified (`Apache-2.0` recorded by repo inheritance) and **owner legal sign-off remains open** — no production model shipping until resolved. KTP-specific preprocessing evaluation still needs authorized data.
4. **Authorized/synthetic test data source for accuracy fixtures** — **owner-needed** source and authorization; only synthetic or explicitly authorized data may be used. Real KTP accuracy is unmeasured: the Phase 4 spike proves wiring on synthetic fixtures, nothing about real-world accuracy.
5. **Package name and registry** — npm package name is `ktp-go` (public, `publishConfig.access: public`); final publish decision is owner-needed.
6. **Source control hosting and CI provider** — **owner-needed** hosting decision. Git is initialized without a remote; GitHub Actions is only a template, with no secrets or publishing.
7. **ORT Web execution provider strategy** — **spike baseline established (2026-12-11):** single-threaded WASM EP (`ort.env.wasm.numThreads = 1`), no COOP/COEP, no WebGPU; verified with `onnxruntime-web` 1.26.0 in the Phase 4 spike (Node + HeadlessChrome). Threads and WebGPU remain out of scope and untested; threaded ORT and cross-origin isolation stay open for a later phase.
8. **License for the repo itself** — **decided 2026-12-11: Apache-2.0** (open source). Model weight licenses remain a separate open item.
9. **NIK two-digit-year century policy** — **Resolved by the owner, 2026-12-10.** A NIK encodes only the last two digits of the birth year, so the century cannot be inferred structurally. The owner decision: accept BOTH century readings, 19YY and 20YY. Month and day checks stay century-independent; leap-day (29 Feb) is valid when either reading is a leap year; the consistency check against `tanggalLahir` (canonical DD-MM-YYYY) emits `NIK_DOB_MISMATCH` only when the day, month, or year matches neither 19YY nor 20YY. No field value is altered. Implemented and tested in `internal/validation/nik.go`; the structural birth date keeps the canonical 20YY reading as a comparison value only, never evidence of the person's birth year.

**Release lock mechanism for decision 3 (added 2026-12-14, Task 7):** the
`.github/workflows/release.yml` job `publish-models` fails closed: it
publishes `ktp-go-models` only when the repository variable
`MODELS_PUBLISH_APPROVED` equals the string `true`. The variable is unset by
default, so an unapproved repo never publishes weights; when locked the job
logs the skip and exits 0 so `ktp-go` publishing is unaffected. Flipping the
variable is the explicit owner sign-off action for this decision.

**Package scope (decision 5, 2026-12-14):** `ktp-go-models` is an
unscoped npm name (free as of 2026-12-14). Its first publish creates the
name; the npm Trusted Publisher entry (GitHub `dawamr/ktpjs`, workflow
`release.yml`) must be configured on npm afterwards by the owner. That
configuration is a manual prerequisite, not something the release workflow
or this repository can do.

**Model-package install lock (2026-12-14, easy integration):** until
decision 3 is signed off, `ktp-go-models` is not on npm. Consumers in the
repo take the weights via `node scripts/fetch-models.mjs`; the package is
wired as an `optionalDependency` of `ktp-go` so the future `npm i ktp-go`
path works, and `npm i ktp-go --omit=optional` stays the supported no-model
path. `createKtpOCR()` without options fails with an actionable error when
the package is absent and no explicit `models`/`modelPath` is given.

**Phase 4 status note (2026-12-11):** the model spike is implemented and
recorded in `docs/ROADMAP.md` and `docs/research/phase4-measurements.md`.
Decision 3 is partially resolved (spike direction approved; per-file
weights license sign-off still open); decision 4 stays open (real KTP
accuracy unmeasured; the CER/field-EM harness is a skeleton awaiting
authorized data); decision 7 has a spike baseline (single-threaded WASM
EP). Decision 2 (size/cold-start budgets, browser matrix) stays
measure-first: the Phase 4 measurements are a feasibility baseline, not a
budget, and cover Node + HeadlessChrome only. Remaining production gaps:
remove the legacy fake-runner shim, bilinear resize in recognition crops,
rotated boxes, multi-line alamat, KTP alignment, authorized-data
benchmark, license sign-off, Safari/Firefox, threaded ORT.

## Environment defaults (§12a)

- Browser matrix: evergreen Chrome, Edge, Safari, Firefox; **measure-first** minimum browser versions from the first benchmark.
- WASM size and cold-start budgets: **measure-first**, then set in ADR-0002.
- ONNX Runtime Web baseline: single-threaded WASM. Threads, SIMD, and WebGPU are optional and require cross-origin isolation; cross-origin isolation is not assumed.
- Node baseline: Node 26 LTS; fallback to Node 24 only via an ADR note if a dependency blocks Node 26.

## Additional repository issue

- **`models/wilayah/wilayah.csv` provenance and license** — **resolved for use** (2026-12-10). The owner confirmed the file is their own data and approved both its use for NIK region checks and committing it. Source is retained unchanged as a tracked dataset; the compact generated table lives in `internal/validation/wilayah_data.go`. Upstream provenance and license details beyond owner approval are still unknown and are not asserted anywhere.

## Corner model provenance (Task 7, tilted-photo alignment, 2026-12-15)

The owner revised the corner-model decision to **DocAligner lcnet100 fp32**
(official DocsaidLab weights, Apache-2.0). The manifest entry
`docaligner-lcnet100-corners` records the source URL, SHA-256
(`f4117b78...e79594e`, 4,767,987 bytes) and a `provenance` block. Two
items stay **open** and are **not** signed off:

- **Watermark status: belum dikonfirmasi pemilik** (owner has not
  confirmed the weights are watermark-free).
- **Training-data license risk: MIDV belum disign-off.** The weights were
  trained on a mixed corpus that includes MIDV-500/2019/2020 (research
  datasets, exact licenses unverified). DOCSAID states it cannot grant
  rights over third-party datasets.

These are tracked in `models/manifest.json` (`provenance.watermark`,
`provenance.trainingDataLicense`) and in `packages/models/NOTICE.md`. The
`publish-models` release lock (above) stays in force: `ktp-go-models` must
not publish until these are resolved by the owner. No int8 `corners.onnx`
from ktp-kit is used and no ktp-kit code is copied.
