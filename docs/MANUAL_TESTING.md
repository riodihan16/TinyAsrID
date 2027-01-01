# Panduan Pengujian Manual TinyType

Panduan ini untuk verifikasi di PC Windows 10/11 x64 dengan mikrofon fisik.
Status otomatis di mesin pengembangan dijelaskan di bagian akhir.

## Persiapan

1. Pastikan folder berisi:
   - `TinyType.exe`
   - `models\id-ms.tzf`
   - `models\silero_vad.onnx`
   - `models\tinypar.tpar` (opsional, untuk paragraf)
2. Buka **Notepad** dan siapkan dokumen kosong.
3. Jalankan `TinyType.exe`. Jendela utama menampilkan "Siap digunakan".
4. Pastikan ikon TinyType muncul di area notifikasi (system tray).
5. Uji mikrofon di Windows: **Pengaturan → Privasi & keamanan → Mikrofon** →
   izinkan aplikasi desktop mengakses mikrofon.

## A. Alur utama: bicara lalu tempel ke Notepad

| Langkah | Aksi | Hasil yang diharapkan |
|---|---|---|
| A1 | Klik area teks Notepad sehingga kursor berkedip di Notepad | Notepad adalah jendela foreground |
| A2 | Tekan `Ctrl + Space` | TinyType mulai mendengarkan. **Fokus tetap di Notepad**; jendela TinyType tidak merebut fokus. Ikon tray berubah menjadi "Mendengarkan" |
| A3 | Ucapkan: "Halo, ini percobaan menggunakan aplikasi TinyType untuk mengetik menggunakan suara." | Teks sementara muncul di jendela TinyType (jika terlihat) dan berubah-ubah. **Belum ada teks yang diketik ke Notepad** |
| A4 | Tekan `Ctrl + Space` lagi | Status menjadi "Memproses transkripsi...", lalu "Transkripsi selesai" |
| A5 | Lihat Notepad | Teks final muncul **satu kali** di posisi kursor, lengkap dengan tanda baca |
| A6 | Periksa riwayat TinyType | Satu entri baru berstatus "Ditempel" |

Kriteria lulus:
- Tidak ada kata yang terduplikasi.
- Teks sementara (partial) yang salah tidak pernah muncul di Notepad.
- Status kembali ke idle/success dan tombol mikrofon dapat dipakai lagi untuk
  dikte berikutnya.

## B. Shortcut global kustom

### B1. Merekam shortcut baru

1. Buka **Pengaturan** (ikon gerigi) → panel **Shortcut Global**.
2. Klik **Ubah Shortcut**. Pastikan muncul "Tekan kombinasi tombol yang
   diinginkan..." dan status aktif berubah menjadi "Tidak ada shortcut global
   yang aktif" selama perekaman (shortcut lama ditangguhkan).
3. Tekan `Alt + Shift + A`.
4. Pastikan panel menampilkan keycap `Alt + Shift + A`.
5. Klik **Simpan Shortcut**. Pastikan tidak ada pesan error dan shortcut aktif
   berubah menjadi `Alt + Shift + A`.
6. Kembali ke Notepad, tekan `Alt + Shift + A`, ucapkan sesuatu, tekan
   `Alt + Shift + A` lagi → teks harus ditempel.
7. Tekan `Ctrl + Space` → **tidak boleh** memulai dikte karena sudah diganti.
8. Tutup TinyType (gunakan tray → **Keluar**), jalankan lagi, lalu tekan
   `Alt + Shift + A` → shortcut kustom harus tetap berfungsi (persistensi).

### B2. Kembalikan default

1. Pengaturan → **Kembalikan Default**.
2. Shortcut aktif kembali `Ctrl + Space`.
3. Uji `Ctrl + Space` di Notepad.

### B3. Validasi input recorder

- Hanya menekan `Ctrl` lalu melepas → belum ada kombinasi yang terekam;
  tombol **Simpan Shortcut** tetap nonaktif.
- Menekan `D` tanpa modifier → muncul pesan "Tambahkan minimal satu modifier:
  Ctrl, Alt, Shift, atau Win." dan tidak ada kombinasi terekam.
