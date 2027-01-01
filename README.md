# TinyType

**Keyboard suara offline untuk Windows 10/11 x64** — tekan `Ctrl + Space`, bicara dalam Bahasa Indonesia, tekan lagi, dan teks final langsung diketik ke aplikasi yang sedang aktif (Notepad, browser, Word, editor kode, dsb.).

Dibangun dengan **Wails v2 + Go + React/TypeScript/Vite/Tailwind CSS**, dan **TinyASR**
(`TelegramMessenger/TinyASR`, runtime Rust/C API resmi) yang berjalan sepenuhnya
di perangkat. Tanpa cloud, tanpa API eksternal, tanpa telemetri.

![Tampilan utama TinyType](docs/screenshots/main.png)

## Fitur

- **Aktivasi toggle global** `Ctrl + Space` (dapat diganti lewat Settings).
- **Pratinjau transkrip langsung** di UI; hanya teks final hasil second pass yang ditempelkan.
- **Direct injection** ke jendela tujuan dengan clipboard + `SendInput` `Ctrl+V`,
  pemulihan clipboard, dan fallback salin ke clipboard.
- **Bahasa Indonesia** (default) dan Bahasa Melayu dari model resmi `id-ms.tzf`.
- **Second-pass decoding** TinyASR (`tinyasr_file_*`) untuk hasil final yang lebih akurat.
- **VAD Silero** bawaan runtime TinyASR.
- **Audio 16 kHz, mono, float32** melalui WASAPI (miniaudio/malgo), dengan pemilihan perangkat dan gain.
- **Shortcut recorder** dengan validasi, deteksi konflik, fallback, dan persistensi.
- **System tray** native (Shell_NotifyIcon) dengan ikon TinyType yang mudah dikenali: buka, mulai/hentikan dikte, keluar. Ikon didaftarkan ulang otomatis jika Windows Explorer restart.
- **Indikator aktif di background:** saat shortcut ditekan, pil kecil *always-on-top* muncul di kanan bawah (tanpa merebut fokus dan *click-through*) berisi status mendengarkan, memproses, selesai, atau gagal — juga saat jendela utama tersembunyi di tray. Tooltip ikon tray ikut berubah.
- **Riwayat lokal** (maks. 50 entri) dan pengaturan persisten.
- **Mode offline penuh**; model diunduh sekali saat pertama kali dijalankan bila belum ada.

| Mendengarkan (pratinjau sementara) | Selesai (teks final) |
|---|---|
| ![Listening](docs/screenshots/listening.png) | ![Success](docs/screenshots/success.png) |

| Pengaturan & Shortcut Global |
|---|
| ![Settings](docs/screenshots/settings.png) |

| Indikator background: mendengarkan | Indikator background: selesai |
|---|---|
| ![Indikator mendengarkan](docs/screenshots/indicator-listening.png) | ![Indikator selesai](docs/screenshots/indicator-success.png) |

## Dokumentasi

| Dokumen | Isi |
|---|---|
| [README.md](README.md) | Instalasi, penggunaan, arsitektur, build, test, batasan, privasi |
| [docs/TINYASR_INTEGRATION.md](docs/TINYASR_INTEGRATION.md) | 13 temuan upstream TinyASR, API C, build Windows, lisensi, bukti verifikasi |
| [docs/MANUAL_TESTING.md](docs/MANUAL_TESTING.md) | Skenario uji manual lengkap termasuk skrip ucapan Bahasa Indonesia dan indikator background |
| [docs/PERFORMANCE.md](docs/PERFORMANCE.md) | Pengukuran nyata: load model, streaming, second pass, CPU, memori, ukuran paket |
| [docs/THIRD_PARTY_NOTICES.md](docs/THIRD_PARTY_NOTICES.md) | Lisensi dan atribusi pihak ketiga |
| [CHANGELOG.md](CHANGELOG.md) | Catatan perubahan dan perbaikan per versi |
| [docs/superpowers/specs/2027-01-02-tinytype-design.md](docs/superpowers/specs/2027-01-02-tinytype-design.md) | Dokumen desain dan keputusan implementasi |

