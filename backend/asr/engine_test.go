package asr

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tinytype/backend/transcript"
)

func repoModelsDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "models")
	if _, err := os.Stat(filepath.Join(dir, "id-ms.tzf")); err != nil {
		t.Skipf("model TinyASR tidak tersedia di %s: %v", dir, err)
	}
	return dir
}

func modelPaths(dir string) Paths {
	return Paths{
		ASR:  filepath.Join(dir, "id-ms.tzf"),
		VAD:  filepath.Join(dir, "silero_vad.onnx"),
		Para: filepath.Join(dir, "tinypar.tpar"),
	}
}

// readSampleWAV reads testdata/indonesian_sample_16k.wav: 16 kHz, mono,
// 16-bit PCM, and converts it to float32 in [-1, 1].
func readSampleWAV(t *testing.T) []float32 {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "indonesian_sample_16k.wav")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("audio uji tidak tersedia: %v", err)
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		t.Fatal("bukan file WAV yang valid")
	}
	off := 12
	var pcm []byte
	var channels, rate, bits uint16
	for off+8 <= len(data) {
		id := string(data[off : off+4])
		size := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		body := data[off+8 : off+8+size]
		switch id {
		case "fmt ":
			channels = binary.LittleEndian.Uint16(body[2:4])
			rate = binary.LittleEndian.Uint16(body[4:6])
			bits = binary.LittleEndian.Uint16(body[14:16])
		case "data":
			pcm = body
		}
		off += 8 + size + (size & 1)
	}
	if channels != 1 || rate != SampleRate || bits != 16 {
		t.Fatalf("format audio uji tidak sesuai: channels=%d rate=%d bits=%d", channels, rate, bits)
	}
	out := make([]float32, len(pcm)/2)
	for i := range out {
		s := int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		out[i] = float32(s) / 32768.0
	}
	return out
}

func TestVersionIsTen(t *testing.T) {
	if v := Version(); v != 10 {
		t.Fatalf("tinyasr_version() = %d, want 10", v)
	}
}

func TestLoadFailureReportsMissingFile(t *testing.T) {
	var e Engine
	err := e.Load(Paths{ASR: filepath.Join(t.TempDir(), "missing.tzf"), VAD: filepath.Join(t.TempDir(), "missing.onnx")})
	if err == nil {
		t.Fatal("expected missing model error")
	}
	if !strings.Contains(err.Error(), "tidak ditemukan") {
		t.Fatalf("unexpected error: %v", err)
	}
	if e.Loaded() {
		t.Fatal("engine must not be loaded after failure")
	}
}

func TestRealIndonesianStreamingAndFullPass(t *testing.T) {
	dir := repoModelsDir(t)
	pcm := readSampleWAV(t)
	var e Engine
	loadStart := time.Now()
	if err := e.Load(modelPaths(dir)); err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Logf("model load: %d ms", time.Since(loadStart).Milliseconds())
	defer e.Close()

	// Session setup must reject a language this model does not have.
	if _, err := e.NewSession("en"); err == nil {
		t.Fatal("expected error for language not present in id-ms model")
	}

	sess, err := e.NewSession("id")
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	var acc transcript.Accumulator
	sawPartial := false
	streamStart := time.Now()
	const chunk = SampleRate * 320 / 1000 // 320 ms, the runtime's native chunk
	for off := 0; off < len(pcm); off += chunk {
		end := off + chunk
		if end > len(pcm) {
			end = len(pcm)
		}
		raw, err := sess.Push(pcm[off:end])
		if err != nil {
			t.Fatalf("Push: %v", err)
		}
		if err := acc.ApplyJSON(raw); err != nil {
			t.Fatalf("ApplyJSON: %v", err)
		}
		if acc.Snapshot().Partial != "" {
			sawPartial = true
		}
	}
	raw, err := sess.Finish()
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if err := acc.ApplyJSON(raw); err != nil {
		t.Fatalf("ApplyJSON finish: %v", err)
	}
	sess.Close()
	streamElapsed := time.Since(streamStart)
	live := acc.Snapshot()
	t.Logf("streaming: %q (audio %.2fs, processed in %d ms, sawPartial=%v)", live.Text, float64(len(pcm))/SampleRate, streamElapsed.Milliseconds(), sawPartial)
	if !sawPartial {
		t.Fatal("expected at least one interim partial event")
	}
	if live.Committed == "" {
		t.Fatal("expected committed words after session finish")
	}
	for _, want := range []string{"Halo", "percobaan", "menggunakan", "aplikasi", "mengetik", "suara"} {
		if !strings.Contains(live.Text, want) {
			t.Fatalf("streaming transcript %q missing %q", live.Text, want)
		}
	}

	fullStart := time.Now()
	final, words, err := e.Transcribe(pcm, "id")
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	fullElapsed := time.Since(fullStart)
	t.Logf("second pass: %q (audio %.2fs, decoded in %d ms, %d words)", final, float64(len(pcm))/SampleRate, fullElapsed.Milliseconds(), len(words))
	if len(words) == 0 {
		t.Fatal("second pass returned no words")
	}
	for _, want := range []string{"Halo", "ini", "percobaan", "menggunakan", "aplikasi", "untuk", "mengetik", "suara"} {
		if !strings.Contains(strings.ToLower(final), strings.ToLower(want)) {
			t.Fatalf("final transcript %q missing %q", final, want)
		}
	}
	if strings.TrimSpace(final) == "" {
		t.Fatal("empty final transcript")
	}
	t.Logf("final: %s", final)
}

func TestTranscribeEmptyAudioIsEmpty(t *testing.T) {
	dir := repoModelsDir(t)
	var e Engine
	if err := e.Load(modelPaths(dir)); err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer e.Close()
	final, words, err := e.Transcribe(nil, "id")
	if err != nil || final != "" || len(words) != 0 {
		t.Fatalf("empty audio: final=%q words=%d err=%v", final, len(words), err)
	}
}
