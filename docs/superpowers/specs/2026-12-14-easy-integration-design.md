# Integrasi ktp-go yang mudah: model bawaan, tanpa modelPath

Status: draf menunggu persetujuan. Tanggal: 2026-12-14.

## Maksud dan alasan

Kode integrasi saat ini terlalu teknis: pengembang harus tahu `modelPath`,
nama berkas ONNX dan hash SHA-256. Tujuannya, pengembang cukup menulis:

```ts
import { createKtpOCR } from 'ktp-go';
const ocr = await createKtpOCR(); // nol konfigurasi
const result = await ocr.recognize(file);
```

Pengguna utama adalah tim yang memasang SDK di aplikasi web (contoh yang
dibahas: Laravel Inertia dengan Vite). Kebutuhan tambahan: build tidak
melambat, dan ada jalur pemasangan tanpa model atau dengan model eksplisit.

## Tujuan, bukan tujuan, anti-tujuan

Tujuan:
- `createKtpOCR()` tanpa opsi bekerja setelah dua langkah: `npm i ktp-go`
  dan `npx ktp-go assets`.
- Nama model asli, nama berkas dan hash tidak muncul di kode integrasi.
- Build aplikasi tidak bertambah lambat (aset tidak diproses bundler).
- Jalur "tanpa model" dan "model eksplisit" tetap tersedia.

Bukan tujuan:
- Tingkat model (`flash`, `default`, `high`): hanya ada satu model, jadi
  tidak ada opsi `model`.
- Memuat aset dari bundler otomatis (`import.meta.url`), plugin Vite atau
  paket Laravel: ditunda, mungkin sebagai tambahan nanti.
- CDN publik sebagai bawaan.

Anti-tujuan (dianggap gagal walau secara teknis jalan):
- Browser pengguna menghubungi pihak ketiga secara bawaan.
- SHA-256 model atau WASM tidak diperiksa.
- Mempublikasikan bobot model sebelum lisensinya disetujui pemilik.

## Kendala

- Lisensi bobot PP-OCRv6 belum disetujui (keputusan #3 di
  `docs/OPEN-DECISIONS.md`): paket model tidak boleh diterbitkan sebelum itu.
- Hasil tetap `unverified`; tidak ada klaim akurasi.
- Prinsip yang ada: tanpa telemetri, tanpa penyimpanan otomatis, `redirect:
  'error'`, SHA-256 ketat, model tidak masuk Git.
- `ktp-go@0.1.x` sudah terbit di npm dengan API eksplisit.

## Pendekatan yang dipertimbangkan

Cara aset sampai ke pengguna:
- **CLI menyalin ke origin sendiri + `base` bawaan (dipilih).** Build nol
  beban, privasi dan CSP aman, cocok untuk Laravel (`public/`). Kekurangan:
  satu langkah manual.
- Plugin Vite atau paket Laravel yang menyalin otomatis: ditunda.
- CDN milik sendiri: tetap didukung lewat opsi `base`, bukan bawaan.
- CDN publik sebagai bawaan: ditolak (privasi, CSP, ketersediaan, batas
  ukuran, lisensi bobot).
- Ditolak: unduh saat `postinstall`, inline base64, cache IndexedDB bawaan.

Pembagian paket:
- **Tiga paket (dipilih):** `ktp-go-core`, `ktp-go-model-default`, `ktp-go`.
- Dua paket ala `ktp-kit` dan satu paket berisi semuanya: ditolak.

## Desain

### Paket

| Paket | Isi | Ukuran kira-kira |
| --- | --- | --- |
| `ktp-go-core` | Kode SDK, worker, `ktp-core.wasm`, `wasm_exec.js`. Tanpa model. API eksplisit (`modelPath`, `models`) seperti `ktp-go@0.1.x`. | beberapa MB |
| `ktp-go-model-default` | Bobot det dan rec, daftar hash (manifest), aset ONNX Runtime Web. Mengekspor manifest dan lokasi berkas. | 45-60 MB |
| `ktp-go` | Paket tipis: bergantung pada kedua paket di atas, mengekspor `createKtpOCR` yang bernilai bawaan, dan menyediakan CLI `ktp-go`. | kecil |