## Kebutuhan sistem

- Windows 10/11 x64.
- Microsoft Edge WebView2 Runtime (sudah tersedia di sebagian besar Windows 10/11;
  installer Wails dapat menyediakannya).
- Mikrofon yang berfungsi.
- Sekitar 100 MB ruang disk untuk aplikasi + model (±40 MB setelah diekstrak,
  ±34 MB diunduh).
- Untuk build dari source: Go 1.26+, Node.js 20+, npm, Rust + target
  `x86_64-pc-windows-gnu`, gcc MinGW-w64, dan Wails CLI v2.16+.

## Instalasi

### A. Menggunakan build siap pakai

1. Jalankan `build\bin\TinyType.exe`.
2. Pastikan folder `models` berada di sebelah `TinyType.exe` (sudah disiapkan
   oleh `scripts/build.ps1`):
   ```text
   build\bin\
     TinyType.exe
     models\
       id-ms.tzf
       silero_vad.onnx
       tinypar.tpar
   ```
3. Jika model belum ada, TinyType akan mengunduhnya otomatis dari
   Hugging Face (lihat bagian Model di bawah).
4. Fokuskan kursor ke aplikasi tujuan (misalnya Notepad), tekan `Ctrl + Space`,
   bicara, lalu tekan `Ctrl + Space` lagi.

Tidak ada development server yang dibutuhkan.

### B. Paket rilis siap distribusi

`release\TinyType-1.0.0-win64.zip` berisi `TinyType.exe`, folder `models\`
(`id-ms.tzf`, `silero_vad.onnx`, `tinypar.tpar`), `LICENSE-TinyASR.txt`, dan
`THIRD_PARTY_NOTICES.md`.

- Ukuran ZIP: 39.947.976 byte
- SHA-256 ZIP: `ec97cf8eda5acfb026e6938d451f9496961494d0bd27f02bf2c8667ce5daa318`

ZIP adalah artefak build lokal dan tidak di-commit ke Git (lihat `.gitignore`).
Ekstrak ke folder mana pun lalu jalankan `TinyType.exe`.

### C. Menjalankan dari source (development)

```powershell
# 1. Model resmi (±34 MB) ke .\models
pwsh -File scripts/fetch-models.ps1

# 2. (Opsional) build ulang library native TinyASR
pwsh -File scripts/build-tinyasr.ps1

