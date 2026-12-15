<div align="center">

# 🪪 ktp-go

**Baca foto KTP Indonesia langsung di browser. Tanpa server, tanpa unggah, tanpa pelacakan.**

[![npm](https://img.shields.io/npm/v/ktp-go?logo=npm&color=CB3837)](https://www.npmjs.com/package/ktp-go)
[![license](https://img.shields.io/badge/lisensi-Apache--2.0-blue)](LICENSE)
[![WASM](https://img.shields.io/badge/Go-WebAssembly-00ADD8?logo=go&logoColor=white)](https://github.com/dawamr/ktpjs)
[![ONNX Runtime Web](https://img.shields.io/badge/ONNX%20Runtime-Web-005CED?logo=onnx&logoColor=white)](https://onnxruntime.ai)
[![TypeScript](https://img.shields.io/badge/TypeScript-types-3178C6?logo=typescript&logoColor=white)](#-pemakaian)

</div>

SDK TypeScript untuk membaca KTP **sepenuhnya di perangkat pengguna**. Inti Go
dikompilasi ke WebAssembly, inferensi OCR berjalan lewat ONNX Runtime Web di
dalam Web Worker, dan hasilnya berupa 14 field terstruktur untuk mengisi
formulir otomatis.

> ### ⚠️ Baca dulu
>
> - Hasil OCR **belum terverifikasi**. `meta.verification` selalu `"unverified"`.
>   Validasi NIK hanya **struktural**, bukan verifikasi identitas. Aplikasi
>   pemanggil wajib membiarkan pengguna meninjau dan memperbaiki setiap field.
> - **Belum ada klaim akurasi.** Akurasi pada KTP asli belum diukur dengan data
>   kebenaran.
> - **Bobot model punya lisensi terpisah yang belum disetujui.** Paket model
>   `ktp-go-models` belum diterbitkan ke npm; selama lisensi bobot belum
>   disetujui, ambil model dari repositori dengan
>   `node scripts/fetch-models.mjs`.

## ✨ Fitur

- 🔒 **Privasi dulu.** Gambar tidak pernah keluar dari browser. Tidak ada
  telemetri, tidak ada penyimpanan otomatis.
- ⚡ **Berjalan di Web Worker.** Antarmuka utama tidak terblokir.
- 🧾 **Hasil jujur.** Tiap field membawa `value`, `raw`, `confidence`, `status`
  dan `warnings`.
- 🛡️ **Integritas terjaga.** WASM dan model diverifikasi SHA-256; mode `strict`
  bawaan menolak (fail closed) saat hash tidak cocok.
- 📷 **Foto kamera langsung jalan.** Gambar besar (mis. 3024x4032, 12 MP)
  diperkecil otomatis ke sisi panjang 2048 px sebelum dikenali; orientasi EXIF
  dihormati. Batas keras terpisah (64 MP, 16384 px per sisi) tetap menolak file
  yang tidak wajar dengan `KtpUnsupportedInputError`.
- 🧩 **Bertipe penuh.** Tipe TypeScript untuk opsi dan hasil sudah disertakan.
- 📦 **Aset dari origin sendiri.** CLI `ktp-go assets` menyalin WASM, model, dan
  aset ONNX Runtime Web ke direktori publik aplikasi Anda. Tidak ada permintaan
  pihak ketiga saat runtime.

## 📦 Instalasi

```sh
npm install ktp-go
# atau: pnpm add ktp-go
```

`ktp-go` berisi `dist/` (JS dan worker ESM), `wasm/` (`ktp-core.wasm` dan
`wasm_exec.js`), dan CLI `ktp-go`. Bobot model dan aset ONNX Runtime Web ada di
paket `ktp-go-models`, dipasang sebagai _optional dependency_: `npm i ktp-go`
sudah menyertakannya. Jalur tanpa model: `npm i ktp-go --omit=optional` (lihat
[Pemakaian advance](#-pemakaian-advance)).

Selama `ktp-go-models` belum diterbitkan ke npm (kunci lisensi bobot, lihat
`docs/OPEN-DECISIONS.md` keputusan 3), instal dari repositori dengan
`node scripts/fetch-models.mjs` untuk mengambil dan memverifikasi bobot.

Salin aset ke direktori publik Anda (default `public/ktp-go`):

```sh
npx ktp-go assets
```

CLI ini idempoten: berkas yang sudah ada dan hash-nya cocok dilewati, jadi aman
dipanggil berulang (misalnya di `postinstall`). Bila paket model tidak terpasang,
CLI keluar dengan kode 1 dan pesan yang menjelaskan cara memperbaikinya.

## 🚀 Pemakaian

### Versi ringkas

Setelah `npm i ktp-go` dan `npx ktp-go assets`, tanpa konfigurasi:

```ts
import { createKtpOCR } from 'ktp-go';

const ocr = await createKtpOCR(); // base /ktp-go/, integritas strict
const result = await ocr.recognize(file); // File | Blob | ImageBitmap | canvas
console.log(result.fields.nama.value, result.fields.nik.status);

ocr.dispose();
```

Tanpa argumen, SDK memakai `base: '/ktp-go/'`, hash WASM dan model dari
manifest `ktp-go-models`, dan mode integritas `strict`. Aset dicari di
`/ktp-go/` dari origin Anda sendiri (hasil `npx ktp-go assets`).

### Versi advance

Opsi eksplisit, pembatalan, penanganan error, dan jalur tanpa model. Semua opsi
0.1.x tetap berlaku (`modelPath`, `models`, `wasmPath`, `integrity`,
`wasmIntegrity`, `signal`); panggilan tanpa opsi hanyalah tambahan baru.

```ts
import {
  createKtpOCR,
  KtpDisposedError,
  KtpIntegrityError,
  KtpModelLoadError,
  KtpOcrError,
  KtpUnsupportedInputError,
  WARNING_CODES,
} from 'ktp-go';

const initCtrl = new AbortController();

let ocr;
try {
  ocr = await createKtpOCR({
    worker: true, // satu-satunya mode yang didukung saat ini
    modelPath: '/models/',
    wasmPath: '/assets/ktp/', // lokasi ktp-core.wasm dan wasm_exec.js
    integrity: 'strict', // tolak WASM bila SHA-256 tidak cocok (fail closed)
    wasmIntegrity: { sha256: '<sha256-ktp-core-wasm>' },
    models: {
      det: { file: 'det.onnx', sha256: '<sha256-det>' },
      rec: { file: 'rec.onnx', sha256: '<sha256-rec>' },
      ortWasmPath: '/assets/ktp/ort/', // default: `${wasmPath}ort/`
      modelVersion: 'pp-ocrv6-small', // dicatat di result.meta.modelVersion
    },
    signal: initCtrl.signal, // batalkan inisialisasi
  });
} catch (err) {
  if (err instanceof KtpIntegrityError) {
    // Hash tidak cocok: jangan lanjutkan, periksa aset di server.
  } else if (err instanceof KtpModelLoadError) {
    // Berkas model/WASM gagal diambil.
  }
  throw err;
}

// Tiap pemanggilan bisa dibatalkan sendiri.
const runCtrl = new AbortController();
setTimeout(() => runCtrl.abort(), 15_000);

try {
  const result = await ocr.recognize(canvasOrBitmap, { signal: runCtrl.signal });

  // Status pemrosesan, bukan status identitas.
  console.log(result.meta.status, `${result.meta.durationMs} ms`);

  for (const [name, field] of Object.entries(result.fields)) {
    if (field.status !== 'ok') {
      console.warn(name, field.status, field.raw); // minta pengguna mengoreksi
    }
  }

  // Peringatan tingkat dokumen dan per field memakai kode yang stabil.
  const nikIssues = result.fields.nik.warnings.map((w) => w.code);
  const known = new Set<string>(WARNING_CODES);
  console.log(nikIssues.filter((c) => known.has(c)));
} catch (err) {
  if (err instanceof KtpUnsupportedInputError) {
    // Format masukan tidak didukung.
  } else if (err instanceof KtpDisposedError) {
    // recognize() dipanggil setelah dispose().
  } else if (err instanceof KtpOcrError) {
    console.error(err.code, err.message); // semua error SDK punya `code`
  } else {
    throw err;
  }
} finally {
  ocr.dispose();
}
```

Catatan: hasil selalu `unverified`. Tampilkan setiap field kepada pengguna untuk
ditinjau sebelum dikirim.

#### Opsi `base` dan `integrity` di jalur tanpa konfigurasi

`base` hanya berlaku saat `models`/`modelPath` tidak diberikan (misalnya untuk
CDN atau subfolder sendiri); menggabungkan `base` dengan `models`/`modelPath`
ditolak dengan `KtpInitError`. `integrity` menerima `'strict'` (bawaan) atau
`'off'`. Contoh dengan CDN sendiri:

```ts
const ocr = await createKtpOCR({ base: 'https://cdn.contoh.id/ktp-go/' });
```

#### Jalur tanpa model (`--omit=optional`)

Tanpa `ktp-go-models`, sediakan model sendiri lewat opsi eksplisit:

```sh
npm i ktp-go --omit=optional
```

```ts
const ocr = await createKtpOCR({
  modelPath: '/models/',
  models: {
    det: { file: 'det.onnx', sha256: '<sha256-det>' },
    rec: { file: 'rec.onnx', sha256: '<sha256-rec>' },
  },
});
```

Bila `ktp-go-models` tidak terpasang dan `models`/`modelPath` tidak diberikan,
`createKtpOCR()` menolak dengan `KtpModelLoadError` yang menyebut kedua cara
memperbaiki: pasang paket model (`npm i ktp-go`) atau berikan `models`/`modelPath`
eksplisit.

#### Galat pemuatan aset

Permintaan aset yang mengembalikan 404, status non-OK, atau isi HTML (misalnya
fallback SPA karena `base` salah) menghasilkan `KtpModelLoadError` /
`KtpInitError` yang menyebut URL yang diminta, statusnya, dan saran:
`run \`npx ktp-go assets\` to copy assets into your public directory and check
the \`base\` option (default \`/ktp-go/\`)`.

## 🗂️ Field hasil

`nik` · `nama` · `tempatLahir` · `tanggalLahir` · `jenisKelamin` · `alamat` ·
`rtRw` · `kelurahan` · `kecamatan` · `agama` · `statusPerkawinan` ·
`pekerjaan` · `kewarganegaraan` · `berlakuHingga`

Setiap field berbentuk:

| Properti     | Arti                                                             |
| ------------ | ---------------------------------------------------------------- |
| `value`      | Nilai ternormalisasi. `null` kecuali status `ok` atau `invalid`. |
| `raw`        | Teks hasil pengenalan, tidak diubah.                             |
| `confidence` | Skor 0 sampai 1, atau `null`.                                    |
| `status`     | `ok`, `missing`, `unreadable` atau `invalid`.                    |
| `warnings`   | Temuan per field. Peringatan tidak pernah mengubah `value`.      |

`status` adalah status pemrosesan, bukan status identitas. `invalid` berarti
validasi struktural gagal dan teks mentah tetap disimpan.

## 🧰 Yang harus Anda sediakan

SDK **tidak** memuat aset pihak ketiga saat runtime. Sajikan dari origin
sendiri. Dengan jalur bawaan, `npx ktp-go assets` menyiapkan semuanya di
`public/ktp-go/`:

```
public/ktp-go/
├── ktp-core.wasm
├── wasm_exec.js
├── detection/PP-OCRv6_det_small.onnx
├── recognition/PP-OCRv6_rec_small.onnx
├── ort/ort-wasm-simd-threaded.jsep.mjs
├── ort/ort-wasm-simd-threaded.jsep.wasm
└── manifest.json
```

Path harus same-origin atau ramah CORS. Worker dimuat sebagai module worker
dari `dist/worker.js`.

## 🏗️ Laravel Inertia

Aplikasi Laravel + Inertia + Vite memakai jalur bawaan. Tiga langkah:

1. **Abaikan aset yang dihasilkan** di `.gitignore`:

   ```
   public/ktp-go/
   ```

2. **Salin aset otomatis** dengan skrip `postinstall` (atau `predev`) di
   `package.json`:

   ```json
   {
     "scripts": {
       "postinstall": "ktp-go assets"
     }
   }
   ```

   CLI idempoten, jadi tiap `composer install && npm install` memastikan aset
   di `public/ktp-go/` mutakhir tanpa menyalin ulang berkas yang cocok.

3. **Cache header Nginx** untuk `/ktp-go/` (berkas diverifikasi hash, jadi
   aman di-cache lama):

   ```nginx
   location /ktp-go/ {
       add_header Cache-Control "public, max-age=31536000, immutable";
   }
   ```

**CSP bila memakai CDN sendiri lewat `base`:** tambahkan origin CDN ke
`connect-src` (fetch WASM/model/ORT) dan `script-src` (`wasm_exec.js` dan
modul ORT `.mjs` yang dimuat worker), plus `'wasm-unsafe-eval'` untuk kompilasi
WASM. Contoh:

```
script-src 'self' https://cdn.contoh.id 'wasm-unsafe-eval';
connect-src 'self' https://cdn.contoh.id;
worker-src 'self';
```

Perhatikan: `fetch` aset memakai `redirect: 'error'`, jadi CDN tidak boleh
mengalihkan permintaan. Aplikasi di subfolder memakai `base` absolut yang
sesuai (misalnya `/subfolder/ktp-go/`); tidak ada deteksi otomatis.

## 🔄 Kompatibilitas 0.1.x

Kode yang sudah memakai opsi eksplisit (`modelPath`, `models`, `wasmPath`,
`integrity`, `wasmIntegrity`, `signal`) berperilaku identik di versi ini;
hanya panggilan tanpa opsi yang baru. Tidak ada perubahan yang memutus.

## 🛡️ Keamanan dan integritas

- `ktp-core.wasm` diambil dengan `fetch(..., { redirect: 'error' })`, sehingga
  host yang dikompromikan tidak bisa mengalihkan permintaan ke origin lain.
- Verifikasi memakai SHA-256 WebCrypto. Mode `strict` menolak (fail closed)
  saat hash tidak cocok. Tanpa hash tercatat, `strict` adalah error init, bukan
  lolos diam-diam; `off` mematikan pemeriksaan.
- Cakupan integritas: `ktp-core.wasm` dan kedua model ONNX. `wasm_exec.js`
  dieksekusi sebelum pemeriksaan dan berada di luar cakupan, jadi sajikan dari
  origin tepercaya.
- Paket ini **tidak** menyimpan gambar atau hasil: tidak ada IndexedDB,
  localStorage atau Cache API. Hanya HTTP cache standar untuk aset.

## 🔐 Privasi

Gambar diproses di perangkat dan tidak pernah dikirim. Detailnya ada di
[`docs/PRIVACY.md`](https://github.com/dawamr/ktpjs/blob/main/docs/PRIVACY.md)
dan [`docs/SECURITY.md`](https://github.com/dawamr/ktpjs/blob/main/docs/SECURITY.md).

## 📄 Lisensi

- Kode SDK: [Apache-2.0](LICENSE).
- Bobot OCR (PP-OCRv6) ada di paket `ktp-go-models` dengan lisensi per berkas
  yang **belum disetujui**; paket itu tidak diterbitkan sampai lisensinya
  disetujui pemilik. Periksa dokumentasi model di repositori sebelum memakai
  atau mendistribusikannya.

## 🔗 Tautan

- Repositori: https://github.com/dawamr/ktpjs
- Paket model: [`packages/models`](https://github.com/dawamr/ktpjs/tree/main/packages/models)
- Laporkan masalah: https://github.com/dawamr/ktpjs/issues
