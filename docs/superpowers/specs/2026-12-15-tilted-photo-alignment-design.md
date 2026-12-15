# Foto miring: pelurusan kartu (design)

Status: disetujui pemilik pada 2026-12-15; model diubah ke DocAligner (lihat revisi di bawah). Belum ada kode.

## Tujuan dan alasan

Foto KTP yang miring atau berperspektif sangat menurunkan hasil ktp-go, sedangkan ktp-kit lebih stabil
karena meluruskan kartu sebelum membaca. Pengguna memotret lewat kamera dan memilih foto dari galeri,
jadi pelurusan harus otomatis dan bekerja pada kedua jalur.

Tujuan: foto miring atau berperspektif menghasilkan field yang sama dengan foto lurus pada kartu yang sama.

Bukan tujuan: verifikasi atau penolakan identitas; klaim akurasi; mengubah kontrak hasil
(`meta.verification` tetap `unverified`).

Anti-tujuan: memakai berkas model milik ktp-kit; menyalin kode ktp-kit; model tanpa lisensi jelas;
mengirim gambar ke luar perangkat.

## Pendekatan yang dipertimbangkan

1. Rotasi, deskew dan kotak miring tanpa model baru: murah, cukup untuk miring ringan.
2. **Model sudut kartu + homografi (dipilih pemilik)**: kuat untuk miring berat dan perspektif.
3. Pemandu kamera saja: tidak membantu foto dari galeri.

Fallback tanpa model (kontur klasik di Go, perkiraan 3-5 hari) disimpan bila model tidak dapat disetujui.

## Rancangan (pilihan koordinator, bisa dikoreksi)

- Model sudut: DocAligner lcnet100 heatmap, ONNX 4,77 MB, input `[1,3,256,256]`, output `[1,4,128,128]`
  (4 heatmap sudut). Terukur di ORT-web 1.26 WASM: lulus, sekitar 61 ms di Mac, SHA-256 `f4117b78...e79594e`.
  Kode dan bobot Apache-2.0 (docsaid.org/en/licensing).
- Warp: homografi 4 titik ke bidang kanonik 856x540 di Go (`internal/alignment`), bilinear.
- Orientasi: PP-LCNet doc_ori (6,8 MB, 4 kelas, sekitar 11 ms) untuk 0/90/180/270. Bobot Apache-2.0.
- Distribusi: model masuk paket `ktp-go-models` (self-hosted, SHA-256 strict), tidak pernah masuk Git.
- Gagal aman: bila sudut tidak yakin, lanjut ke jalur sekarang tanpa pelurusan dan beri peringatan, bukan galat.
- Pemandu kamera (jarak, miring, kilau, blur) menyusul sebagai controller opsional.
- Estimasi: 5-8 hari model sudut + warp, 1-2 hari orientasi. Latensi HP nyata belum diukur.

## Yang harus pemilik putuskan

1. Bobot DocAligner dilatih dengan campuran data termasuk MIDV (lisensi persisnya belum terverifikasi):
   terima, atau wajibkan jalur data-MIT (UVDoc, 31,7 MB, sekitar 725 ms).
2. NOTICE dan atribusi Apache-2.0 di `ktp-go-models`.
3. Sumber bobot: GitHub Release resmi atau mirror HF.
4. Konfirmasi bobot tanpa watermark.
5. Izin redistribusi di `ktp-go-models` (bergabung dengan sign-off lisensi bobot yang masih terbuka).

## Diserahkan ke pembangun

Detail tensor, pasca-proses heatmap, urutan tugas, dan ambang kepercayaan sudut. Evaluasi hanya agregat
pada data berizin, dengan sampel tuning dan holdout terpisah.

## Keputusan pemilik (2026-12-15)

Setujui, dengan syarat wajib jalur data-MIT: UVDoc (bobot Apache-2.0, data Doc3D + UVDoc MIT) menjadi
model rektifikasi. DocAligner (data latih campur MIDV, lisensi belum terverifikasi) tidak dipakai.

Konsekuensi rancangan, pilihan koordinator:

- UVDoc memprediksi grid pelurusan untuk dokumen yang sudah mengisi bingkai; ia tidak mencari kartu di
  latar yang ramai. Pembangun harus memastikan lokalisasi kartu: kontur klasik di Go (Sobel/kontur/
  approxPolyDP, fallback tanpa model) untuk memotong kartu kasar, lalu UVDoc untuk merapikan. Bila lokalisasi
  gagal, jalur sekarang dipakai dengan peringatan.
- Ukuran 31,7 MB dan sekitar 725 ms @512 di Mac; latensi HP belum diukur dan menjadi syarat ukur sebelum rilis.
  Bila terlalu lambat, pembangun mengusulkan input lebih kecil atau jalan terpisah (opt-in) sebelum
  mengganti keputusan lisensi.
- doc_ori (bobot Apache-2.0, lisensi dataset belum terverifikasi) hanya dipakai bila lisensi datasetnya
  terverifikasi; bila tidak, orientasi 90/180 memakai skor teks tanpa model.
- Poin keputusan 2-5 (NOTICE, sumber bobot, tanpa watermark, izin redistribusi) tetap harus
  dipenuhi sebelum `ktp-go-models` terbit.

## Revisi keputusan pemilik (2026-12-15, lebih baru dari bagian di atas)

Pemilik memilih **DocAligner lcnet100** (kode dan bobot Apache-2.0) sebagai model sudut kartu, menggantikan UVDoc.
Bagian "Keputusan pemilik" di atas yang menyebut UVDoc sebagai model rektifikasi digantikan oleh ini.

- Sumber: DocAligner resmi (DocsaidLab) atau berkas `corners.onnx` int8 dari `@ktp-kit/models` yang berlisensi
  Apache-2.0 (kompresi bobot int8 tercatat sebagai modifikasi di THIRD_PARTY_NOTICES mereka). Distribusi ulang
  wajib menyertakan teks Apache-2.0, NOTICE, dan catatan modifikasi. Tidak ada kode ktp-kit yang disalin.
- Risiko terbuka: data latih campur MIDV (lisensi belum terverifikasi). Pemilik menerima peninjauan ulang;
  sign-off tetap diperlukan sebelum `ktp-go-models` terbit.
- Perlu diukur sebelum rilis: akurasi varian int8 vs fp32 pada data berizin (agregat saja), dan latensi di HP nyata.
- UVDoc tidak dipakai; lokalisasi kartu klasik tidak lagi menjadi syarat utama dan hanya menjadi fallback bila
  sudut tidak yakin.
- doc_ori / orientasi: tetap sesuai catatan sebelumnya (skor teks tanpa model kecuali lisensi dataset terverifikasi).