# 3. Jalankan mode development Wails
wails dev
```

`wails dev` membuka jendela aplikasi dengan hot reload frontend. Backend Go
tetap dijalankan penuh.

## Cara memakai

1. Buka aplikasi yang memiliki kolom teks (Notepad, Word, browser, VS Code, dll.) dan klik kolom tersebut.
2. Tekan `Ctrl + Space` (atau shortcut kustom Anda).
3. Bicara dalam Bahasa Indonesia.
4. Tekan `Ctrl + Space` lagi.
5. Teks final muncul di panel Transkrip, lalu otomatis ditempel ke kolom yang tadi aktif.

Perilaku penting:
- **Tidak ada teks sementara yang diketik ke aplikasi tujuan.** Semua partial/commit
  streaming hanya ditampilkan di TinyType.
- Fokus jendela tujuan diingat saat dikte dimulai; jendela TinyType tidak merebut fokus.
- Jika jendela tujuan ditutup sebelum dikte selesai, teks **tidak** ditempelkan ke aplikasi lain;
  transkrip tetap tampil di TinyType dan disalin ke clipboard.
- Jika aplikasi tujuan berjalan sebagai Administrator sedangkan TinyType tidak, Windows (UIPI)
  memblokir input sintetis. TinyType mendeteksi ini dan memakai fallback clipboard dengan pesan yang jelas.

### Indikator aktif di background

Ketika TinyType berjalan di background (jendela ditutup ke tray atau dimulai tersembunyi), menekan shortcut global menampilkan pil indikator kecil di kanan bawah layar di atas jendela lain:

- **Mendengarkan:** titik hijau berdenyut + "TinyType mendengarkan..." + "Tekan Ctrl + Space untuk selesai" (mengikuti shortcut aktif).
- **Memproses:** tiga titik bergerak + "Memproses transkripsi..." selama second pass berjalan.
- **Selesai:** tanda centang + "Transkripsi selesai" (atau "Tidak ada ucapan terdeteksi"), hilang otomatis setelah ±2,2 detik.
- **Gagal:** ikon peringatan + pesan kegagalan, hilang otomatis setelah ±3,6 detik.

Indikator:
- Memakai `WS_EX_NOACTIVATE | WS_EX_TRANSPARENT | WS_EX_TOOLWINDOW | WS_EX_TOPMOST`, sehingga **tidak merebut fokus**, tidak masuk Alt+Tab, dan **klik tembus** ke jendela di bawahnya.
- Tidak memblokir UI TinyType; jendela utama tetap menampilkan status lengkap dan transkrip.
- Dapat dimatikan di **Pengaturan → Perilaku Aplikasi → Tampilkan indikator mengambang saat aktif** (`showIndicator` di `config.json`). Jika dimatikan, ikon dan tooltip tray tetap mengikuti status dikte.
- Tooltip ikon tray juga berubah: "TinyType — Siap", "TinyType — Mendengarkan...", "TinyType — Memproses transkripsi...", dan seterusnya.

### Shortcut global

- Default: `Ctrl + Space`.
- Ubah di **Pengaturan → Shortcut Global → Ubah Shortcut**, lalu tekan kombinasi baru dan
  **Simpan Shortcut**.
- Modifier yang didukung: `Ctrl`, `Alt`, `Shift`, `Win` (minimal satu).
- Tombol: `A–Z`, `0–9`, `F1–F24`, `Space`, `Tab`, `Enter`, `Esc`, `Backspace`, `Insert`,
  `Delete`, `Home`, `End`, `Page Up`, `Page Down`, `↑`, `↓`, `←`, `→`.
- **Kembalikan Default** mengembalikan `Ctrl + Space`.
- Jika shortcut yang dipilih sudah dipakai aplikasi lain, TinyType menampilkan error dan
  shortcut sebelumnya tetap aktif.
- Jika shortcut di `config.json` gagal saat startup, TinyType mencoba rantai fallback
  (`Ctrl+Space`, `Ctrl+Alt+Space`, `Ctrl+Shift+Space`, `Alt+Shift+T`, `Ctrl+Alt+T`, `Ctrl+F9`)
  dan memberi peringatan di UI. Konfigurasi pengguna tidak ditimpa diam-diam.
- Hanya satu shortcut global yang terdaftar. Shortcut di-unregister saat diganti dan saat aplikasi keluar.
- `MOD_NOREPEAT` dipakai untuk mencegah aktivasi berulang saat tombol ditahan.

### Tray dan startup

- Menekan tombol tutup jendela akan menyembunyikan TinyType ke tray (proses dan shortcut tetap aktif).
- Ikon tray memakai ikon TinyType (mic hijau limau di kotak gelap) yang diambil dari resource executable, sehingga mudah dikenali di area **hidden icons** Windows; sebelumnya ikon yang dipakai adalah ikon aplikasi generik bawaan Windows. Jika Explorer restart, ikon didaftarkan ulang lewat pesan `TaskbarCreated`.
- Menu tray: **Buka TinyType**, **Mulai Dikte / Hentikan Dikte** (atau "Memproses transkripsi..." saat sibuk), **Keluar**.
- Tooltip tray mengikuti state: Siap, Mendengarkan, Memproses, Selesai, atau Kesalahan.
- **Mulai diminimalkan ke tray** dan **Jalankan otomatis saat Windows menyala** (HKCU Run,
  tanpa hak admin) dapat diatur di Pengaturan.
- Jika Windows 11 menyembunyikan ikon baru di area overflow, buka panah `^` di taskbar; TinyType akan tampil dengan ikon mic hijau. Pengaturan visibilitas ikon dapat diubah di **Windows Settings → Personalization → Taskbar → Other system tray icons**.

## Model TinyASR dan lokasi file

TinyType memakai model resmi:
- `id-ms.tzf` — Indonesia + Melayu (`id`, `ms`), 37.020.915 byte setelah ekstrak
  (29,85 MiB terkompresi)
- `silero_vad.onnx` — VAD, 2.204.103 byte (1,85 MiB terkompresi)
- `tinypar.tpar` — pemformatan paragraf (opsional), 809.036 byte (698 KiB terkompresi)

Urutan pencarian folder model (`backend/models/models.go`):
1. Environment variable `TINYTYPE_MODELS_DIR` (jika diisi).
2. `<folder TinyType.exe>\models`.
3. `<working directory>\models`.
4. `%LOCALAPPDATA%\TinyType\models`.

Jika file wajib belum lengkap di semua lokasi tersebut, TinyType mengunduh dari
`https://huggingface.co/TelegramMessenger/TinyASR/resolve/main/models/`, memverifikasi
SHA-256 dan ukuran, mengekstrak `.gz`, lalu memuatnya. File `.gz` disimpan; file hasil
ekstrak ditulis secara atomik.

