package dictation

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tinytype/backend/asr"
	"tinytype/backend/config"
	"tinytype/backend/inject"
	"tinytype/backend/transcript"
)

// realASRAdapter exposes *asr.Engine through the dictation.ASR interface,
// exactly like app.go does in the shipped application.
type realASRAdapter struct{ engine *asr.Engine }

func (r *realASRAdapter) NewSession(lang string) (StreamSession, error) {
	return r.engine.NewSession(lang)
}

func (r *realASRAdapter) Transcribe(pcm []float32, lang string) (string, []transcript.Word, error) {
	return r.engine.Transcribe(pcm, lang)
}

func readTestWAV(t *testing.T) []float32 {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "indonesian_sample_16k.wav"))
	if err != nil {
		t.Skipf("audio uji tidak tersedia: %v", err)
	}
	off := 12
	var pcm []byte
	for off+8 <= len(data) {
		id := string(data[off : off+4])
		size := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		if id == "data" {
			pcm = data[off+8 : off+8+size]
			break
		}
		off += 8 + size + (size & 1)
	}
	out := make([]float32, len(pcm)/2)
	for i := range out {
		out[i] = float32(int16(binary.LittleEndian.Uint16(pcm[i*2:]))) / 32768.0
	}
	return out
}

// TestRealTinyASRThroughDictationPipeline feeds the Indonesian WAV through the
// actual dictation service + actual TinyASR C runtime (streaming preview, then
// full-context second pass) and verifies that only the second-pass text is
// sent to the injector.
func TestRealTinyASRThroughDictationPipeline(t *testing.T) {
	modelsDir := filepath.Join("..", "..", "models")
	if _, err := os.Stat(filepath.Join(modelsDir, "id-ms.tzf")); err != nil {
		t.Skipf("model TinyASR tidak tersedia: %v", err)
	}
	pcm := readTestWAV(t)

	var engine asr.Engine
	if err := engine.Load(asr.Paths{
		ASR:  filepath.Join(modelsDir, "id-ms.tzf"),
		VAD:  filepath.Join(modelsDir, "silero_vad.onnx"),
		Para: filepath.Join(modelsDir, "tinypar.tpar"),
	}); err != nil {
		t.Fatalf("engine.Load: %v", err)
	}
	defer engine.Close()

	cfg := config.Default()
	cfg.MicrophoneName = "Uji Audio Virtual"
	faudio := &fakeAudio{}
	finj := &fakeInjector{target: inject.Target{HWND: 0x4321, PID: 777, Title: "Notepad", Process: "notepad.exe"}}
	events := &eventLog{}
	store := config.NewStore(t.TempDir())
	svc := NewService(cfg, &realASRAdapter{engine: &engine}, faudio, finj, store, events.emit)
	svc.SetIdle()

	start := time.Now()
	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForState(t, svc, StateListening)
	stream := faudio.lastStream()

	// Feed in 100 ms chunks like a microphone would, over the whole sample.
	const chunk = 1600
	for off := 0; off < len(pcm); off += chunk {
		end := off + chunk
		if end > len(pcm) {
			end = len(pcm)
		}
		stream.chunks <- append([]float32(nil), pcm[off:end]...)
	}

	// The live preview must show partial Indonesian text before we stop.
	waitFor(t, 5*time.Second, "live preview", func() bool {
		raw, ok := events.last(EventPreview)
		if !ok {
			return false
		}
		p := raw.(Preview)
		return p.Final == false && len(p.Text) > 10
	})
	previewRaw, _ := events.last(EventPreview)
	livePreview := previewRaw.(Preview)
	t.Logf("live preview before stop: %q", livePreview.Text)

	// Interim text must not have been injected yet.
	if calls := finj.injectionCalls(); len(calls) != 0 {
		t.Fatalf("live preview leaked into injector: %v", calls)
	}

	if err := svc.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	waitForState(t, svc, StateSuccess)
	elapsed := time.Since(start)

	calls := finj.injectionCalls()
	if len(calls) != 1 {
		t.Fatalf("injection calls = %d (%v), want exactly 1", len(calls), calls)
	}
	final := calls[0]
	t.Logf("final injected text: %q", final)
	t.Logf("pipeline wall time including playback feed: %d ms", elapsed.Milliseconds())

	for _, want := range []string{"Halo", "ini", "percobaan", "menggunakan", "aplikasi", "untuk", "mengetik", "suara"} {
		if !strings.Contains(strings.ToLower(final), strings.ToLower(want)) {
			t.Fatalf("final transcript %q missing %q", final, want)
		}
	}

	hist, err := store.LoadHistory()
	if err != nil || len(hist) != 1 || hist[0].Text != final || !hist[0].Injected {
		t.Fatalf("history = %+v err=%v", hist, err)
	}
}
