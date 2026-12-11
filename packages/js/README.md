# ktp-go

SDK TypeScript untuk membaca foto KTP Indonesia **sepenuhnya di browser**:
inti Go dikompilasi ke WebAssembly, inferensi OCR berjalan lewat ONNX Runtime
Web di dalam Web Worker. Tidak ada backend, tidak ada unggahan gambar, tidak
ada telemetri.

> **Penting (baca dulu).**
> - Hasil OCR **belum terverifikasi**. `meta.verification` selalu
>   `"unverified"`. Validasi NIK hanya **struktural**, bukan verifikasi
>   identitas. Aplikasi pemanggil wajib membiarkan pengguna meninjau dan
>   memperbaiki setiap field.
> - **Tidak ada klaim akurasi.** Akurasi pada KTP asli belum diukur dengan
>   data kebenaran.
> - **Bobot model tidak dibundel** di paket ini. Model di-host sendiri oleh
>   pemakai. Lisensi per berkas bobot model **terpisah dan belum disetujui**.
> - Kode SDK berlisensi Apache-2.0 (lihat `LICENSE` di paket).

## Instalasi

```sh
pnpm add ktp-go
# atau: npm install ktp-go
```

Paket mengirim: `dist/` (JS + worker ESM) dan `wasm/` (`ktp-core.wasm` +
`wasm_exec.js`).

## Yang harus disediakan sendiri

SDK **tidak** memuat aset dari pihak ketiga saat runtime. Kamu harus
menyajikan dari origin sendiri:

1. **WASM** (`ktp-core.wasm` dan `wasm_exec.js`) dari paket, disalin ke
   direktori publik, misalnya `/wasm/`:

   ```sh
   cp node_modules/ktp-go/wasm/* public/wasm/
   ```
2. **Bobot model** (ONNX) di bawah `modelPath`, dengan struktur
   `detection/<file>` dan `recognition/<file>`.
3. **Aset ONNX Runtime Web** (opsional) di `${wasmPath}ort/`, atau atur
   `models.ortWasmPath`.
4. **Manifest SHA-256** model, misalnya `models/manifest.json` dari repositori,
   agar integritas bisa diverifikasi.

`wasmPath` default `/wasm/`. Pakai path CDN/origin sendiri bila berbeda; path
harus same-origin atau CORS-friendly, dan worker dimuat sebagai module worker
dari `dist/worker.js`.

## Pemakaian

```ts
import { createKtpOCR } from 'ktp-go';

const ocr = await createKtpOCR({
  // Wajib: base path model yang kamu host sendiri.
  modelPath: '/models/',
  // Default '/wasm/'.
  wasmPath: '/wasm/',
  models: {
    det: { file: 'det.onnx', sha256: '<sha256-det>' },
    rec: { file: 'rec.onnx', sha256: '<sha256-rec>' },
  },
  // Opsional: verifikasi SHA-256 ktp-core.wasm (WebCrypto).
  wasmIntegrity: { sha256: '<sha256-ktp-core-wasm>' },
});

const result = await ocr.recognize(file);
// result.meta.verification === 'unverified'
ocr.dispose();
```

## Keamanan dan integritas

- `ktp-core.wasm` diambil dengan `fetch(..., { redirect: 'error' })`, sehingga
  host yang dikompromikan tidak bisa mengalihkan permintaan ke origin lain.
- Integritas memakai SHA-256 WebCrypto. Mode `strict` menolak (fail closed)
  saat hash tidak cocok; tanpa `wasmIntegrity.sha256`, mode default `off`.
  Mode `strict` tanpa hash adalah error init, bukan lolos diam-diam.
- Cakupan integritas hanya `ktp-core.wasm`. `wasm_exec.js` dieksekusi sebelum
  pemeriksaan dan berada di luar cakupan tersebut, jadi sajikan aset dari
  origin tepercaya.
- Paket ini **tidak** menyimpan gambar atau hasil: tidak ada IndexedDB,
  localStorage, atau Cache API. Hanya HTTP cache standar untuk aset.

## Privasi

Gambar diproses di perangkat dan tidak pernah dikirim. SDK tidak menulis
gambar ke penyimpanan apa pun. Detail ada di dokumentasi repositori
(`docs/PRIVACY.md`, `docs/SECURITY.md`).

## Lisensi model

Bobot OCR (PP-OCRv6 dan sejenisnya) **tidak** termasuk dalam paket. Lisensi
per berkas bobot belum disetujui; periksa dokumentasi model di repositori
sebelum memakai atau mendistribusikannya.

## Repository

- Sumber: https://github.com/dawamr/ktpjs
- Paket: `packages/js`
