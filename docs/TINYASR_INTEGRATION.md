# Integrasi TinyASR di TinyType

Dokumen ini merangkum hasil pemeriksaan langsung terhadap TinyASR upstream dan
implementasi nyata yang dipakai TinyType. Tidak ada API yang dikarang: semua
simbol C yang dipanggil berasal dari `include/tinyasr.h` resmi.

## Sumber resmi yang diperiksa

| Sumber | Lokasi | Revisi yang diperiksa |
|---|---|---|
| Model card & bobot | <https://huggingface.co/TelegramMessenger/TinyASR> | HF commit `688bb321efd4609a4ff1378647faba0a6ce4e48e` |
| Daftar model | <https://huggingface.co/TelegramMessenger/TinyASR/resolve/main/models.json> | versi `10` |
| Panduan integrasi | <https://huggingface.co/TelegramMessenger/TinyASR/blob/main/INTEGRATION.md> | HF commit di atas |
| Repositori runtime | <https://github.com/dkaraush/tinyasr> | `82df8aaa266baacd80f54f80459028dd24e55b31` |
| Header C API | <https://github.com/dkaraush/tinyasr/blob/main/include/tinyasr.h> | `include/tinyasr.h` |
| Build library | <https://github.com/dkaraush/tinyasr/blob/main/Cargo.toml> | `crate-type = ["rlib", "staticlib"]`, fitur `c-api` |
| Lisensi | <https://github.com/dkaraush/tinyasr/blob/main/LICENSE> | Apache License 2.0 |

Komputer verifikasi: AMD Ryzen 5 5500 (6 core / 12 thread), 15,8 GB RAM,
Windows 11 Pro 64-bit (10.0.26200), Go 1.26.4, Rust 1.99.0, gcc MinGW-w64
UCRT 16.2.0, Wails CLI v2.16.0.

## 13 pertanyaan wajib

### 1. File model yang tersedia dan ukuran unduhan

Model resmi diambil dari `models.json` (semua historis `version: 10`). Untuk
TinyType dengan bahasa utama Indonesia, file yang dibutuhkan:

| File | Fungsi | Ukuran unduhan (`.gz`) | Ukuran setelah diekstrak | SHA-256 `.gz` |
|---|---|---:|---:|---|
| `id-ms.tzf.gz` | Model ASR bahasa Indonesia + Melayu | 31.307.736 byte (29,85 MiB) | 37.020.915 byte | `5f4dc3a9a59b4ffbac3dfcef3cbd487c1859cb3967f38c1400e7a85230ae7eac` |
| `silero_vad.onnx.gz` | Silero VAD (wajib) | 1.936.861 byte (1,85 MiB) | 2.204.103 byte | `4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13` |
| `tinypar.tpar.gz` | Pemformatan paragraf (opsional) | 714.826 byte (698 KiB) | 809.036 byte | `cc84c450dd4e4fd84932e09f1e4154cced22ce2026a2e949d26ceeca072a4d50` |

File lain yang tersedia di upstream tetapi **tidak** dipakai TinyType:
`tinylid.bin.gz` (deteksi bahasa lisan, 78 bahasa, sekitar 4 MiB) karena
pengguna memilih bahasa secara eksplisit. 38 paket bahasa lain totalnya
mencakup 75 bahasa; masing-masing paket sekitar 30–38 MiB menurut model card.

### 2. Runtime inferensi yang didukung

- **Rust library** (`tinyasr`), dapat dibangun sebagai `rlib` atau `staticlib`.
- **C API resmi** dari fitur `c-api` (`include/tinyasr.h`), dibungkus oleh
  `src/ffi.rs`.
- **WebAssembly** (SIMD128, Relaxed SIMD) untuk browser.
- Mode `no_std` juga tersedia di `Cargo.toml`, tetapi TinyType memakai build
  `std`.