- Cache unduhan model: `%LOCALAPPDATA%\TinyType\models`
- Konfigurasi: `%LOCALAPPDATA%\TinyType\config.json`
- Riwayat: `%LOCALAPPDATA%\TinyType\history.json`
- Log: `%LOCALAPPDATA%\TinyType\logs\tinytype.log`

Contoh `config.json`:

```json
{
  "hotkey": { "modifiers": ["CTRL"], "key": "SPACE" },
  "microphoneId": "",
  "microphoneName": "",
  "language": "id",
  "startMinimized": false,
  "launchAtStartup": false,
  "restoreClipboard": true,
  "showIndicator": true,
  "inputGain": 1.0
}
```

- `showIndicator` (default `true`): menampilkan pil indikator di kanan bawah layar saat mendengarkan/memproses/selesai/gagal. Jika dimatikan, ikon dan tooltip tray tetap mengikuti status.
- Config lama yang belum memiliki `showIndicator` otomatis memakai nilai default `true`.

Log **tidak pernah** berisi audio mentah atau isi transkrip; log hanya berisi
event, durasi, jumlah karakter/sampel, judul jendela target, dan pesan error.

### Detail teknis TinyASR

Seluruh temuan upstream (13 pertanyaan: file model, runtime, API, sample rate,
kanal, PCM, streaming, second pass, VAD, bahasa, lisensi, CPU, Windows x64)
terdokumentasi di:

- **[docs/TINYASR_INTEGRATION.md](docs/TINYASR_INTEGRATION.md)**
- **[docs/PERFORMANCE.md](docs/PERFORMANCE.md)**
- **[docs/MANUAL_TESTING.md](docs/MANUAL_TESTING.md)**
- **[docs/THIRD_PARTY_NOTICES.md](docs/THIRD_PARTY_NOTICES.md)**

Ringkasan integrasi:
- Library native dibangun dari source resmi dengan `cargo build --release --features c-api --target x86_64-pc-windows-gnu`.
- Static library ditautkan lewat cgo di `backend/asr/engine.go` (`tinyasr_load_file`,
  `tinyasr_set_para_file`, `tinyasr_set_threads`, `tinyasr_session_*`, `tinyasr_file_*`).
- Model dimuat sekali, lalu dipakai ulang untuk setiap dikte.
- Pratinjau memakai `tinyasr_session_*` (chunk 320 ms).
- Hasil final memakai `tinyasr_file_*` (full-context second pass, beam default 4) atas seluruh audio yang terekam.

## Arsitektur

