# Pengukuran performa TinyType

Semua angka di bawah diukur di mesin yang sama dengan target perangkat, bukan
estimasi teoretis.

## Perangkat dan perangkat lunak uji

| Komponen | Nilai |
|---|---|
| CPU | AMD Ryzen 5 5500, 6 core / 12 thread |
| RAM | 15,8 GB |
| GPU | tidak dipakai (inferensi CPU) |
| OS | Windows 11 Pro 64-bit, versi 10.0.26200 |
| Go | 1.26.4 |
| Rust | 1.99.0, target `x86_64-pc-windows-gnu` |
| GCC | MinGW-w64 UCRT 16.2.0 |
| Wails CLI | v2.16.0 |
| Node / npm | v24.22.1 / 11.19.1 |
| TinyASR | C API versi 10, commit `82df8aaa266baacd80f54f80459028dd24e55b31` |

Thread inferensi TinyASR: 4 (`min(NumCPU, 4)`).

## 1. Pemuatan model (sekali saat startup)

| Pengukuran | Hasil |
|---|---:|
| `TestRealIndonesianStreamingAndFullPass`: `Engine.Load` | **163 ms** |
| Log aplikasi `TinyType.exe` saat startup (beberapa kali) | **186–256 ms** (186, 196, 227, 228, 247, 256 ms) |
| Model yang dimuat | `id-ms.tzf` (37.020.915 byte), `silero_vad.onnx` (2.204.103 byte), `tinypar.tpar` (809.036 byte) |

Model tidak dimuat ulang per rekaman. `Engine.Load` hanya dipanggil sekali;
`TestTranscribeEmptyAudioIsEmpty` dan alur dikte berikutnya memakai model yang
sama.

## 2. Streaming (pratinjau langsung)

Audio uji: `testdata/indonesian_sample_16k.wav`, **5,64 detik**, 16 kHz mono.

| Metrik | Hasil |
|---|---:|
| Waktu proses kumulatif streaming (`tinyasr_session_*`, chunk 320 ms) | **1.053 ms** |
| Rasio terhadap durasi audio | **5,4× real-time** |
| Partial terlihat sebelum stop | ya (`sawPartial=true`) |
| Output streaming | `Halo, ini percobaan menggunakan aplikasi Tini Type untuk mengetik menggunakan suara.` |

Catatan: streaming yang dites mencakup re-decode internal TinyASR. Partial
pertama bisa salah (contoh di test pipeline: `"Halo, eh, you can you."` setelah
±1 detik audio) dan tidak pernah ditempelkan ke aplikasi lain.

## 3. Second pass (hasil final)

| Metrik | Hasil |
|---|---:|
| Waktu `Engine.Transcribe` (`tinyasr_file_*`, beam default 4) | **111 ms** |
| Rasio terhadap durasi audio | **±50,8× real-time** |
| Jumlah kata | 11 |
| Output final | `Halo, ini percobaan menggunakan aplikasi Tini Type untuk mengetik menggunakan suara.` |

Pada test pipeline lengkap (`TestRealTinyASRThroughDictationPipeline`), waktu
total dari `Start` sampai final ditempelkan (termasuk feed audio 100 ms dan
transisi state) adalah **1.181 ms** untuk audio 5,64 detik.

## 4. Penggunaan CPU dan memori

Diukur pada `build/bin/TinyType.exe` setelah model siap, jendela utama
terbuka, selama 6 detik idle:

| Metrik | Hasil |
|---|---:|
| CPU idle | **0,000%** (delta `TotalProcessorTime` 0 ms dalam 6.008 ms; di bawah resolusi timer) |
| Working set | **84,6 MB** |
| Private memory | **104,7 MB** |
| Thread | 26 |
| Handle | 436 |

Angka ini diukur pada build final yang sudah menyertakan ikon tray TinyType dan
pil indikator background.

Angka ini sesuai dengan perkiraan upstream "around 100–120 MiB in RAM" untuk
model TinyASR (model card/README), ditambah overhead Wails/WebView2 dan Go
runtime.

## 5. Aplikasi dan paket

| Item | Ukuran |
|---|---:|
| `TinyType.exe` | 14.400.512 byte (13,7 MiB) |
| Model diekstrak (3 file) | 40.034.054 byte (38,2 MiB) |
| Unduhan model (3 file `.gz`) | 33.959.423 byte (32,4 MiB) |
| Waktu unduh + ekstrak + muat pertama kali (dari log aplikasi) | **4.609 ms** (jaringan pada saat pengujian) |

Frontend production (Vite): JavaScript ±256 kB (79,5 kB gzip), CSS ±40 kB
(12,3 kB gzip), ditambah font lokal Manrope dan JetBrains Mono.

## 6. Akurasi

- Uji audio Indonesia 5,64 detik: semua kata umum benar; nama produk
  `TinyType` dikenali sebagai `Tini Type` (bukan bug integrasi).
- Model card TinyASR untuk bahasa Indonesia: FLEURS WER/CER **5,9 / 1,9**;
  Common Voice 17 **6,3 / 2,3**.
- Angka WER di atas berasal dari upstream dan tidak diverifikasi ulang oleh
  TinyType karena tidak ada dataset berlabel lengkap di repo ini.

## 7. Yang belum diukur

- Dikte lebih dari beberapa menit (upstream menyebut memori audio konstan
  ±2–3 MiB untuk `tinyasr_file_*`, tetapi TinyType menyimpan seluruh rekaman
  float32 di memori sampai second pass selesai: ±3,8 MB per menit).
- Penggunaan CPU rata-rata saat berbicara terus-menerus lebih dari 10 detik.
- Akurasi dengan mikrofon fisik dan kebisingan latar nyata (mesin uji tidak
  memiliki mikrofon fisik yang menghasilkan suara manusia).
