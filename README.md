<div align="center">

# 🪪 KTP OCR Engine

**Baca foto KTP langsung di browser. Tanpa server, tanpa unggah, tanpa pelacakan.**

[![Go](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white)](go.mod)
[![WASM](https://img.shields.io/badge/WebAssembly-ready-654FF0?logo=webassembly&logoColor=white)](cmd/wasm)
[![ONNX Runtime Web](https://img.shields.io/badge/ONNX%20Runtime-Web-005CED?logo=onnx&logoColor=white)](packages/js)
[![TypeScript](https://img.shields.io/badge/TypeScript-SDK-3178C6?logo=typescript&logoColor=white)](packages/js)
[![Privacy](https://img.shields.io/badge/privasi-100%25%20di%20perangkat-2EA44F)](docs/PRIVACY.md)

</div>

SDK internal yang dapat dipakai ulang untuk membaca foto KTP Indonesia
**sepenuhnya di browser pengguna**, lalu mengembalikan nilai field terstruktur
yang **belum terverifikasi** untuk mengisi formulir otomatis.

> Tidak ada backend. Tidak ada telemetri. Gambar tidak pernah dikirim.
> Tidak ada penyimpanan otomatis.

## ✨ Kenapa proyek ini

|                          |                                                                                     |
| ------------------------ | ----------------------------------------------------------------------------------- |
| 🔒 **Privasi dulu**      | Seluruh proses jalan di perangkat. Gambar tidak keluar dari browser.                |
| 🧩 **Modular**           | Inti dalam Go dikompilasi ke WASM, dibungkus SDK TypeScript dan ONNX Runtime Web.   |
| 🧾 **Hasil yang jujur**  | Tiap field membawa `value`, `raw`, `confidence`, `status` dan `warnings`.           |
| 🛡️ **Rantai pasok aman** | Model di-host sendiri dan diverifikasi SHA-256. Bobot model tidak pernah masuk Git. |
| 🧪 **Bisa diuji**        | Fixture sintetis fiktif, pengujian kontrak, dan harness paritas lokal.              |

## 🔬 Cara kerja

```text
Foto KTP
  └─► Pra-proses (Go)
        └─► Deteksi teks (PP-OCRv6 det, ONNX)
              └─► Pengenalan teks (PP-OCRv6 rec, ONNX + CTC)
                    └─► Rekonstruksi baris & kolom nilai (Go)
                          └─► Parser + validasi struktural NIK (Go)
                                └─► 14 field: value · raw · confidence · status · warnings
```

Go memiliki seluruh pipeline di balik antarmuka `Detector`, `Recognizer` dan
`TextDecoder`. Adaptor `syscall/js` di `cmd/wasm` menjembatani Go dengan worker
TypeScript yang menjalankan ONNX Runtime Web. Keputusan arsitektur ada di
[`docs/adr`](docs/adr).

## 🔐 Sikap privasi

- Gambar **tidak pernah** meninggalkan perangkat.
- Runtime **tidak melakukan permintaan keluar origin (egress)**: hanya aset
  same-origin dari `base` yang diambil (WASM, model, ORT, manifest), dan
  semua diverifikasi SHA-256 sebelum dipakai. Ada dua batas kepercayaan yang
  perlu diketahui: `wasm_exec.js` (runtime Go) dimuat dari origin sendiri
  **sebelum** cek hash bisa berjalan, dan seluruh rantai aset mengandalkan
  host yang tidak dibajak. Kompromi origin (XSS atau host dibajak) berada di
  luar jaminan ini; lihat `docs/SECURITY.md`.
- Hasil OCR **belum terverifikasi** (`meta.verification = "unverified"`).
- Validasi NIK hanya **struktural**. Ini bukan verifikasi identitas.
- Aplikasi pemanggil **wajib** membiarkan pengguna meninjau dan memperbaiki
  setiap field sebelum dikirim.

Detail ada di [`docs/PRIVACY.md`](docs/PRIVACY.md) dan
[`docs/SECURITY.md`](docs/SECURITY.md).

## 📍 Status

Fase 1 sampai 3 selesai, begitu pula spike model Fase 4. Jalur OCR penuh sudah
terhubung ujung ke ujung: pra-proses dan parser di Go, pasca-proses deteksi,
decode CTC, rekonstruksi baris, SDK TypeScript, dan ONNX Runtime Web yang
menjalankan PP-OCRv6 small di dalam worker. Ada juga contoh aplikasi React di
[`examples/react`](examples/react) dengan tab **Review** dan tab **Compare**.

**Batas kejujuran (baca ini):**

- ⚠️ **Belum ada klaim akurasi.** Akurasi pada KTP asli belum diukur dengan data
  kebenaran. Bukti saat ini berupa fixture sintetis dan perbandingan jumlah
  field terbaca terhadap pustaka lain, yang bukan ukuran akurasi.
- 🌐 Pengujian baru mencakup **Node dan HeadlessChrome**. Safari dan Firefox
  belum diuji.
- 📄 Model memakai **bobot bawaan**. Persetujuan lisensi per berkas bobot
  **masih terbuka**.
- 💾 Node bisa memakai sekitar 1,5 GB RSS saat pengujian (reservasi memori
  linear WASM, belum terbukti sebagai kebocoran).

Yang tersisa menuju produksi: hapus shim runner palsu lama, kotak teks
berputar, alamat multi-baris, perataan kartu, benchmark akurasi dengan data
yang diotorisasi, persetujuan lisensi model, validasi Safari dan Firefox, serta
ORT multi-thread. Lihat [`docs/ROADMAP.md`](docs/ROADMAP.md) dan
[`docs/OPEN-DECISIONS.md`](docs/OPEN-DECISIONS.md). Pengukuran lengkap ada di
[`docs/research/phase4-measurements.md`](docs/research/phase4-measurements.md).

## 🚀 Mulai cepat

Prasyarat: Go 1.25, Node 26 (dipin di `.nvmrc`), pnpm 10.

```sh
pnpm install          # pasang devDependencies JS
make tools            # pasang golangci-lint dan govulncheck terpin ke .bin/
make test             # go test ./... + pnpm -r test
make lint             # golangci-lint run + biome check .
make build            # build-wasm + build-native + build-js
make check            # check-pins + check-manifest + check-docs
make clean            # hapus dist/ dan coverage/
```

`make help` menampilkan semua target. `make build-wasm` menulis
`dist/wasm/ktp-core.wasm` dan menyalin `wasm_exec.js` di sampingnya.

### Jalankan pipeline OCR

Unduh dua model terverifikasi (ke pohon `models/` yang di-ignore Git), build,
lalu jalankan pipeline ORT ujung ke ujung pada fixture sintetis:

```sh
node scripts/fetch-models.mjs   # unduh + verifikasi PP-OCRv6 det/rec (hanya saat unduh)
make build                      # ktp-core.wasm + native + SDK JS
make test-ort-node              # E2E Node dengan pipeline ORT asli (fixture sintetis)
make test-ort-browser           # E2E HeadlessChrome di worker sungguhan
```

`make measure-ort` menjalankan ulang harness pengukuran dan menulis
`dist/measure/report.json` (di-ignore Git).

### Coba contoh React

```sh
make build
make example-react              # http://127.0.0.1:5180/
```

Tab **Review** menampilkan hasil per field untuk ditinjau dan dikoreksi. Tab
**Compare** membandingkan keluaran dengan [`ktp-kit`](https://www.npmjs.com/package/ktp-kit),
yang hanya menjadi devDependency contoh dan tidak pernah disalin kodenya.

### Pakai SDK di aplikasi Anda

```sh
npm install ktp-go
npx ktp-go assets               # salin aset ke public/ktp-go/
```

```ts
import { createKtpOCR } from 'ktp-go';

const ocr = await createKtpOCR(); // base /ktp-go/, integritas strict
```

Detail, opsi eksplisit 0.1.x, jalur tanpa model, dan catatan Laravel Inertia
ada di [`packages/js/README.md`](packages/js/README.md).

## 🗂️ Struktur repositori

| Path                                                                       | Fungsi                                                                                                                     |
| -------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `pkg/ktp`                                                                  | Kontrak hasil publik Go (field, status, peringatan).                                                                       |
| `internal/{image,detection,recognition,layout,parser,validation,pipeline}` | Paket logika Go: pra-proses, deteksi, pengenalan, rekonstruksi baris, parser, validasi, orkestrasi.                        |
| `cmd/wasm`                                                                 | Adaptor browser, build tag `js && wasm`. Satu-satunya pengguna `syscall/js`.                                               |
| `cmd/native`                                                               | Stub entri build native (opsional).                                                                                        |
| `cmd/synthgen`                                                             | Generator fixture tata letak KTP sintetis dan deterministik (nilai fiktif `SINTETIS`).                                     |
| `packages/js`                                                              | SDK TypeScript `ktp-go` (worker + runner ORT Web + CLI `ktp-go assets`).                                                   |
| `packages/models`                                                          | Paket model `ktp-go-models`: bobot PP-OCRv6, manifest hash, aset ORT Web (dipakai sebagai _optional dependency_ `ktp-go`). |
| `examples/react`                                                           | Aplikasi contoh React + Vite dengan tab Review dan Compare.                                                                |
| `models/`                                                                  | Hanya `manifest.json`. Berkas biner tidak pernah masuk Git.                                                                |
| `scripts/`                                                                 | Pemeriksaan rantai pasok dan dokumen.                                                                                      |
| `docs/`                                                                    | Arsitektur, keamanan, privasi, pipeline, model, panduan dev, dan ADR.                                                      |

## 📚 Dokumentasi

[`ARCHITECTURE`](docs/ARCHITECTURE.md) · [`OCR-PIPELINE`](docs/OCR-PIPELINE.md) ·
[`MODEL-MANAGEMENT`](docs/MODEL-MANAGEMENT.md) · [`DEVELOPMENT`](docs/DEVELOPMENT.md) ·
[`CONTRIBUTING`](CONTRIBUTING.md) · [`LICENSES`](docs/LICENSES.md)

## 📝 Lisensi

Kode di repositori ini berlisensi [Apache-2.0](LICENSE).

Model OCR **tidak** disertakan di repositori dan memiliki lisensi sendiri.
Bobot PP-OCRv6 yang diunduh `scripts/fetch-models.mjs` belum disetujui
lisensinya per berkas, jadi periksa [`docs/LICENSES.md`](docs/LICENSES.md) dan
[`docs/MODEL-MANAGEMENT.md`](docs/MODEL-MANAGEMENT.md) sebelum memakainya.