- **TinyType memilih C API native** (Rust `staticlib` + cgo), bukan WASM,
  karena lebih cepat, tidak membutuhkan WebView untuk inferensi, dan sudah
  terverifikasi berjalan di Windows x64 ini.

### 3. API resmi dan prosedur inisialisasi

Dari `include/tinyasr.h` dan `INTEGRATION.md` bagian "Load" / "Recognize":

```c
tinyasr_models *m = tinyasr_load_file("id-ms.tzf", "silero_vad.onnx", err, sizeof err);
tinyasr_set_para_file(m, "tinypar.tpar", err, sizeof err);
tinyasr_set_threads(m, 4);
tinyasr_session *s = tinyasr_session_new(m, "id", NULL, 0, 0, err, sizeof err);
const char *events = tinyasr_session_push(s, pcm, n);   // JSON array
const char *last   = tinyasr_session_finish(s);
tinyasr_session_free(s);
tinyasr_free(m);
```

Second pass untuk rekaman lengkap:

```c
tinyasr_file *f = tinyasr_file_new(m, "id", 0, err, sizeof err);
tinyasr_file_push(f, pcm, n);
while ((words = tinyasr_file_next(f))) { /* JSON array kata */ }
tinyasr_file_finish(f);
while ((words = tinyasr_file_next(f))) { /* sisa kata */ }
tinyasr_file_free(f);
```

`beam = 0` memakai default upstream (4). `low_cpu = 0` memakai kualitas penuh.
Semua panggilan memblokir dan dijalankan di luar UI thread.

### 4. Sample rate audio

