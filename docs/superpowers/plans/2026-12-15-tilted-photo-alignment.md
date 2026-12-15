# Tilted-Photo Alignment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pelurusan foto miring/perspektif agar kartu yang sama memberi field OCR setara dengan foto lurus, tanpa klaim akurasi atau perubahan status `unverified`.

**Architecture:** Tambah bilinear crop rec, orientasi berbasis skor teks, deskew, dan rotated text quads sebelum pelokalan kartu. Jalur utama lalu mendeteksi empat sudut dengan DocAligner lcnet100, memetakan heatmap, dan melakukan homografi ke kanvas 856x540 lewat bilinear Go; jika keyakinan sudut rendah/gagal, coba pelokalan klasik Go lalu UVDoc hanya sebagai fallback yang diizinkan, dan jika itu gagal jalankan jalur saat ini dengan warning. Inferensi ONNX tetap lewat runner JS ORT yang ada; Go menguasai geometri dan orkestrasi.

**Tech Stack:** Go 1.25/std library, Go WASM dengan `syscall/js` hanya di `cmd/wasm`, TypeScript/Vitest, onnxruntime-web 1.26.0 WASM EP satu thread, pnpm, `make`.

**Spec:** `docs/superpowers/specs/2026-12-15-tilted-photo-alignment-design.md` (termasuk “Revisi keputusan pemilik” di akhir).

## Global Constraints

- Model sudut utama adalah DocAligner lcnet100, Apache-2.0, input `[1,3,256,256]`, output `[1,4,128,128]`; urutan heatmap sudut ditetapkan TL, TR, BR, BL.
- Warp homografi 4 titik ke kanvas 856x540 dengan sampling bilinear dilaksanakan di Go.
- Sumber bobot: rilis resmi DocsaidLab atau `corners.onnx` int8 dari `@ktp-kit/models`; bila int8 dipakai, sertakan teks Apache-2.0, NOTICE, dan catatan modifikasi kuantisasi. Jangan menyalin kode ktp-kit.
- Risiko dataset MIDV pada DocAligner tetap terbuka; sign-off lisensi/provenance wajib sebelum `ktp-go-models` terbit. Bobot tidak pernah masuk Git; manifest SHA-256 strict dan self-hosted.
- Varian int8 dibanding fp32 wajib diukur pada data berizin; hasil hanya agregat. Latensi wajib diukur pada HP nyata sebelum rilis.
- Jika sudut tidak yakin/gagal, fallback ke lokalisasi klasik Go dan/atau UVDoc sesuai fallback terverifikasi; jika tetap gagal gunakan jalur sekarang dan warning, bukan galat alignment.
- Orientasi 90/180 memakai skor teks tanpa model, kecuali lisensi dataset doc_ori sudah terverifikasi.
- `dummy-sample-ktp/` hanya lokal. Sampel tuning 0-3; holdout 4-5. Keluaran benchmark agregat saja; jangan simpan/print nilai atau gambar.
- Tidak ada klaim akurasi; `meta.verification` tetap `unverified`; tidak ada pengiriman gambar ke luar perangkat.
- Setiap task TDD memakai data sintetis fiktif. Gate integrasi: `make lint`, `make test`, `make check`; task terkait model juga menjalankan Node/browser ORT tests dan WASM build.
- Tidak ada beta gate atau pemblokiran rilis v1.x.x dari plan ini.

## Review Focus

1. **Tidak ada/heatmap sudut rusak atau lemah:** fallback mempertahankan hasil jalur sekarang dan memberi warning; uji tensor kosong, NaN, confidence rendah, dan sudut hilang.
2. **Quad invalid/di luar gambar/kolinear:** homografi menolak tanpa alokasi/warp tidak aman dan pipeline jatuh ke fallback; uji sudut duplikat, silang, kolinear, batas gambar.
3. **Input orientasi portrait atau terbalik:** skor kandidat 90/180 deterministik, terikat jumlah inferensi, dan tie memilih fallback aman; uji citra sintetis asimetris.
4. **WASM/ORT error, timeout, pembatalan, atau model hash salah:** hasil mengikuti semantik warning/fallback dan tidak pernah mengembalikan hasil terverifikasi; uji di batas adapter dan integrasi.
5. **Int8 berbeda dari fp32 atau pemandu kamera tanpa API/izin:** benchmark membandingkan error sudut agregat terpisah; kamera opt-in dan upload tetap berfungsi tanpa kamera.

---

### Task 1: Bilinear resize crop recognition
**Files:**
- Create/modify: `internal/image/resize.go`, `internal/image/resize_test.go`
- Modify: `internal/detection/crop.go`, `internal/detection/crop_test.go`, `internal/detection/README.md`, `docs/OCR-PIPELINE.md`