```text
TinyAsrID/
├── main.go                      # Wails Run: options, embed frontend/dist, single instance
├── app.go                       # App Wails-bound: bootstrap, settings, hotkey, tray, model load
├── app_test.go                 # Test fallback shortcut + persistensi SaveConfig
├── wails.json
├── backend/
│   ├── audio/                  # Capture mikrofon miniaudio/WASAPI → 16 kHz mono float32
│   ├── asr/                    # cgo binding ke C API TinyASR (model, streaming, second pass)
│   ├── keyboard/               # Validasi Hotkey + RegisterHotKey/UnregisterHotKey + message loop
│   ├── clipboard/              # Clipboard Win32 CF_UNICODETEXT (Unicode)
│   ├── inject/                 # Target window tracking, aktivasi, SendInput Ctrl+V, fallback
│   ├── config/                 # Config + history JSON + registry startup
│   ├── tray/                   # System tray native via Shell_NotifyIcon (ikon aplikasi, TaskbarCreated)
│   ├── indicator/              # Pil indikator background selalu di atas, click-through, GDI
│   ├── dictation/              # State machine idle→listening→processing→final
│   ├── models/                 # Resolusi folder, download resmi, SHA-256, ekstraksi gzip
│   ├── transcript/             # Akumulasi event commit/partial/replace/eou
│   ├── logging/                # Log file + rotasi
│   └── sysinfo/                # CPU/memori untuk status bar
├── frontend/
│   ├── src/components/         # Header, MicHero, Waveform, TranscriptPanel, History, ShortcutRecorder, ui/*
│   ├── src/pages/              # Main (di App) & SettingsPage
│   ├── src/hooks/              # useTinyType (state + event Wails)
│   ├── src/services/           # bridge.ts (window.go / window.runtime)
│   ├── src/lib/                # keys.ts (shortcut mapping/display), utils.ts
│   ├── src/types/              # Tipe data backend
│   ├── public/favicon.svg
│   └── package.json
├── models/                     # Model eksternal (tidak dibundel ke dalam exe; diunduh saat pertama jalan)
├── testdata/                   # Audio uji Indonesia 16 kHz mono (WAV)
├── third_party/tinyasr/        # Source TinyASR (sparse) + prebuilt/windows-x64/libtinyasr.a
├── scripts/
│   ├── build-tinyasr.ps1       # Build ulang native lib (Rust target GNU)
│   ├── fetch-models.ps1        # Unduh + verifikasi + ekstrak model resmi
│   └── build.ps1               # gofmt → go+npm test → wails build → salin model/lisensi
├── docs/
│   ├── TINYASR_INTEGRATION.md
│   ├── MANUAL_TESTING.md
│   ├── PERFORMANCE.md
│   ├── THIRD_PARTY_NOTICES.md
│   ├── superpowers/specs/2027-01-02-tinytype-design.md
│   └── screenshots/
├── build/bin/TinyType.exe      # Hasil build produksi + models/ + lisensi (tidak di-commit)
├── release/                    # ZIP rilis lokal (tidak di-commit)
└── .gitignore                  # Mengabaikan build, model, dependency, data lokal
```

## Build dari source

### Prasyarat

- Go 1.26+ dengan `CGO_ENABLED=1` dan gcc MinGW-w64 (mis. WinLibs UCRT).
- Node.js + npm.
- Wails CLI v2.16+: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`.
- Rust (rustup) dan target `x86_64-pc-windows-gnu`.
- Sumber TinyASR di `third_party/tinyasr` (lihat `docs/TINYASR_INTEGRATION.md`;
  cukup sparse-checkout `Cargo.toml INTEGRATION.md LICENSE README.md include src`).
  Library prebuilt sudah tersedia di `third_party/tinyasr/prebuilt/windows-x64/libtinyasr.a`.

### Build lengkap (disarankan)

```powershell
pwsh -NoProfile -File scripts/build.ps1
```

Script tersebut:
1. memeriksa `gofmt` untuk semua file Go;
2. memastikan library native TinyASR dan model tersedia (membangun/mengunduh bila belum);
3. menjalankan `go test ./...` lalu `npm test` (13 test frontend);
4. menjalankan `wails build -clean -platform windows/amd64 -o TinyType.exe`
   (termasuk `tsc --noEmit` dan `vite build` lewat script frontend);
5. menyalin model eksternal, `LICENSE-TinyASR.txt`, dan `THIRD_PARTY_NOTICES.md` ke `build/bin`.

Hasil: **`build\bin\TinyType.exe`** + `build\bin\models\`.

### Build manual per langkah

```powershell
# Native TinyASR (hanya jika ingin build ulang)
pwsh -File scripts/build-tinyasr.ps1