- Merekam `Ctrl + Shift + D`, `Alt + Shift + A`, `Ctrl + F8`,
  `Ctrl + Alt + Page Up`, `Ctrl + Shift + ←` → semuanya harus tampil dan dapat
  disimpan.
- `Esc` tanpa modifier → membatalkan perekaman dan mengaktifkan kembali
  shortcut sebelumnya.
- Klik **Batal** → sama: shortcut lama aktif kembali.
- Tutup halaman Pengaturan saat recorder terbuka → shortcut lama harus aktif
  kembali (cleanup on unmount).

### B4. Konflik shortcut

Shortcut yang sudah dipakai aplikasi lain harus ditolak dengan pesan jelas dan
shortcut lama tetap aktif. Untuk membuat shortcut bentrok secara sengaja, jalankan
PowerShell ini di jendela terpisah **sebelum** merekam shortcut:

```powershell
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class HoldKey {
  [DllImport("user32.dll")] public static extern bool RegisterHotKey(IntPtr hWnd, int id, uint fsModifiers, uint vk);
}
"@
# Ctrl+Alt+Shift+F: MOD_ALT(1) | MOD_CONTROL(2) | MOD_SHIFT(4) = 7, VK_F = 0x46
[HoldKey]::RegisterHotKey([IntPtr]::Zero, 1, 7, 0x46)
Start-Sleep -Seconds 180
```

1. Di recorder TinyType, tekan `Ctrl + Alt + Shift + F`.
2. Klik **Simpan Shortcut**.
3. Harapkan pesan error yang menyebut shortcut "sudah digunakan oleh aplikasi
   lain" (atau pesan penolakan Windows lain yang jelas).
4. Klik **Batal** → shortcut sebelumnya harus tetap berfungsi.
5. Hentikan jendela PowerShell (tutup atau `Ctrl+C`).

### B5. Anti-repeat dan transisi

- Tahan `Ctrl + Space` selama ±1 detik lalu lepas: dikte harus mulai **sekali**
  saja, bukan berkedip start/stop berulang. Ini dijamin `MOD_NOREPEAT` dan
  guard state.
- Saat state "Memproses transkripsi...", tekan shortcut beberapa kali → harus
  diabaikan; hasil akhir tetap ditempel sekali.
- Tekan shortcut sangat cepat dua kali saat idle → hanya satu sesi yang
  dibuat.

### B6. Tray dan minimize

0. Sebelum mulai: buka panah `^` di taskbar (area *hidden icons*). Pastikan
   terdapat item dengan **ikon mikrofon hijau limau TinyType** (bukan ikon
   jendela generik Windows). Arahkan kursor ke ikon → tooltip
   `TinyType — Siap`. Jika belum terlihat, aktifkan di **Windows Settings →
   Personalization → Taskbar → Other system tray icons → TinyType → On**.
1. Saat idle, tekan `X` pada jendela utama → jendela hilang, proses tetap
   berjalan, ikon tray tetap ada.
2. Tekan `Ctrl + Space`, ucapkan sesuatu, lalu hentikan → harus tetap bekerja
   saat jendela tersembunyi. Saat mendengarkan, tooltip tray berubah menjadi
   `TinyType — Mendengarkan... (tekan shortcut untuk selesai)` dan pil indikator
   muncul (lihat B8).
3. Klik ganda ikon tray → jendela muncul kembali.
4. Klik kanan ikon tray → menu berisi **Buka TinyType**, **Mulai Dikte** atau
   **Hentikan Dikte** (sesuai state; saat memproses item menjadi
   "Memproses transkripsi..." dan tidak aktif), dan **Keluar**.
5. Klik **Mulai Dikte** dari menu tray → dikte mulai. Klik lagi item berubah
   menjadi **Hentikan Dikte**.
6. Klik **Keluar** → proses TinyType berakhir dan ikon tray hilang. Tidak ada
   proses `TinyType.exe` tersisa di Task Manager.
7. Opsional (restart Explorer): restart `explorer.exe` lewat Task Manager saat
   TinyType berjalan → ikon tray harus muncul kembali (pesan `TaskbarCreated`).

