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
> - **Bobot model tidak dibundel.** Anda men-host sendiri modelnya. Lisensi per
>   berkas bobot **terpisah dan belum disetujui**.

## ✨ Fitur

- 🔒 **Privasi dulu.** Gambar tidak pernah keluar dari browser. Tidak ada
  telemetri, tidak ada penyimpanan otomatis.
- ⚡ **Berjalan di Web Worker.** Antarmuka utama tidak terblokir.
- 🧾 **Hasil jujur.** Tiap field membawa `value`, `raw`, `confidence`, `status`
  dan `warnings`.
- 🛡️ **Integritas terjaga.** WASM dan model bisa diverifikasi SHA-256, dengan
  mode fail closed.
- 🧩 **Bertipe penuh.** Tipe TypeScript untuk opsi dan hasil sudah disertakan.

## 📦 Instalasi

```sh
pnpm add ktp-go
# atau: npm install ktp-go
```

Paket berisi `dist/` (JS dan worker ESM) serta `wasm/` (`ktp-core.wasm` dan
`wasm_exec.js`).

## 🚀 Pemakaian

### Versi ringkas

Opsi minimum: lokasi model dan hash-nya. Sisanya memakai default (`wasmPath`
`/wasm/`, mode integritas `off`).

```ts
import { createKtpOCR } from 'ktp-go';

const ocr = await createKtpOCR({
  modelPath: '/models/',
  models: {
    det: { file: 'det.onnx', sha256: '<sha256-det>' },
    rec: { file: 'rec.onnx', sha256: '<sha256-rec>' },
  },
});

const result = await ocr.recognize(file); // File | Blob | ImageBitmap | canvas
console.log(result.fields.nama.value, result.fields.nik.status);

ocr.dispose();
```

> Tanpa opsi `models`, SDK memakai runner tiruan lama (hanya gema sintetis,
> tanpa model dan tanpa OCR sungguhan). Selalu isi `models` untuk OCR nyata.

### Versi advance

Integritas ketat, pembatalan, penanganan error, dan pembacaan peringatan.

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
sendiri:

1. **WASM.** Salin dari paket ke direktori publik:

   ```sh
   cp node_modules/ktp-go/wasm/* public/wasm/
   ```

2. **Bobot model (ONNX)** di bawah `modelPath`, dengan struktur
   `detection/<file>` dan `recognition/<file>`.
3. **Aset ONNX Runtime Web** (opsional) di `${wasmPath}ort/`, atau atur
   `models.ortWasmPath`.
4. **Manifest SHA-256** model, misalnya `models/manifest.json` dari repositori,
   agar integritas bisa diverifikasi.

Path harus same-origin atau ramah CORS. Worker dimuat sebagai module worker
dari `dist/worker.js`.

## 🛡️ Keamanan dan integritas

- `ktp-core.wasm` diambil dengan `fetch(..., { redirect: 'error' })`, sehingga
  host yang dikompromikan tidak bisa mengalihkan permintaan ke origin lain.
- Verifikasi memakai SHA-256 WebCrypto. Mode `strict` menolak (fail closed)
  saat hash tidak cocok. Tanpa `wasmIntegrity.sha256`, mode default `off`, dan
  `strict` tanpa hash adalah error init, bukan lolos diam-diam.
- Cakupan integritas hanya `ktp-core.wasm`. `wasm_exec.js` dieksekusi sebelum
  pemeriksaan dan berada di luar cakupan, jadi sajikan dari origin tepercaya.
- Paket ini **tidak** menyimpan gambar atau hasil: tidak ada IndexedDB,
  localStorage atau Cache API. Hanya HTTP cache standar untuk aset.

## 🔐 Privasi

Gambar diproses di perangkat dan tidak pernah dikirim. Detailnya ada di
[`docs/PRIVACY.md`](https://github.com/dawamr/ktpjs/blob/main/docs/PRIVACY.md)
dan [`docs/SECURITY.md`](https://github.com/dawamr/ktpjs/blob/main/docs/SECURITY.md).

## 📄 Lisensi

- Kode SDK: [Apache-2.0](LICENSE).
- Bobot OCR (PP-OCRv6 dan sejenisnya) **tidak** ada di paket ini dan memiliki
  lisensi sendiri yang belum disetujui. Periksa dokumentasi model di
  repositori sebelum memakai atau mendistribusikannya.

## 🔗 Tautan

- Repositori: https://github.com/dawamr/ktpjs
- Laporkan masalah: https://github.com/dawamr/ktpjs/issues