# Model
pwsh -File scripts/fetch-models.ps1

# Backend
go test ./...
go vet ./...

# Frontend
cd frontend
npm install
npm test
npm run typecheck
npm run build
cd ..

# Wails production build
wails build -clean -platform windows/amd64 -o TinyType.exe
```

Catatan: `wails build` menggunakan MinGW dan dapat menampilkan peringatan linker
`.rsrc merge failure: multiple non-default manifests`; build tetap selesai dan
`TinyType.exe` berjalan normal (diverifikasi). Peringatan ini bukan error.

### Build ulang library TinyASR dari nol

```powershell
rustup target add x86_64-pc-windows-gnu
pwsh -File scripts/build-tinyasr.ps1
```

Mengapa target GNU? Host Rust di mesin ini adalah `x86_64-pc-windows-msvc` yang
menghasilkan `tinyasr.lib`; file itu tidak dapat ditautkan oleh gcc/MinGW milik cgo
(`__chkstk`, `??_7type_info@@6B@`). Target `x86_64-pc-windows-gnu` menghasilkan
`libtinyasr.a` yang tertaut dengan baik.

## Pengujian

```powershell
go test ./... -count=1

go test ./backend/asr -run TestRealIndonesianStreamingAndFullPass -v -count=1
go test ./backend/dictation -run TestRealTinyASRThroughDictationPipeline -v -count=1

