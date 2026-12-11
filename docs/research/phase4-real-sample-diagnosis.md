# Phase 4: Diagnosis OCR SDK pada Foto KTP Asli

Tanggal: 2026-12-11. Diagnosa only: tidak ada perubahan source, tidak ada commit.

## ✅ Ringkasan

SDK kita (pipeline Go: DBDetector → CropResize → rec ONNX → CTC → `parser.ParseLines`)
hanya menghasilkan **1-2 dari 14 field** pada 6 foto KTP asli (dummy-sample-ktp/).
ktp-kit 0.4.2 (pembanding, model berbeda) menghasilkan 11-14 dari 14 field pada foto yang sama.

**Bukti eksperimen menunjukkan root cause utama bukan model atau deteksi, melainkan
arsitektur pipeline: tidak ada rekonstruksi baris (row merging) dan parser menuntut
format "LABEL: value" dalam satu box teks.**

Perbaikan row-merge minimal (eksperimen, di luar produk) menaikkan hasil menjadi
8-14 dari 14 field.

## 🧪 Metode

Dua driver throwaway di `dist/diag/` (dihapus setelah laporan; tidak pernah di-commit):

1. `dist/diag/diaggo/main.go` (Go, di dalam module): menjalankan stage produksi asli
   (`internal/detection`, `internal/recognition`, `internal/parser`), dengan forward
   pass dipotong ke file tensor (`det-input`, `prob`, `rec-input`, `logits`).
2. `dist/diag/run.mjs` (Node): menjalankan ONNX via onnxruntime-web
   (`ort-runner.mjs` yang sama dengan test wasm-integration) di antara stage Go,
   lalu memanggil wasm produksi penuh (`dist/wasm/ktp-core.wasm`) end to end.
3. `dist/diag/run-ktpkit.mjs`: ktp-kit 0.4.2 (devDependency `examples/react`) pada
   foto yang sama, `debug: true`, hasil diserialisasi.
4. `dist/diag/merge-rows.mjs`: eksperimen bukti (lihat bawah).

Foto asli hanya dibaca lokal; tidak ada yang disalin keluar repo, di-commit, atau
masuk dokumen. Angka, geometri, dan field hilang boleh dilaporkan.

## ✅ Hasil pengukuran (6 sampel)

Baseline pipeline kita (wasm produksi, end to end), field `ok`:

| Sampel | Box det | Line OCR | Field ok / 14 |
| ------ | ------- | -------- | ------------- |
| 1      | 30      | 30       | 2             |
| 2      | 27      | 27       | 2             |
| 3      | 25      | 25       | 1             |
| 4      | 29      | 29       | 2             |
| 5      | 30      | 30       | 2             |
| 6      | 31      | 31       | 2             |

Field yang lolos hampir selalu `kewarganegaraan` dan `statusPerkawinan` — karena
pada kartu tersebut label+nilai kebetulan berada dalam **satu** box det
("Kewarganegaraan:WNI", "Status Perkawinan : KAWIN"). Ini persis konsisten dengan
hipotesis parser.

ktp-kit 0.4.2 pada foto yang sama: 14, 14, 11, 13, 12, 14 dari 14 field.
`nik_valid=false` pada sampel 2, 3, 4 — jadi kualitas model ktp-kit juga tidak sempurna.

## ⚠️ Root cause, urut kepentingan

### 1. (Kritis, pipeline) Tidak ada rekonstruksi baris: label dan nilai terpisah box

Detektor DB memotong tiap potongan teks jadi box terpisah: "Nama" dan ":<NAMA>"
adalah dua box berbeda (koordinat sampel 1: label di x≈35, nilai di x≈189, y sama).
`parser.ParseLines` menuntut "LABEL: value" satu baris (lihat `internal/parser/parse.go`,
`splitLabelValue`). Box nilai saja (":<NAMA>") dan box label saja ("Nama") keduanya
ditolak. Hasil: mayoritas field hilang padahal teks OCR-nya benar (conf > 0.96 hampir semua).