### B7. Mulai diminimalkan dan startup Windows

- Aktifkan **Mulai diminimalkan ke tray** → simpan → tutup dan buka lagi
  TinyType → jendela utama tidak muncul, hanya ikon tray, dan shortcut tetap
  berfungsi. Hal ini diatur oleh `startMinimized` di `config.json`.
- Aktifkan **Jalankan otomatis saat Windows menyala** → simpan → periksa:
  ```powershell
  Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name TinyType
  ```
  Nilai harus berisi path `"…\TinyType.exe"`. Nonaktifkan lalu simpan → nilai
  harus hilang. (Tidak memerlukan hak administrator.)

### B8. Indikator aktif saat berjalan di background

1. Pastikan jendela utama TinyType ditutup ke tray (klik `X`) atau aplikasi
   dimulai dengan **Mulai diminimalkan ke tray**.
2. Fokuskan kursor ke Notepad, tekan `Ctrl + Space`.
3. Tanpa membuka jendela TinyType, periksa pojok kanan bawah layar (di atas
   taskbar):
   - Muncul pil gelap dengan garis aksen hijau limau di kiri.
   - Titik hijau berdenyut dengan cincin yang melebar.
   - Judul: **"TinyType mendengarkan..."**
   - Subjudul: **"Tekan Ctrl + Space untuk selesai"** (mengikuti shortcut aktif;
     jika shortcut kustom `Alt + Shift + A`, subjudul menjadi
     "Tekan Alt + Shift + A untuk selesai").
   - Tooltip ikon tray berubah menjadi state mendengarkan.
4. Periksa indikator **tidak merebut fokus**: kursor teks masih di Notepad; Anda
   masih dapat mengetik biasa ke Notepad. Klik pada area pil → klik harus tembus
   ke jendela di bawahnya (pil memakai `WS_EX_TRANSPARENT`).
5. Ucapkan kalimat, lalu tekan `Ctrl + Space` lagi:
   - Pil berubah menjadi tiga titik berwarna kuning dengan teks
     **"Memproses transkripsi..."** selama second pass berjalan.
   - Lalu pil berubah menjadi ikon centang hijau berisi
     **"Transkripsi selesai"** (atau **"Tidak ada ucapan terdeteksi"** jika
     tidak ada suara) dan hilang otomatis setelah ±2,2 detik.
6. Uji kondisi gagal: mulai dikte di Notepad, tutup Notepad sebelum menekan
   shortcut kedua, lalu berhenti. Pil dengan aksen merah
   menampilkan **"Gagal menempelkan teks"** beserta alasan singkat dan hilang
   otomatis setelah ±3,6 detik. Transkrip tetap tampil di jendela utama dan
   tersalin ke clipboard.
7. Uji pengaturan: buka **Pengaturan → Perilaku Aplikasi**, matikan
   **"Tampilkan indikator mengambang saat aktif"**, klik **Simpan Perubahan**.
   Ulangi langkah 2–5 → pil tidak muncul, tetapi ikon/tooltip tray tetap
   berubah mengikuti state. Aktifkan lagi dan simpan → pil muncul kembali.
8. Restart TinyType → status `showIndicator` harus bertahan (periksa
   `%LOCALAPPDATA%\TinyType\config.json`). Config lama tanpa field ini otomatis
   dianggap `true`.

## C. Injeksi teks dan clipboard

### C1. Pemulihan clipboard

1. Salin teks `CLIPBOARD ASLI 123` dari Notepad.
2. Fokus ke area teks Notepad (jangan menimpa teks asli; buat baris baru).
3. Dikte dengan `Ctrl + Space` → ucapkan → hentikan.
4. Teks transkrip harus ditempel ke Notepad.
5. Tempatkan kursor di baris baru, tekan `Ctrl + V` → harus muncul
   `CLIPBOARD ASLI 123` (clipboard dipulihkan).
6. Di Pengaturan, matikan **Pulihkan clipboard setelah menempel**, simpan, lalu
   ulangi langkah 1–4 → setelahnya clipboard harus berisi transkrip (tidak
   dipulihkan).

