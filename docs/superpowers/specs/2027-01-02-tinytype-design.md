# TinyType — desain implementasi (2027-01-02)

## Maksud dan alasan

TinyType adalah alternatif keyboard untuk mengetik dengan suara di Windows.
Pengguna fokus ke kolom teks aplikasi apa pun, menekan satu shortcut global,
berbicara dalam Bahasa Indonesia, menekan shortcut lagi, dan teks final muncul
di kolom tersebut. Semua pengenalan suara berjalan lokal dengan TinyASR.

## Tujuan

- Dikte toggle dengan shortcut global yang dapat dikustomisasi dan persisten.
- Pratinjau langsung di UI TinyType tanpa pernah mengetik teks sementara ke
  aplikasi lain.
- Injeksi teks final yang andal ke jendela yang menjadi target saat dikte
  dimulai, dengan pemulihan clipboard dan fallback salin.
- Tidak ada cloud, API eksternal, atau telemetri.
- Berjalan sebagai `TinyType.exe` produksi tanpa dev server.

## Non-goals

- Bukan pengganti model ASR: hanya bahasa yang tersedia di paket resmi
  `id-ms.tzf` (`id`, `ms`); tidak ada Whisper/Vosk/Windows Speech.
- Tidak ada deteksi bahasa otomatis (tinylid) pada versi ini.
- Tidak ada sinkronisasi cloud atau akun pengguna.
- Tidak ada instalasi driver audio virtual.

## Anti-goals (dianggap gagal bila terjadi)

- Teks parsial/sementara terketik berulang kali ke aplikasi tujuan.
- Teks final hilang diam-diam ketika injeksi gagal.
- Shortcut yang gagal didaftarkan membuat aplikasi tanpa cara aktivasi.
- Model diunduh ulang setiap rekaman atau dibundel tanpa alasan kuat ke dalam
  executable.
- Mengganti TinyASR dengan model lain.

## Batasan yang ditetapkan pengguna

- Windows 10/11 x64; Go, Wails v2, React, TypeScript, Vite, Tailwind CSS,
  shadcn/ui, Lucide.
- TinyASR resmi (Rust/C API atau WASM resmi).
- Injeksi langsung via clipboard + SendInput.
- Audio mono, sample rate/PCM sesuai runtime resmi (16 kHz float32).
- Shortcut default `Ctrl + Space`, tetapi harus sepenuhnya dapat diubah.
- UI berbahasa Indonesia, tema gelap, minimal, modern.

## Keputusan implementasi

1. **Runtime native, bukan WASM.** C API TinyASR ditautkan lewat cgo dari
   `libtinyasr.a` yang dibangun dengan target Rust `x86_64-pc-windows-gnu`.
   Target MSVC menghasilkan `tinyasr.lib` yang tidak dapat ditautkan MinGW.
2. **Dua jalur inferensi.** `tinyasr_session_*` untuk pratinjau streaming;
   `tinyasr_file_*` untuk second pass final. Hanya output `tinyasr_file_*`
   yang dikirim ke injektor. Ini juga menghindari halusinasi `session_finish`
   pada audio hening yang teramati saat verifikasi.
3. **State machine** di `backend/dictation`: `loading → idle → listening →
   processing → success|error`. `Toggle` mengabaikan aktivasi berulang saat
   `loading`/`processing`.
4. **Dua state transkrip** di `backend/transcript`: kata `commit` dan
   `partial` digabung berdasarkan kontrak `join`; `replace` mengganti seluruh
   commit. Snapshot `Preview` membedakan `Committed` dan `Partial`.
5. **Shortcut global** memakai `RegisterHotKey`/`UnregisterHotKey` dengan
   `MOD_NOREPEAT` pada thread khusus yang terkunci (`runtime.LockOSThread`).
   Perubahan shortcut dilakukan di thread yang sama lewat `PostThreadMessage`.
   Jangan memanggil `PostQuitMessage` saat stop: pesan `WM_QUIT` yang tidak
   dikonsumsi dapat terbaca oleh manager berikutnya yang memakai ulang thread
   OS yang sama.
6. **Fallback shortcut** saat startup: jika kombinasi tersimpan gagal, coba
   `Ctrl+Space`, lalu beberapa kombinasi lain, tanpa menimpa konfigurasi.
7. **Injeksi** mengingat HWND top-level, PID, dan child control yang fokus
   (`GetGUIThreadInfo`). Saat paste: validasi HWND/PID, deteksi target elevasi
   (UIPI), simpan clipboard teks, tulis transkrip, aktifkan target, pulihkan
   fokus child dengan thread terkunci, kirim `Ctrl+V` via `SendInput`, lalu
   pulihkan clipboard hanya jika belum diubah pihak lain.
8. **Tray native** dengan `Shell_NotifyIcon` karena Wails v2.16 tidak
   menyediakan tray.
9. **Audio capture** memakai miniaudio/WASAPI (`gen2brain/malgo`) yang
   dinegosiasikan ke 16 kHz mono float32, dengan gain dan buffer channel
   non-blocking.
10. **Model eksternal**: cari di `TINYTYPE_MODELS_DIR`, `<exe>/models`,
    `<cwd>/models`, `%LOCALAPPDATA%\TinyType\models`; unduh dari Hugging Face
    dengan verifikasi SHA-256 dan ukuran bila belum ada.
11. **Tray & jendela**: `HideWindowOnClose` + `StartHidden` mengikuti config;
    `SingleInstanceLock` mencegah dua instance. Ikon tray diambil dari resource
    ikon executable TinyType (bukan ikon generik Windows) dan didaftarkan ulang
    saat Explorer restart lewat `TaskbarCreated`.
12. **Indikator background**: package `backend/indicator` menampilkan pil GDI
    always-on-top dengan `WS_EX_NOACTIVATE | WS_EX_TRANSPARENT |
    WS_EX_TOOLWINDOW | WS_EX_TOPMOST` untuk state `listening`, `processing`,
    `success` (auto-hide 2,2 dtk), dan `error` (auto-hide 3,6 dtk). Dikendalikan
    oleh `config.ShowIndicator` (default `true`). Tooltip dan menu tray membaca
    state yang sama sehingga tetap akurat ketika indikator dimatikan.

## Yang diputuskan sendiri oleh builder

- Nama event Wails (`dictation:state`, `dictation:preview`,
  `dictation:final`, `dictation:level`, `model:status`, `hotkey:state`,
  `history:changed`).
- Daftar fallback shortcut.
- Batas riwayat 50 entri, rotasi log 5 MB, retry clipboard 60×10 ms, timeout
  update shortcut 3 detik, batas gain 0,25×–3,00×.
- Skema visual gelap dengan aksen hijau sinyal `#c8f751`.

## Yang tersisa untuk builder

Tidak ada keputusan produk yang belum diambil. Pengujian yang memerlukan
mikrofon fisik, sesi UAC untuk aplikasi Administrator, dan klik tray nyata tetap
menjadi verifikasi manual (lihat `docs/MANUAL_TESTING.md`).