**Interfaces — Produces:** `image.ResizeBilinear(src Image, width, height int) (Image, error)`; `detection.CropResize` memakai bilinear dengan tinggi 48, lebar maksimum 1280, urutan, padding nol, normalisasi dan batas memori yang sekarang.

- [ ] **Step 1: Tulis tes gagal** untuk identitas, upscale midpoint yang diketahui, downscale, kanal RGB terpisah, clamping tepi, ukuran invalid dan output deterministik; uji crop tensor mempertahankan shape, urutan, padding, normalisasi.
- [ ] **Step 2: Jalankan tes** `go test ./internal/image ./internal/detection -run 'Bilinear|CropResize'`; harapan: gagal karena sampler bilinear/hasil bilinear belum tersedia.
- [ ] **Step 3: Implementasikan** sampler bilinear pixel-center dan edge clamp dengan validasi/alokasi yang sama seperti resize existing; ubah crop rec ke bilinear.
- [ ] **Step 4: Verifikasi** `go test ./internal/image ./internal/detection` dan `go test ./...` lulus.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check` lulus.

### Task 2: Rotasi 90/180 berbasis skor teks
**Files:**
- Create: `internal/image/rotate.go`, `internal/image/rotate_test.go`
- Modify: `internal/pipeline/run.go`, `internal/pipeline/run_test.go`, integrasi byte-image di `cmd/wasm/main.go`/bridge bila diperlukan, `docs/OCR-PIPELINE.md`

**Interfaces — Produces:** primitive `image.Rotate(src Image, degrees int) (Image, error)` untuk 90/180/270; pipeline menjalankan kandidat terbatas dan memilih berdasar skor OCR yang sudah ada (label KTP, NIK valid, field berguna), tanpa model orientasi.

- [ ] **Step 1: Tulis tes gagal** pixel mapping dan dimensi 90 CW/CCW, 180, invalid angle/format; uji kartu sintetis tegak, terbalik, portrait, tie, pembatalan dan runner gagal.
- [ ] **Step 2: Jalankan** `go test ./internal/image ./internal/pipeline -run 'Rotate|Orientation'`; pastikan tes baru gagal.
- [ ] **Step 3: Implementasikan** rotasi pure-Go dengan checked allocation; batasi kandidat memakai metadata/aspek portrait-landscape dan skor teks, tanpa mencoba semua arah tanpa batas.
- [ ] **Step 4: Verifikasi** tes terfokus dan `go test ./...` lulus; API hasil lama dan urutan warning tidak berubah selain warning additive yang disetujui.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check` lulus.

### Task 3: Deskew dari kemiringan teks
**Files:**
- Create: `internal/detection/deskew.go`, `internal/detection/deskew_test.go`
- Modify: `internal/detection/db.go` atau geometri internal, `internal/pipeline`, `docs/OCR-PIPELINE.md`

**Interfaces — Produces:** estimator median sudut terbatasi dari box teks cukup lebar dan rotasi affine bilinear dengan transformasi koordinat terdokumentasi.