**Bukti (eksperimen merge-rows)**: gabungkan box per baris dengan toleransi
y (0.55 × median tinggi box, mirip heuristik ktp-kit), susun teks "label: value"
per baris, jalankan ulang `parser.ParseLines` asli (tidak diubah):

| Sampel | Baseline | Setelah row-merge |
| ------ | -------- | ----------------- |
| 1      | 2/14     | 14/14             |
| 2      | 2/14     | 11/14             |
| 3      | 1/14     | 11/14             |
| 4      | 2/14     | 11/14             |
| 5      | 2/14     | 10/14             |
| 6      | 2/14     | 14/14             |

Ini satu perubahan luar-pipeline (eksperimen) saja, parser Go tidak disentuh.

### 2. (Tinggi, pipeline) Tidak ada pemisahan kolom label/nilai berbasis x

Row-merge sederhana menggabungkan semua potongan satu baris, sehingga nilai dari
kolom sebelah ikut terbawa: `jenisKelamin: "LAKILAKI Gol.Darah"`,
`pekerjaan: "GURU <KOTA_TERBIT>"`. ktp-kit memisah label/value di kolom x ≈ 0.237 × lebar
kartu + heuristik titik dua. Perlu logika kolom sebelum menyusun "label: value".

### 3. (Sedang) Tidak ada backfill/validasi silang

ktp-kit mengisi NIK dari cek digit, dan wilayah dari kode provinsi/kabupaten/kecamatan.
Kita tidak punya backfill; sampel 4 NIK terbaca parsial (<NIK-parsial>) dan sampel 3 NIK
hilang, tanpa mekanisme pemulihan.

### 4. (Sedang, model) Model rec berbeda dari ktp-kit

Model kita (PP-OCRv6 rec small) vs fine-tuned ktp-kit. Perbedaan kualitas teks ada,
tapi kecil: line kita confidence tinggi dan benar untuk hampir semua box.
Bukti bahwa model bukan penyebab utama: hasil OCR kita sudah cukup untuk 14/14
pada sampel 1 dan 6 hanya dengan menggabungkan baris.

### 5. (Kecil) Multi-line alamat

Baris lanjutan alamat diabaikan parser (by design). Tercakup sebagian oleh row-merge;
perlu penggabungan baris lanjutan ke alamat.

### BUKAN root cause: card alignment

Eksperimen: kartu yang sudah di-warp ktp-kit ke 856x540 ( aligned) dimasukkan ke
pipeline kita → tetap 2/14 ok (identik dengan foto mentah). Alignment/rotasi bukan
penyebab kegagalan pada sampel ini.

## 🧪 Yang belum diuji

- Perbaikan row-merge di atas belum diimplementasikan di source (sesuai batasan diagnosa).
- Pemisahan kolom x belum dieksperimen terpisah (baru terlihat efeknya dari nilai gabungan).
- Pengaruh `MaxRecWidth=1280` / resize nearest pada CropResize belum diukur terpisah
  (tidak ada indikasi masalah dari conf tinggi).
- Charset/space: line seperti "Kewarganegaraan:WNI" terbaca tanpa spasi — belum diuji
  apakah charset tanpa spasi mempengaruhi.

## ⚠️ Rencana perbaikan (urutan)

1. Row reconstruction di pipeline (sebelum parser): kelompokkan box berdasarkan
   overlap-y, urutkan per x, pisah label vs nilai berdasarkan kolom x dan titik dua.
2. Parser: terima baris hasil rekonstruksi (label+nilai terpisah), bukan hanya
   "LABEL: value" satu string.
3. Backfill NIK + validasi digit, snap wilayah (opsional, menyusul).
4. Evaluasi ulang dengan fixture sintetis + sampel asli (angka, bukan gambar).

## ✅ Artefak

- Laporan mentah (tanpa gambar): `dist/diag/diag-report.json`,
  `dist/diag/ktpkit-report.json`, `dist/diag/rows-merge-report.json`,
  `dist/diag/diag-aligned-report.json` — semuanya dihapus setelah laporan ini
  (direktori `dist/diag/` gitignored dan dibuang).
