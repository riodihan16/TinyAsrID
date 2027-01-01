# Changelog

Semua perubahan penting TinyType dicatat di sini.

## [1.0.0] — 2027-01-02

### Ditambahkan

- Aplikasi desktop Windows **TinyType** berbasis **Wails v2 + Go** dengan frontend **React + TypeScript + Vite + Tailwind CSS**.
- Integrasi **TinyASR native C API** (Rust static library, target `x86_64-pc-windows-gnu`) untuk pengenalan suara Bahasa Indonesia (`id`) dan Melayu (`ms`) dari model resmi `id-ms.tzf`.
- Streaming langsung (`tinyasr_session_*`) untuk pratinjau dan **second pass full-context** (`tinyasr_file_*`) untuk hasil final.
- Silero VAD (`silero_vad.onnx`) dan pemformatan paragraf opsional (`tinypar.tpar`).
- Capture mikrofon **16 kHz, mono, float32** melalui WASAPI (miniaudio/malgo), pemilihan perangkat, gain masukan, dan deteksi tidak ada sinyal audio.
- Injeksi teks final via clipboard + `SendInput` `Ctrl+V`, pemulihan clipboard, fallback clipboard saat target hilang/elevasi Administrator, dan validasi target window.
- Shortcut global **Ctrl + Space** yang dapat dikustomisasi lewat recorder, validasi, deteksi konflik, fallback, restore default, `MOD_NOREPEAT`, dan persistensi.
- **System tray native** (`Shell_NotifyIcon`) dengan menu Buka, Mulai/Hentikan Dikte, dan Keluar.
- **Indikator aktif di background**: pil *always-on-top*, *click-through*, tidak merebut fokus, menampilkan status mendengarkan/memproses/selesai/gagal meskipun jendela utama tersembunyi. Dapat dimatikan lewat `showIndicator`.
- Pengaturan persisten: mikrofon, bahasa, shortcut, mulai diminimalkan, startup Windows (HKCU Run), pemulihan clipboard, indikator mengambang, gain.
- Riwayat lokal 50 entri dan log lokal tanpa audio mentah/isi transkrip.
- Unduhan model otomatis saat pertama kali dijalankan dengan verifikasi SHA-256 dan ukuran.
- Skrip build `scripts/build.ps1`, `scripts/build-tinyasr.ps1`, dan `scripts/fetch-models.ps1`.

### Diperbaiki

- **Ikon tray tidak dikenali sebagai TinyType**: sebelumnya memakai ikon aplikasi generik Windows (`IDI_APPLICATION`). Sekarang ikon TinyType diekstrak dari resource executable, sehingga tampil sebagai ikon mikrofon hijau limau di area *hidden icons*.
- **Ikon tray hilang setelah Explorer restart**: ikon sekarang didaftarkan ulang saat menerima pesan `TaskbarCreated`.
- **Tooltip dan menu tray tidak mengikuti status**: sekarang mengikuti state Siap, Mendengarkan, Memproses, Selesai, dan Kesalahan.
- **Race pada perubahan shortcut global**: thread message loop lama meninggalkan `WM_QUIT` yang tidak dikonsumsi sehingga manager baru pada thread OS yang sama bisa berhenti seketika. Loop sekarang keluar langsung tanpa `PostQuitMessage`, dan `Update`/`Stop` memiliki timeout.
- **Race fokus saat injeksi `Ctrl+V`**: `AttachThreadInput`/`SetFocus` sekarang berjalan pada OS thread yang terkunci (`runtime.LockOSThread`), dan fokus dikembalikan ke child control yang terekam sebelum paste.
- **Ukuran `tinypar.tpar` di manifest model** yang tertukar antara ukuran terkompresi dan hasil ekstrak sehingga unduhan pertama kali gagal diverifikasi; sudah dikoreksi dan diuji dengan unduhan nyata dari Hugging Face.

### Diverifikasi

- `go test ./... -count=1` lulus untuk semua paket.
- `npm test` (13 test Vitest), `npm run typecheck`, dan `npm run build` lulus.
- Uji nyata di Windows 11 x64 (Ryzen 5 5500): load model, streaming, second pass audio Indonesia, capture mikrofon, clipboard, `SendInput` `Ctrl+V`, `RegisterHotKey`, tray, indikator, auto-download model, dan aplikasi `TinyType.exe` hasil build.