Catatan: hanya clipboard teks (`CF_UNICODETEXT`) yang dapat dipulihkan. Jika
clipboard berisi gambar atau format non-teks, TinyType akan menggantinya dengan
teks transkrip.

### C2. Jendela tujuan hilang

1. Fokus ke Notepad, tekan `Ctrl + Space`, ucapkan kalimat.
2. Sebelum menekan shortcut kedua, **tutup Notepad**.
3. Tekan shortcut kedua.
4. Harapkan:
   - TinyType menampilkan transkrip final di panel Transkrip.
   - Status error menjelaskan jendela tujuan sudah ditutup dan teks disalin ke
     clipboard.
   - Tidak ada teks yang ditempelkan ke aplikasi lain yang sekarang aktif.
   - `Ctrl + V` di aplikasi mana pun menghasilkan transkrip tersebut.

### C3. Aplikasi tujuan dijalankan sebagai Administrator (UAC)

1. Jalankan TinyType sebagai pengguna biasa.
2. Buka Notepad dengan **Run as administrator**.
3. Fokus ke Notepad admin, tekan `Ctrl + Space`, ucapkan, lalu hentikan.
4. Harapkan pesan bahwa aplikasi tujuan berjalan sebagai Administrator sehingga
   teks disalin ke clipboard (UIPI/Windows tidak mengizinkan input sintetis dari
   proses biasa ke proses elevasi yang lebih tinggi). Transkrip tetap tampil di
   TinyType.

### C4. Clipboard gagal / aplikasi sibuk (opsional)

Jika clipboard sedang dikunci aplikasi lain, TinyType menampilkan error
"gagal menyalin teks ke clipboard..." (retry Win32 hingga ±200 ms). Transkrip
tetap tampil di panel Transkrip dan dapat dipilih/disalin manual.

## D. Pengaturan lain

| Kontrol | Cara menguji | Hasil yang diharapkan |
|---|---|---|
| Perangkat masukan | Pilih mikrofon selain default, simpan, mulai dikte | Audio diambil dari perangkat itu; nama perangkat muncul di footer |
| Segarkan daftar | Klik **Segarkan daftar** | Jumlah perangkat diperbarui tanpa crash |
| Bahasa | Pilih **Bahasa Melayu**, simpan, ucapkan kalimat Melayu; lalu kembali ke **Bahasa Indonesia** | Kode `ms`/`id` diteruskan ke TinyASR (terlihat di log sebagai `lang=ms`/`lang=id`) |
| Gain masukan | Geser slider ke 2,00×, simpan, ucapkan dengan suara pelan | `gain=2.00` di log; waveform lebih sensitif; hasil tetap dibatasi [-1, 1] |
| Simpan Perubahan | Ubah sesuatu lalu klik | Pesan "Pengaturan berhasil disimpan."; perubahan bertahan setelah restart |
| Batal/Kembali | Ubah sesuatu lalu klik Kembali tanpa simpan | Perubahan non-shortcut dibuang; shortcut yang sudah tersimpan tetap |
| Simpan saat mendengarkan | Mulai dikte lalu buka Pengaturan | Tombol simpan nonaktif dan ada peringatan untuk menghentikan dikte dulu |
| Folder model / log | Klik tombol di bagian Informasi | Windows Explorer terbuka di folder yang benar |
| Hapus riwayat | Klik **Hapus riwayat** → konfirmasi | Riwayat kosong dan tetap kosong setelah restart |
| Tampilkan indikator mengambang | Matikan lalu simpan, uji dikte; aktifkan lagi | Pil indikator hilang/muncul sesuai pilihan; tooltip tray tetap berubah |

## E. Penanganan kesalahan model

### E1. Unduhan pertama kali (tanpa model)

1. Pastikan ketiga file model tidak ada di folder `models` di samping exe maupun
   di `%LOCALAPPDATA%\TinyType\models`.
2. Jalankan `TinyType.exe` dengan koneksi internet.
3. Harapkan banner "Mengunduh model TinyASR" dengan progress bar dan persentase
   (total ±32,4 MiB), lalu model siap dan status berubah menjadi "Siap
   digunakan".
