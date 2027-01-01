# Third-party notices

TinyType adalah aplikasi yang berdiri di atas karya pihak ketiga berikut.

## TinyASR (runtime + model)

- Proyek: <https://github.com/dkaraush/tinyasr>
- Model: <https://huggingface.co/TelegramMessenger/TinyASR>
- Lisensi: **Apache License 2.0** (runtime, model terkuantisasi `models/*.tzf`,
  checkpoint float32, dan model pembantu yang disertakan upstream).
- Lisensi lengkap: `third_party/tinyasr/LICENSE` dan
  `third_party/tinyasr/prebuilt/windows-x64/LICENSE`.
- Model dilatih terutama dari **YODAS v3** (ESPnet, CC BY 3.0),
  <https://huggingface.co/datasets/espnet/yodas3>.

## Silero VAD

- Model `silero_vad.onnx` didistribusikan bersama TinyASR.
- Lisensi: **MIT** — <https://github.com/snakers4/silero-vad>

## miniaudio (melalui github.com/gen2brain/malgo)

- <https://github.com/mackron/miniaudio> — public domain / MIT No Attribution.
- Binding Go: <https://github.com/gen2brain/malgo> (MIT).

## Wails v2

- <https://github.com/wailsapp/wails> — MIT License.
- Termasuk dependensi tidak langsung yang tercatat di `go.sum`.

## Frontend

- React, React DOM — MIT.
- Vite — MIT.
- Tailwind CSS — MIT.
- Radix UI (`@radix-ui/react-switch`, `@radix-ui/react-slot`) — MIT.
- Lucide Icons — ISC.
- Manrope dan JetBrains Mono (melalui `@fontsource-variable/*`) — SIL Open Font License 1.1.
- class-variance-authority, clsx, tailwind-merge — MIT.

## Audio uji (hanya untuk automated test, bukan bagian aplikasi)

- `testdata/indonesian_sample_16k.mp3` dibuat dengan Microsoft Edge TTS
  (`id-ID-ArdiNeural`) dan dikonversi menjadi WAV 16 kHz mono 16-bit
  (`testdata/indonesian_sample_16k.wav`) menggunakan Python `soundfile` +
  `scipy`. File ini tidak disertakan di dalam `TinyType.exe` dan tidak
  digunakan saat aplikasi berjalan.