- [ ] **Step 1: Tulis tes gagal** untuk garis miring sintetis, outlier, sudut mendekati nol, box vertikal/degenerate, bukti minim, dan pemetaan koordinat.
- [ ] **Step 2: Jalankan** `go test ./internal/detection ./internal/pipeline -run Deskew`; pastikan fail karena behavior belum ada.
- [ ] **Step 3: Implementasikan** estimasi robust median dan satu kali rescan maksimum; bukti lemah mempertahankan jalur asli.
- [ ] **Step 4: Verifikasi** tes fokus dan `go test ./...`; uji bahwa deskew ringan tidak diklaim menyelesaikan perspektif.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check` lulus.

### Task 4: Rotated text quads dan crop bilinear
**Files:**
- Modify: `internal/parser` geometri internal, `internal/detection/db.go`, `internal/detection/crop.go`, `internal/detection/*_test.go`, `internal/image` sampler, `internal/layout` bila perlu

**Interfaces — Produces:** geometri quad internal beserta bounds axis-aligned kompatibel; fungsi crop quad menghasilkan crop horizontal bilinear tinggi 48 dan urutan terjaga.

- [ ] **Step 1: Tulis tes gagal** urutan sudut, area, clipping, quad degenerat, sorting stabil, rotasi, serta synthetic line crop tanpa bleed tetangga.
- [ ] **Step 2: Jalankan** tes geometri/crop terfokus dan pastikan gagal untuk quad path.
- [ ] **Step 3: Implementasikan** ekstraksi polygon DB dan quad ordering, map skala probability-map ke frame sumber, dan rectifikasi crop quad ke recognizer.
- [ ] **Step 4: Verifikasi** quad detector → crop → decoder menjaga asosiasi; detector legacy tetap memakai bounds; jalankan `go test ./...` dan tes synthetic.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check` lulus.

### Task 5: Pre/postprocess sudut DocAligner lcnet100
**Files:**
- Create: `internal/alignment/corners.go`, `internal/alignment/corners_test.go`, README package
- Modify: `cmd/synthgen/` generator/tests dan `docs/OCR-PIPELINE.md`

**Interfaces — Produces:** `CornerDetector` menerima image RGB dan output tensor terverifikasi `[1,4,128,128]`; preprocessing letterbox/resize ke `[1,3,256,256]`, ekstraksi centroid heatmap, confidence/validasi quad, dan keluaran titik TL/TR/BR/BL dalam koordinat input. Inference forward disediakan adapter runner, bukan Go neural net.

- [ ] **Step 1: Tulis tes gagal** fixture fiktif heatmap dengan puncak yang diketahui untuk keempat sudut, rescaling koordinat, map output ordering, blob/centroid, kosong/NaN, banyak puncak, confidence rendah dan image aspect ratio berbeda.
- [ ] **Step 2: Jalankan** `go test ./internal/alignment -run Corner`; pastikan gagal karena package/API belum ada.
- [ ] **Step 3: Implementasikan** preprocessing, heatmap postprocess deterministik, threshold confidence yang dapat dituning hanya pada sampel 0-3, serta validasi quad; tidak menggunakan data pemilik pada CI.
- [ ] **Step 4: Verifikasi** tes package lulus pada fixture sintetis dan keluaran titik tetap dalam koordinat frame asli.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check` lulus.

### Task 6: Homografi dan warp kartu ke kanvas kanonik
**Files:**
- Create: `internal/alignment/homography.go`, `warp.go`, tests
- Modify: `internal/image` atau `internal/alignment` docs dan `docs/OCR-PIPELINE.md`

**Interfaces — Produces:** `WarpCard(src image.Image, corners [4]Point, width, height int) (image.Image, error)` dengan ukuran kanonik default 856x540 dan bilinear, validasi conditioning dan budget.

- [ ] **Step 1: Tulis tes gagal**: empat sudut tepat map ke rectangle, transform projective sintetis inverse dalam toleransi pixel, quad silang/duplikat/kolinear/out-of-bounds, homografi ill-conditioned, batas memori, bilinear edge.
- [ ] **Step 2: Jalankan** `go test ./internal/alignment -run 'Homography|WarpCard'`; pastikan fail.
- [ ] **Step 3: Implementasikan** solve homografi numerik stabil dengan conditioning check dan inverse mapping bilinear ke 856x540.
- [ ] **Step 4: Verifikasi** tes transformasi sintetis lulus, invalid quad gagal tertutup tanpa panic/alokasi berlebih; `go test ./internal/alignment`.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check` lulus.

### Task 7: Model asset, provenance, integritas, dan runner ORT
**Files:**
- Modify: `models/manifest.json` dan schema, `scripts/fetch-models.mjs`, `packages/models/` dan tests, `packages/js/src/ortRunner.ts`, worker wiring/tests, `docs/MODEL-MANAGEMENT.md`, `docs/DEPENDENCIES.md`, `docs/LICENSES.md`, `docs/OPEN-DECISIONS.md`

**Interfaces — Produces:** model entry DocAligner lcnet100 (1x3x256x256 → 1x4x128x128) dengan URL sumber yang disetujui, byte size, SHA-256 ketat dan NOTICE/license artifact; ORT `InferenceRunner` baru menjalankan forward sudut, tidak mengubah det/rec kontrak existing.

- [ ] **Step 1: Tulis tes gagal** schema/manifest, URL HTTPS yang dipin, 64-hex SHA-256, size dan input/output spec; fetch menolak hash/size mismatch, redirect tak diizinkan, missing asset; runner memeriksa shape output.
- [ ] **Step 2: Jalankan** tes manifest/fetch dan Vitest terpilih, pastikan kasus model alignment gagal sebelum implementasi.
- [ ] **Step 3: Implementasikan** asset path self-hosted pada `ktp-go-models`, strict SHA-256; catat Apache-2.0, NOTICE, provenance, status watermark dan asal data. Sertakan catatan modifikasi eksplisit jika memilih `corners.onnx` int8; jangan menambahkan kode sumber ktp-kit.
- [ ] **Step 4: Verifikasi** model bytes tidak tracked (`git status`/ignore), bad hash ditolak, ORT WASM inference memberi `[1,4,128,128]`; jalankan `make build-wasm`, `make test-ort-node`, `make test-ort-browser`.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check` lulus. **Jangan terbitkan `ktp-go-models`** sebelum pemilik sign-off risiko lisensi MIDV/provenance dan notice.

### Task 8: Ukur int8 vs fp32 dan benchmark perangkat nyata
**Files:**
- Create/modify: benchmark lokal-only model/alignment harness dan schema report di `packages/js/test/ort/` atau `scripts/`
- Modify: `Makefile`, dokumentasi model/performance, keputusan/rilis terkait

**Interfaces — Produces:** laporan lokal dengan hanya agregat: error jarak sudut/quad int8-vs-fp32 pada tuning 0-3 dan holdout 4-5; waktu inference/alignment p50/p95, cold start, memori pada HP nyata; identitas perangkat/runtime dan commit/model hash, tanpa gambar/nilai/path pribadi.

- [ ] **Step 1: Tulis tes gagal** benchmark report schema menolak individual sample data, field/text value, image path atau output berbentuk per-sample; validasi agregasi, pemisahan tuning/holdout, serta benchmark harness memastikan model hash dibedakan.
- [ ] **Step 2: Jalankan** unit tests benchmark/report dan pastikan schema belum memenuhi kontrak.
- [ ] **Step 3: Implementasikan** evaluasi int8 dan fp32 secara berpasangan pada data berizin, ambang error geometri dipra-tetapkan sebelum holdout, laporkan agregat saja; tambahkan pengukuran HP nyata dan opsi input kecil/opt-in bila latensi gagal tanpa mengganti keputusan lisensi.
- [ ] **Step 4: Verifikasi** jalankan tuning hanya sampel 0-3, lalu holdout 4-5 sekali setelah parameter dibekukan; `dummy-sample-ktp/` tetap lokal dan output hanya hitungan/statistik agregat.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check`, `make test-ort-node`, `make test-ort-browser`, WASM build; simpan hasil agregat lokal, jangan commit data pribadi.

### Task 9: Integrasi sudut, fallback, warning dan API result
**Files:**
- Modify: `cmd/wasm/main.go`, `cmd/wasm/adapter_js_wasm.go`, `internal/pipeline/run.go`, tests Go/WASM, `pkg/ktp/warning.go`, `packages/js/src/warnings.ts`, `tests/contract/warning-codes.json` bila warning code baru perlu

**Interfaces — Produces:** pipeline mencoba DocAligner → validasi confidence → warp; untuk sudut ragu/gagal menjalankan fallback klasik Go dan/atau UVDoc yang telah dilisensikan/pin, lalu selalu mencoba jalur asli dengan warning jika alignment tidak berhasil. Output `meta.verification` tetap `unverified`.

- [ ] **Step 1: Tulis tes gagal** runner error/timeout/cancel, quad confidence rendah, classic localization gagal/berhasil, UVDoc fallback berhasil/gagal, alignment sukses, dan hasil fallback original-byte path; pastikan failure alignment bukan kegagalan OCR.
- [ ] **Step 2: Jalankan** `go test ./internal/pipeline ./cmd/wasm` serta contract tests; pastikan test baru gagal.
- [ ] **Step 3: Implementasikan** orkestrasi bounded, fallback deterministik dan warning additive dengan kelas/code tersinkron Go/TS; jalur lama tetap identik bila alignment tidak tersedia/gagal.
- [ ] **Step 4: Verifikasi** hasil synthetic aligned dan fallback lulus Node/browser ORT + WASM integration, result JSON kompatibel dan verification selalu `unverified`.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check`, `make build-wasm`, `make test-ort-node`, `make test-ort-browser` lulus.

### Task 10: Pemandu kamera opsional
**Files:**
- Create: `packages/js/src/capture/` controller, types, tests
- Modify: package exports, browser tests, `packages/js/README.md`, `docs/PRIVACY.md`

**Interfaces — Produces:** controller headless opt-in, frame provider injectable, quality state (jarak/ukuran, miring, glare, blur/stabilitas), lifecycle/dispose; kamera tidak diperlukan untuk upload atau OCR image input.

- [ ] **Step 1: Tulis tes gagal** quality scoring pure, getUserMedia unsupported/denied, stream cleanup, abort/dispose, visibility, no persistence/network, upload path without camera.
- [ ] **Step 2: Jalankan** `pnpm --filter ktp-go test -- capture`; pastikan tests gagal sebelum controller.
- [ ] **Step 3: Implementasikan** controller headless yang bounded, dependency injectable dan auto-capture hanya bila stabil; gunakan corner detector bila tersedia, jika tidak laporkan kapabilitas berkurang tanpa klaim deteksi.
- [ ] **Step 4: Verifikasi** mocked browser tests, cleanup semua tracks, lalu manual supported-browser verification; dokumentasikan browser yang belum diuji.
- [ ] **Step 5: Gate** `make lint`, `make test`, `make check` lulus.

## Handoff
Implementasi mengikuti urutan task; tugas kamera bisa paralel setelah kontrak controller disepakati. Tidak ada komit/push dalam rencana ini.