cd frontend
npm test
npm run typecheck
npm run build
```

Cakupan automated test:
- `frontend/src/lib/keys.test.ts` (Vitest, 13 test): pemetaan tombol shortcut, urutan modifier, label tampilan, fallback `event.key`, helper format/level.
- `backend/transcript`: event commit/partial/replace/eou, join kata, deduplikasi partial.
- `backend/config`: default, validasi, round-trip, persistensi setelah restart, backup config rusak, kompatibilitas config lama tanpa `showIndicator`, riwayat.
- `backend/models`: urutan resolusi folder, download + SHA-256 + ekstraksi + reuse, checksum salah, HTTP error.
- `backend/keyboard`: normalisasi/validasi/display, RegisterHotKey nyata, ganti shortcut, konflik antar-proses, stop/cleanup.
- `backend/clipboard`: round-trip Unicode, sequence number.
- `backend/inject`: SendInput Ctrl+V nyata ke kontrol EDIT Win32, pemulihan clipboard, fallback saat target hilang.
- `backend/audio`: konversi float32 + gain + clamp, pesan error, enumerasi perangkat, siklus capture nyata 16 kHz/1 kanal/f32.
- `backend/asr`: `tinyasr_version()==10`, load gagal, streaming + second pass dengan audio Indonesia nyata.
- `backend/dictation`: toggle state, hanya final yang diinjeksi, no-speech, kegagalan injeksi, fallback second pass error, pengabaian toggle berulang, shutdown, plus pipeline TinyASR nyata.
- `backend/tray`: ABI `NOTIFYICONDATAW`/`NOTIFYICONIDENTIFIER` 64-bit, registrasi ikon ke shell (`Shell_NotifyIconGetRect`), refresh tooltip untuk semua state tanpa menghilangkan ikon.
- `backend/indicator`: overlay tampil untuk listening/processing/success/error, `WS_EX_NOACTIVATE`/`WS_EX_TRANSPARENT`, tidak merebut foreground, animasi berjalan, auto-hide sukses/error, klik tembus.
- `backend/sysinfo`: pengukuran CPU/memori.
- `app_test.go`: fallback shortcut saat shortcut diinginkan dipakai proses lain, SaveConfig mengganti hotkey + persistensi (termasuk `showIndicator`), validasi shortcut, pemetaan teks indikator untuk setiap state.
- `backend/logging`: penulisan log.

Panduan manual lengkap dengan skrip ucapan Bahasa Indonesia ada di
**[docs/MANUAL_TESTING.md](docs/MANUAL_TESTING.md)**.

## Performa (diukur di mesin ini)

Mesin: AMD Ryzen 5 5500, 16 GB RAM, Windows 11 Pro x64.

| Metrik | Hasil |
|---|---:|
| Load model (sekali) | 163 ms (test), 186–256 ms (aplikasi) |
| Streaming 5,64 dtk audio | 1.053 ms (5,4× real-time) |
| Second pass 5,64 dtk audio | 111 ms (±50,8× real-time) |
| CPU idle | 0,000% (6 dtk, di bawah resolusi timer) |
| Working set idle | 84,6 MB |
| Unduh + ekstrak + muat pertama kali | 4.609 ms |

Detail dan metodologi: **[docs/PERFORMANCE.md](docs/PERFORMANCE.md)**.

## Batasan yang diketahui

- **Tidak ada mikrofon fisik di mesin pengembangan.** Audio capture diuji pada endpoint
  WASAPI nyata (default dan dua perangkat lain) dan transkripsi Indonesia diuji dengan file
  WAV melalui runtime TinyASR asli serta service dikte asli. Uji akhir "ucapkan lalu
  tempel ke Notepad" dengan suara manusia nyata belum dapat dilakukan di mesin ini dan
  harus dijalankan manual sesuai `docs/MANUAL_TESTING.md` (skrip F1–F7).
- **Akurasi model:** pada audio uji, "TinyType" dikenali sebagai "Tini Type". Ini keterbatasan
  model TinyASR, bukan penggantian model. TinyType tidak memiliki fallback ke ASR lain.
- **Bahasa:** hanya `id` (default) dan `ms` dari model `id-ms.tzf`. Deteksi bahasa otomatis
  (tinylid) tidak diaktifkan.
- **Pemulihan clipboard** hanya untuk teks (`CF_UNICODETEXT`). Gambar/format lain yang
  sebelumnya ada di clipboard akan diganti oleh teks transkrip.
- **Aplikasi elevasi Administrator:** input sintetis tidak dapat dikirim ke aplikasi yang
  berjalan pada integritas lebih tinggi; TinyType mendeteksi dan memakai fallback clipboard.
- **Log** tidak berisi audio/transkrip. Riwayat transkrip disimpan lokal di
  `%LOCALAPPDATA%\TinyType\history.json` dan dapat dihapus dari UI.
- **Tray:** Wails v2.16 tidak menyediakan API tray, sehingga tray diimplementasikan sendiri
  dengan Win32 `Shell_NotifyIcon` di `backend/tray`.
- **Peringatan build:** linker MinGW menampilkan `.rsrc merge failure: multiple non-default manifests`;
  build tetap sukses dan executable berjalan (ikon serta manifest terpasang).
- **Dikte sangat panjang:** seluruh rekaman float32 ditahan di memori sampai second pass selesai
  (±3,8 MB per menit audio), di samping buffer internal TinyASR yang terbatas.
- Shortcut modern seperti `Win + ...` dapat ditolak Windows jika sudah dipakai sistem; UI akan
  menampilkan pesan penolakan.
- `TinyType.exe` belum ditandatangani secara digital (code signing), sehingga Windows SmartScreen
  dapat menampilkan peringatan "Unknown publisher" saat pertama kali dijalankan.

## Privasi

- Tidak ada API cloud, layanan transkripsi eksternal, atau telemetry.
- Audio hanya diproses di memori; tidak pernah ditulis ke disk.
- Riwayat dan pengaturan disimpan lokal di `%LOCALAPPDATA%\TinyType`.
- Satu-satunya akses jaringan adalah unduhan model resmi saat file model belum tersedia.

## Lisensi & atribusi

- TinyASR runtime dan model: **Apache License 2.0** —
  <https://github.com/dkaraush/tinyasr> dan
  <https://huggingface.co/TelegramMessenger/TinyASR>.
- Silero VAD: MIT.
- Detail lengkap: [docs/THIRD_PARTY_NOTICES.md](docs/THIRD_PARTY_NOTICES.md) dan
  `third_party/tinyasr/LICENSE`.