4. Periksa `%LOCALAPPDATA%\TinyType\models` berisi `id-ms.tzf`,
   `silero_vad.onnx`, `tinypar.tpar` (plus file `.gz`).
5. Periksa file yang diekstrak: `id-ms.tzf` 37.020.915 byte,
   `silero_vad.onnx` 2.204.103 byte, `tinypar.tpar` 809.036 byte.

### E2. Gagal mengunduh

Matikan internet (atau gunakan firewall) lalu ulangi E1. Harapkan banner error
"Model TinyASR belum siap" dengan tombol **Coba lagi** dan **Buka folder
model**; tidak ada crash dan tidak ada ASR pengganti.

### E3. File model rusak

1. Cadangkan `models\id-ms.tzf`, lalu timpa dengan file teks sembarang.
2. Jalankan TinyType.
3. Harapkan pesan error dari TinyASR ("gagal memuat model TinyASR: ...") di
   banner model, bukan crash.
4. Kembalikan file asli dan klik **Coba lagi** atau restart.

### E4. Mikrofon ditolak / tidak tersedia

1. Matikan akses mikrofon di Pengaturan Windows atau lepas semua mikrofon.
2. Tekan `Ctrl + Space`.
3. Harapkan pesan Indonesia yang jelas (misalnya "akses mikrofon ditolak..." atau
   "mikrofon tidak ditemukan...") dan state error; tombol mikrofon dapat dicoba
   lagi setelah masalah diperbaiki.
4. Perangkat terputus saat mendengarkan: setelah ±3 detik tanpa data audio,
   pesan "Tidak ada sinyal audio dari mikrofon..." muncul; hentikan dengan
   shortcut dan periksa apakah transkrip dari audio yang sempat terekam masih
   dihasilkan.

## F. Skrip uji ucapan Bahasa Indonesia

Ucapkan kalimat berikut dengan tempo normal, jarak ±15 cm dari mikrofon. Untuk
setiap kalimat:
- mulai dengan `Ctrl + Space`;
- ucapkan kalimat lengkap;
- hentikan dengan `Ctrl + Space`;
- catat transkrip final dan apakah ada kata hilang/terduplikasi/tanda baca salah.

| # | Kategori | Kalimat yang diucapkan | Fokus pemeriksaan |
|---|---|---|---|
| F1 | Percakapan normal | "Halo, selamat pagi. Saya sedang mencoba aplikasi TinyType untuk mengetik dengan suara." | Kata umum, tanda baca, huruf kapital awal |
| F2 | Kalimat panjang | "Besok pagi saya akan berangkat ke kantor lebih awal karena harus menyelesaikan laporan proyek sebelum rapat dimulai." | Tidak ada kata terpotong di tengah; akhir kalimat tidak hilang |
| F3 | Istilah teknis Inggris | "Saya menggunakan React, TypeScript, Tailwind CSS, dan Wails untuk membangun aplikasi desktop ini." | Nama teknologi; ejaan capitalization dapat berbeda karena model |
| F4 | Angka dan tanggal | "Rapat dijadwalkan pada tanggal 17 Agustus 2026 pukul 09.30 di ruang 305 dengan anggaran 12.500.000 rupiah." | Angka, titik, tanggal; catat format yang dihasilkan model |
| F5 | Kebisingan latar | Putar musik atau nyalakan kipas, lalu ulangi F2 | VAD menyaring non-ucapan; kata kunci utama tetap dikenali |
| F6 | Jeda singkat | "Halo ... ini ... percobaan ... dengan ... jeda singkat ... di tengah kalimat." (jeda 0,5–1 detik tiap titik) | Tidak ada kata berulang karena jeda atau commit parsial |
| F7 | Ucapan berkelanjutan | Bacakan satu paragraf artikel Indonesia selama 30–60 detik tanpa berhenti, lalu hentikan | Akhir transkrip tetap ada; tidak crash; paragraf/baris baru dapat muncul setelah ±300 karakter |

Kriteria umum:
- Teks final harus muncul **tepat satu kali** di aplikasi tujuan.
- Tidak boleh ada teks parsial/sementara yang ikut terketik.
- Perbedaan ejaan nama produk atau istilah asing dicatat, bukan dianggap crash.