Pemasangan: `npm i ktp-go` (mudah), `npm i ktp-go-core` (tanpa model, pemakai
menyajikan model sendiri), atau `ktp-go-core` ditambah model buatan sendiri
(eksplisit).

### API

```ts
// ktp-go
createKtpOCR(options?: { base?: string; signal?: AbortSignal; integrity?: 'strict' | 'off' }): Promise<KtpOcr>
```

- `base` bawaan `/ktp-go/`. Semua aset (WASM, model, ORT) dicari di bawahnya.
- Hash model dan WASM ditanam dari manifest `ktp-go-model-default`; mode
  integritas bawaan `strict`.
- `ktp-go-core` mempertahankan `createKtpOCR` eksplisit yang sudah ada.

### CLI

`npx ktp-go assets [dir]` (bawaan `public/ktp-go`):
- menyalin WASM, model, dan aset ORT dari paket yang terpasang;
- idempoten: dilewati bila berkas sudah ada dan hash cocok;
- keluar dengan kode non-nol dan pesan jelas bila paket model tidak terpasang.

### Kesalahan yang jelas

Bila permintaan aset mengembalikan HTML atau 404, galat menyebut URL dan
menyarankan `npx ktp-go assets` serta memeriksa `base` (seperti `ktp-kit`).

### Dokumentasi

README `ktp-go` menampilkan: pemasangan, `npx ktp-go assets`, pemakaian
ringkas, lalu bagian "Laravel Inertia": `.gitignore` untuk `public/ktp-go/`,
menaruh `assets` di skrip `postinstall`, header cache untuk Nginx, dan catatan
CSP bila memakai CDN sendiri lewat `base`.

### Migrasi dan rilis

- `ktp-go@0.2.0` menjadi paket tipis. Ini perubahan yang memutus untuk
  pemakai 0.1.x (API eksplisit pindah ke `ktp-go-core`); dicatat di README
  dan catatan rilis.
- Monorepo: `packages/js` menjadi `packages/core`; tambah
  `packages/model-default` dan `packages/ktp-go`. Contoh React dan Compare
  dipindah ke API baru.
- Alur rilis: tag memicu publish ketiga paket dengan versi serempak.
  Publish `ktp-go-model-default` (dan `ktp-go`, yang bergantung padanya)
  dikunci sampai lisensi disetujui; sementara itu hanya `ktp-go-core` yang
  terbit.
- Bobot model diambil saat `prepack` paket model lewat
  `scripts/fetch-models.mjs` (verifikasi hash), tidak pernah masuk Git.

## Diputuskan Anda

- CLI menyalin ke origin sendiri, `base` bawaan `/ktp-go/`.
- Tiga paket: `ktp-go-core`, `ktp-go-model-default`, `ktp-go`.
- Tanpa opsi tingkat model; satu model adalah bawaan.

## Keputusan saya (mohon dikoreksi)

- Aset ORT ikut di `ktp-go-model-default`, bukan di core (core tetap kecil).
- Versi tiga paket serempak, dan tag tunggal memicu semuanya.
- `ktp-go@0.2.0` memutus API 0.1.x, wajar untuk versi 0.x.
- Mode integritas bawaan `strict` di paket tipis.
- Varian aset ORT (SIMD, satu thread) mengikuti yang dipakai sekarang; threaded ORT tetap di luar cakupan.
- Sebelum merancang rilis paket model, verifikasi lewat `npm publish --dry-run` bahwa ukuran tarball (sekitar 45-60 MB) diterima registry npm; bila tidak, pecah aset ORT ke paket sendiri.
- Aplikasi yang tidak berada di akar domain (subfolder) memakai `base` absolut yang sesuai; tidak ada deteksi otomatis.

## Diserahkan kepada pembangun

Struktur internal CLI, format manifest ekspor, nama berkas aset di
`public/ktp-go/`, rincian skrip build dan salin, serta urutan migrasi contoh.