**16.000 Hz (16 kHz)**, tetap. Sumber: `include/tinyasr.h` ("Audio: mono float,
16 kHz, [-1, 1]"), `INTEGRATION.md` bagian 5 ("Audio is always mono, 16 kHz,
float in [-1, 1]"), dan konstanta `pub const SAMPLE_RATE: u32 = 16_000;` di
`src/lib.rs`.

### 5. Kebutuhan kanal audio

**Mono, satu kanal.** Tidak ada mode stereo di C API.

### 6. Format PCM yang dibutuhkan

**Float 32-bit little-endian, nilai dalam rentang [-1, 1]**, yaitu `float *`
dengan `n` sampel. TinyType mengonfigurasi capture miniaudio/WASAPI sebagai
`FormatF32`, 1 kanal, 16.000 Hz, sehingga data mikrofon sudah dalam format ini
dan disalin ke `[]float32` sebelum dikirim ke C API.

`testdata/indonesian_sample_16k.wav` (PCM 16-bit) hanya digunakan oleh test dan
dikonversi menjadi float32 dengan pembagian 32768.

### 7. Dukungan streaming

**Ya.** `tinyasr_session_new` / `tinyasr_session_push` / `tinyasr_session_finish`
menghasilkan array event JSON:

- `commit` — kata final untuk tahap streaming, ditambahkan.
- `partial` — `open` + `tail`, menggantikan partial sebelumnya.
- `replace` — mengganti seluruh kata (dipakai saat `finish` dengan model
  `tinypar`).
- `eou` — probabilitas akhir giliran bicara (diagnostik).

Sumber: `include/tinyasr.h` komentar `Live audio`, `INTEGRATION.md` bagian
"Live dictation", dan `src/session.rs` (pass streaming memakai chunk 320 ms;
`FR = 640` sampel = 40 ms). TinyType mengakumulasi audio mikrofon menjadi
chunk **5.120 sampel = 320 ms** sebelum `tinyasr_session_push`.

### 8. Dukungan second-pass decoding

**Ya, dua lapis:**

1. Di dalam `tinyasr_session_*`, bagian kalimat yang masih terbuka di-decode
   ulang dengan konteks penuh (`src/session.rs`, komentar `REFRESH`: re-decode
   setiap 0,32 detik audio baru, `beam` default 4).
2. `tinyasr_file_*` menjalankan **full-context pass** atas seluruh rekaman.
   `INTEGRATION.md` menyebut hasilnya "more accurate than the live text".
   Model card menyebut mode ini "full-context second-pass mode (`beam=4`)".

TinyType memakai lapis 1 untuk pratinjau langsung dan lapis 2 saat berhenti.
**Hanya teks hasil `tinyasr_file_*` yang ditempelkan ke aplikasi tujuan.**

### 9. Dukungan VAD

**Ya, Silero VAD sudah terpasang di dalam runtime.** `tinyasr_load_file`
menerima file `silero_vad.onnx` (v5 atau v6) dan model `.tzf` dapat membawa
ambang `vad_on` / `vad_off`. VAD menentukan bagian bersuara sebelum decoder.
TinyType selalu memuat `silero_vad.onnx`.

### 10. Pemilihan bahasa dan dukungan Bahasa Indonesia

- C API menerima **tepat satu kode bahasa** per sesi. `NULL`, string kosong,
  atau daftar berpisah koma adalah error (lihat `tinyasr.h` komentar fungsi
  `Live audio` dan `one_lang` di `src/lib.rs`).
- Model `id-ms.tzf` berisi kode `id` dan `ms`; `tinyasr_lang_count()` = 2 dan
  `tinyasr_lang(m, 0)` = `id` pada verifikasi ini.
- **Bahasa Indonesia didukung resmi.** Model card melaporkan ukuran 29,9 MiB
  untuk Indonesian dan hasil benchmark FLEURS WER/CER **5,9 / 1,9** serta
  Common Voice 17 **6,3 / 2,3**.
- Deteksi bahasa otomatis hanya ada jika model `tinylid` dimuat secara
  terpisah. TinyType tidak memakainya: pengguna memilih `id` (default) atau
  `ms` di Pengaturan.

### 11. Lisensi model dan syarat redistribusi

- `tinyasr`, model terkuantisasi di `models/`, dan checkpoint float32 di
  `checkpoints/` dilisensikan **Apache License 2.0** menurut model card bagian
  License, `Cargo.toml` (`license = "Apache-2.0"`), dan `LICENSE` di repo.
- Redistribusi boleh (termasuk komersial) dengan tetap menyertakan lisensi,
  atribusi, dan notice yang berlaku. TinyType menyertakan salinan
  `third_party/tinyasr/LICENSE` dan atribusi di README/dokumen ini.
- Model dilatih terutama dari **YODAS v3** (ESPnet, CC BY 3.0); lihat dataset
  card untuk atribusi per sumber.
- Silero VAD memakai lisensi **MIT**.
- Catatan: beberapa artikel pihak ketiga menyebut versi lama berlisensi
  GPL-3.0; `LICENSE` dan `Cargo.toml` upstream yang diperiksa saat ini
  menyatakan Apache-2.0.

### 12. Kebutuhan inferensi CPU

- **Ya, inferensi CPU didukung.** Runtime memakai SIMD untuk x86_64 (AVX-512
  VNNI, AVX-VNNI, AVX2, AVX), ARM, dan WebAssembly.
- `tinyasr_set_threads(m, n)` mengatur jumlah thread paralel internal.
- Kebutuhan memori model sekitar **100–120 MiB** setelah dimuat menurut model
  card/README.
- TinyType memakai `min(runtime.NumCPU(), 4)` thread (dapat diubah dengan
  environment `TINYTYPE_ASR_THREADS=1..64`). Di mesin uji 4 thread dipakai.
- Tidak membutuhkan CUDA/ROCm.

### 13. Dukungan build native Windows x64

**Didukung dan sudah diverifikasi di mesin ini.**

- `Cargo.toml` tidak membatasi target; kode runtime memiliki jalur x86_64 dan
  `std`.
- Dokumentasi upstream menyebut target mobile/Apple secara eksplisit dan
  menyebut x86_64 untuk SIMD, tetapi tidak memuat instruksi build Windows
  khusus.
- Build host Rust di mesin ini adalah `x86_64-pc-windows-msvc`, yang
  menghasilkan `tinyasr.lib`. Library tersebut **tidak dapat ditautkan langsung
  oleh MinGW gcc** yang dipakai cgo:
  `undefined reference to '__chkstk'` dan `undefined reference to '??_7type_info@@6B@'`.
- Solusi yang dipakai dan berhasil: menambahkan target Rust
  `x86_64-pc-windows-gnu`, lalu:
  ```powershell
  rustup target add x86_64-pc-windows-gnu
  cargo build --release --features c-api --target x86_64-pc-windows-gnu
  ```
  Hasilnya `third_party/tinyasr/target/x86_64-pc-windows-gnu/release/libtinyasr.a`
  (22.239.626 byte), lalu disalin ke
  `third_party/tinyasr/prebuilt/windows-x64/libtinyasr.a`.
- Cgo di `backend/asr/engine.go` menautkan library tersebut dengan `-ltinyasr`
  dan dependensi sistem Windows (`-lws2_32 -luserenv -lbcrypt -lntdll -lole32
  -lshell32 -ladvapi32 -lpdh -lpsapi`).

## Pemetaan TinyASR ke TinyType

| Kebutuhan TinyType | API / mekanisme resmi | Lokasi kode |
|---|---|---|
| Memuat model sekali | `tinyasr_load_file` | `backend/asr/engine.go` `(*Engine).Load` |
| Pratinjau langsung | `tinyasr_session_new/push/finish` | `backend/asr/engine.go` `(*Session).Push/Finish` |
| Event `commit`/`partial`/`replace`/`eou` | JSON array dari runtime | `backend/transcript/accumulator.go` |
| Second pass saat berhenti | `tinyasr_file_new/push/next/finish` | `backend/asr/engine.go` `(*Engine).Transcribe` |
| Paragraf panjang | `tinyasr_set_para_file` dengan `tinypar.tpar` | `backend/asr/engine.go` |
| VAD | `silero_vad.onnx` pada `tinyasr_load_file` | `backend/asr/engine.go` |
| Audio 16 kHz mono float | miniaudio capture `FormatF32`, 1 kanal, 16.000 Hz | `backend/audio/capture.go` |
| Bahasa | `id` (default) atau `ms` | `backend/config/config.go`, UI Pengaturan |
| Injeksi hanya teks final | `tinyasr_file_*` → `dictation.run` → `inject.Injector` | `backend/dictation/service.go` |

## Bukti verifikasi (dijalankan di mesin ini)

### C API langsung dari C

C test sementara (dihapus setelah verifikasi) menautkan `libtinyasr.a` dengan
gcc dan memanggil `tinyasr_version`, `tinyasr_load_file`,
`tinyasr_set_para_file`, `tinyasr_session_*`. Output:

```text
version=10
langs=2 first=id
para=1 err=
push=[{"type":"partial","open":[],"tail":[]}]
finish=[{"type":"commit","words":[{"text":"Terima","start":0.64,"end":0.68},{"text":"kasih.","start":0.68,"end":0.72}]}]
OK
```

Catatan penting: audio hening total dapat menghasilkan halusinasi pada
`session_finish` (`Terima kasih.`), sedangkan `tinyasr_file_*` pada audio yang
sama tidak menghasilkan kata. Karena itu TinyType **tidak** memakai commit
streaming sebagai hasil akhir; hasil akhir selalu dari `tinyasr_file_*`.

### Integrasi Go + cgo + audio Indonesia nyata

Perintah:

```powershell
go test ./backend/asr -run TestRealIndonesianStreamingAndFullPass -v -count=1
```

Output:

```text
=== RUN   TestRealIndonesianStreamingAndFullPass
    engine_test.go:99: model load: 163 ms
    engine_test.go:141: streaming: "Halo, ini percobaan menggunakan aplikasi Tini Type untuk mengetik menggunakan suara." (audio 5.64s, processed in 1053 ms, sawPartial=true)
    engine_test.go:160: second pass: "Halo, ini percobaan menggunakan aplikasi Tini Type untuk mengetik menggunakan suara." (audio 5.64s, decoded in 111 ms, 11 words)
    engine_test.go:172: final: Halo, ini percobaan menggunakan aplikasi Tini Type untuk mengetik menggunakan suara.
--- PASS: TestRealIndonesianStreamingAndFullPass (1.33s)
PASS
```

Audio uji adalah `testdata/indonesian_sample_16k.wav` (5,64 detik, 16 kHz mono
PCM 16-bit) yang diucapkan: "Halo, ini percobaan menggunakan aplikasi TinyType
untuk mengetik menggunakan suara." Nama produk "TinyType" salah dikenali
menjadi "Tini Type" — keterbatasan model, bukan bug integrasi. Test hanya
mewajibkan kata-kata umum yang benar.

### Alur layanan dikte lengkap dengan TinyASR nyata

Perintah:

```powershell
go test ./backend/dictation -run TestRealTinyASRThroughDictationPipeline -v -count=1
```

Output:

```text
=== RUN   TestRealTinyASRThroughDictationPipeline
    integration_test.go:111: live preview before stop: "Halo, eh, you can you."
    integration_test.go:129: final injected text: "Halo, ini percobaan menggunakan aplikasi Tini Type untuk mengetik menggunakan suara."
    integration_test.go:130: pipeline wall time including playback feed: 1181 ms
--- PASS: TestRealTinyASRThroughDictationPipeline (1.35s)
PASS
```

Test ini membuktikan:
- pratinjau langsung (`preview`) dapat berisi teks sementara yang belum benar;
- injektor belum dipanggil selama `listening`;
- hanya teks second pass yang dikirim ke injektor, tepat satu kali;
- hasil akhir tersimpan di riwayat.

### Aplikasi hasil build

Aplikasi `TinyType.exe` dijalankan, memuat model dalam 228 ms (4 threads), mendaftarkan shortcut global `Ctrl + Space`, menambahkan ikon tray, dan saat `Ctrl + Space` dikirim dua kali melalui synthetic keyboard input:
- `dikte dimulai; target="OC | Konversi project ke web" pid=19904 lang=id mic="" gain=1.00`
- `dikte dihentikan: audio=2.12s sampel=33920 drop=0`
- `dikte selesai tanpa teks (durasi 2570 ms)`

Tidak ada teks yang ditempelkan karena tidak ada ucapan pada audio mikrofon default mesin uji (lihat bagian batasan di README).

## Batasan dan catatan integrasi

- **Audio capture** memakai miniaudio (WASAPI shared mode) dari
  `github.com/gen2brain/malgo`, bukan implementasi COM WASAPI manual. Format
  yang dinegosiasikan diverifikasi di test: `16000/1/f32`.
- **Model `id-ms.tzf`** hanya berisi `id` dan `ms`; memilih bahasa lain akan
  ditolak oleh UI dan oleh `tinyasr_session_new`.
- **Tinypar** bersifat opsional; jika `tinypar.tpar` hilang, TinyType tetap
  berjalan tanpa pemformatan paragraf dan mencatat peringatan di log.
- **Tidak ada fallback ke ASR lain.** Jika TinyASR gagal dimuat, TinyType
  menampilkan error dan tombol "Coba lagi"; tidak ada Whisper/Vosk/Windows
  Speech Recognition.
- `tinyasr_set_threads` harus dipanggil saat tidak ada sesi berjalan; TinyType
  memanggilnya tepat setelah model dimuat.
- Biner pengirim hotkey (`TinyType.exe`) berjalan dengan integritas pengguna
  biasa. Jika aplikasi tujuan berjalan sebagai Administrator, TinyType
  mendeteksinya lewat token elevasi target dan langsung memakai fallback
  clipboard dengan pesan yang jelas.