## G. Pemeriksaan log

Buka:

```powershell
Get-Content "$env:LOCALAPPDATA\TinyType\logs\tinytype.log" -Tail 40
```

Harapkan baris seperti:
- `TinyType 1.0.0 dimulai; data=... model=...`
- `indikator latar aktif`
- `shortcut global aktif: Ctrl + Space (diinginkan: Ctrl + Space)`
- `ikon tray aktif di shell (x,y)-(x,y)`
- `TinyASR 10 model dimuat dalam ... ms (4 threads)`
- `model TinyASR siap dalam ... ms`
- `dikte dimulai; target="..." pid=... lang=id mic="..." gain=1.00`
- `dikte dihentikan: audio=...s sampel=... drop=0`
- `dikte selesai: chars=... injected=true clipboard=true restored=true durasi=... ms`

Log **tidak boleh** berisi audio mentah atau isi transkrip. Jika rotasi terjadi,
file lama ada di `tinytype.log.old` (rotasi saat startup jika >5 MB).

## Status pengujian otomatis di mesin pengembangan

Sudah diverifikasi otomatis di mesin ini (lihat `docs/PERFORMANCE.md` dan
`docs/TINYASR_INTEGRATION.md`):
- Build & test Go: `go test ./... -count=1` lulus untuk semua paket
  (termasuk `backend/indicator`, `backend/tray`, `backend/inject`,
  `backend/keyboard`, `backend/asr`, `backend/dictation`, dan package utama).
- Frontend: `npm test` (13 test Vitest), `npm run typecheck`, dan
  `npm run build` lulus.
- UI React diuji dengan Chrome headless (Playwright) memakai mock backend:
  main screen, settings (termasuk opsi indikator mengambang), recorder
  (suspend → konflik → batal → simpan Ctrl+Shift+D → restore default), simpan
  mikrofon/gain, state listening → processing → success, copy, hapus riwayat.
- Backend native: RegisterHotKey/UnregisterHotKey, konflik antar-proses,
  fallback shortcut, penyimpanan konfigurasi, SendInput Ctrl+V nyata ke kontrol
  EDIT Win32 + pemulihan clipboard, capture audio 16 kHz mono float32,
  tray icon, download/ekstraksi model nyata dari Hugging Face, dan transkripsi
  audio Indonesia nyata melalui TinyASR + service dikte.
- `TinyType.exe` hasil build dijalankan; shortcut default dan custom
  (`Ctrl + Shift + D`) diuji dengan input keyboard sintetis; log menunjukkan
  `dikte dimulai`, `dikte dihentikan`, `dikte selesai`.
- Ikon tray baru diverifikasi terdaftar di shell (`Shell_NotifyIconGetRect`
  mengembalikan `(1668,1032)-(1700,1080)`) dan terlihat sebagai ikon mic hijau
  limau di area *hidden icons* pada tangkapan layar Windows 11.
- Indikator background diverifikasi pada `TinyType.exe`: muncul saat
  `Ctrl + Space` ditekan (pil "TinyType mendengarkan..." dengan titik berdenyut
  dan teks yang tidak tumpang tindih), berubah ke status selesai, lalu hilang
  otomatis; test paket memverifikasi `WS_EX_NOACTIVATE`, `WS_EX_TRANSPARENT`,
  `WS_EX_TOOLWINDOW`, `WS_EX_TOPMOST`, jendela indikator tidak pernah menjadi
  foreground, dan animasi berjalan.

Belum dapat diuji di mesin ini tanpa mikrofon fisik:
- Ucapan manusia langsung melalui mikrofon fisik ke Notepad (skrip F1–F7).
- Aplikasi tujuan elevasi Administrator (butuh sesi UAC interaktif).
- Interaksi tray menu dengan klik mouse nyata (tray icon dan callback sudah
  diuji di level paket; menu membutuhkan klik pengguna).

Mesin uji memiliki dua endpoint capture (kamera FHD dan Steam Streaming
Microphone) dan tidak ada sumber suara manusia; karena itu pengujian ucapan
nyata di atas tetap perlu dilakukan manual.
