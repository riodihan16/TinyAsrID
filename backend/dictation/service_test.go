package dictation

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"tinytype/backend/audio"
	"tinytype/backend/config"
	"tinytype/backend/inject"
	"tinytype/backend/keyboard"
	"tinytype/backend/transcript"
)

type fakeSession struct {
	mu       sync.Mutex
	pushes   [][]float32
	onPush   func(chunk []float32) (string, error)
	onFinish func() (string, error)
	closed   bool
}

func (f *fakeSession) Push(pcm []float32) (string, error) {
	f.mu.Lock()
	f.pushes = append(f.pushes, append([]float32(nil), pcm...))
	cb := f.onPush
	f.mu.Unlock()
	if cb != nil {
		return cb(pcm)
	}
	return "[]", nil
}

func (f *fakeSession) Finish() (string, error) {
	f.mu.Lock()
	cb := f.onFinish
	f.mu.Unlock()
	if cb != nil {
		return cb()
	}
	return "[]", nil
}

func (f *fakeSession) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeSession) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

type fakeASR struct {
	mu              sync.Mutex
	newSessionCalls int
	newSessionErr   error
	sessionFactory  func() *fakeSession
	transcribe      func(pcm []float32, lang string) (string, []transcript.Word, error)
	sessions        []*fakeSession
}

func (f *fakeASR) NewSession(lang string) (StreamSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.newSessionCalls++
	if f.newSessionErr != nil {
		return nil, f.newSessionErr
	}
	var s *fakeSession
	if f.sessionFactory != nil {
		s = f.sessionFactory()
	} else {
		s = &fakeSession{}
	}
	f.sessions = append(f.sessions, s)
	return s, nil
}

func (f *fakeASR) Transcribe(pcm []float32, lang string) (string, []transcript.Word, error) {
	f.mu.Lock()
	cb := f.transcribe
	f.mu.Unlock()
	if cb != nil {
		return cb(pcm, lang)
	}
	if len(pcm) == 0 {
		return "", nil, nil
	}
	return "Halo dari TinyType.", []transcript.Word{{Text: "Halo"}, {Text: "dari"}, {Text: "TinyType."}}, nil
}

func (f *fakeASR) lastSession() *fakeSession {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sessions) == 0 {
		return nil
	}
	return f.sessions[len(f.sessions)-1]
}

type fakeStream struct {
	chunks  chan []float32
	stopped bool
	mu      sync.Mutex
}

func (f *fakeStream) Chunks() <-chan []float32 { return f.chunks }
func (f *fakeStream) Stop() {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
}
func (f *fakeStream) Drops() uint64 { return 0 }
func (f *fakeStream) isStopped() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopped
}

type fakeAudio struct {
	mu       sync.Mutex
	streams  []*fakeStream
	configs  []audio.Config
	startErr error
}

func (f *fakeAudio) Start(cfg audio.Config) (AudioStream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.configs = append(f.configs, cfg)
	if f.startErr != nil {
		return nil, f.startErr
	}
	st := &fakeStream{chunks: make(chan []float32, 64)}
	f.streams = append(f.streams, st)
	return st, nil
}

func (f *fakeAudio) lastStream() *fakeStream {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.streams) == 0 {
		return nil
	}
	return f.streams[len(f.streams)-1]
}

type fakeInjector struct {
	mu       sync.Mutex
	target   inject.Target
	calls    []string
	injectFn func(text string, target inject.Target, restore bool) inject.Result
}

func (f *fakeInjector) CaptureTarget() inject.Target { return f.target }
func (f *fakeInjector) Inject(text string, target inject.Target, restore bool) inject.Result {
	f.mu.Lock()
	f.calls = append(f.calls, text)
	cb := f.injectFn
	f.mu.Unlock()
	if cb != nil {
		return cb(text, target, restore)
	}
	return inject.Result{OK: true, CopiedToClipboard: true, RestoredClipboard: restore, Target: target.Label()}
}
func (f *fakeInjector) injectionCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

type emitted struct {
	name string
	data any
}

type eventLog struct {
	mu     sync.Mutex
	events []emitted
}

func (e *eventLog) emit(name string, data any) {
	e.mu.Lock()
	e.events = append(e.events, emitted{name: name, data: data})
	e.mu.Unlock()
}

func (e *eventLog) snapshot() []emitted {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]emitted(nil), e.events...)
}

func (e *eventLog) last(name string) (any, bool) {
	evs := e.snapshot()
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].name == name {
			return evs[i].data, true
		}
	}
	return nil, false
}

func (e *eventLog) names() []string {
	evs := e.snapshot()
	out := make([]string, len(evs))
	for i, ev := range evs {
		out[i] = ev.name
	}
	return out
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func waitForState(t *testing.T, svc *Service, state string) {
	t.Helper()
	waitFor(t, 3*time.Second, "state "+state, func() bool { return svc.State().State == state })
}

func newFixture(t *testing.T, mutate ...func(*config.Config)) (*Service, *fakeASR, *fakeAudio, *fakeInjector, *eventLog, *config.Store) {
	t.Helper()
	cfg := config.Default()
	for _, fn := range mutate {
		fn(&cfg)
	}
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("config: %v", err)
	}
	fasr := &fakeASR{}
	faudio := &fakeAudio{}
	finj := &fakeInjector{target: inject.Target{HWND: 0x1234, PID: 4321, Title: "Notepad", Process: "notepad.exe"}}
	log := &eventLog{}
	store := config.NewStore(t.TempDir())
	svc := NewService(cfg, fasr, faudio, finj, store, log.emit)
	svc.SetIdle()
	return svc, fasr, faudio, finj, log, store
}

func TestIdleStartStreamingStopAndInjectOnlyFinal(t *testing.T) {
	svc, fasr, faudio, finj, log, store := newFixture(t, func(c *config.Config) {
		c.MicrophoneID = "mic-1"
		c.MicrophoneName = "Mic Uji"
		c.InputGain = 1.5
		c.Language = "id"
	})
	sess := &fakeSession{onPush: func(chunk []float32) (string, error) {
		// A committed word plus a replaceable partial: both are interim only.
		return `[{"type":"commit","words":[{"text":"Halo,"}]},{"type":"partial","open":[{"text":"ini"}],"tail":[{"text":"sementara"}]}]`, nil
	}}
	fasr.sessionFactory = func() *fakeSession { return sess }

	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForState(t, svc, StateListening)

	// Repeated activation while listening must not create a second session.
	if err := svc.Start(); err != nil {
		t.Fatalf("second Start: %v", err)
	}
	if fasr.newSessionCalls != 1 {
		t.Fatalf("NewSession calls = %d, want 1", fasr.newSessionCalls)
	}

	// Audio config was passed through.
	faudio.mu.Lock()
	gotCfg := faudio.configs[0]
	faudio.mu.Unlock()
	if gotCfg.DeviceID != "mic-1" || gotCfg.Gain != 1.5 {
		t.Fatalf("audio config = %+v", gotCfg)
	}

	// Feed exactly one 320 ms chunk.
	stream := faudio.lastStream()
	stream.chunks <- make([]float32, 5120)

	waitFor(t, 2*time.Second, "preview from streaming", func() bool {
		raw, ok := log.last(EventPreview)
		if !ok {
			return false
		}
		p := raw.(Preview)
		return p.Committed == "Halo," && p.Partial == "ini sementara"
	})

	// No interim text may have been injected.
	if calls := finj.injectionCalls(); len(calls) != 0 {
		t.Fatalf("interim text was injected: %v", calls)
	}

	if err := svc.Toggle(); err != nil {
		t.Fatalf("Toggle stop: %v", err)
	}
	waitForState(t, svc, StateSuccess)

	calls := finj.injectionCalls()
	if len(calls) != 1 || calls[0] != "Halo dari TinyType." {
		t.Fatalf("injection calls = %v, want exactly the final transcript", calls)
	}
	if !sess.isClosed() || !stream.isStopped() {
		t.Fatalf("resources not released: sessionClosed=%v streamStopped=%v", sess.isClosed(), stream.isStopped())
	}
	final, _ := log.last(EventFinal)
	fr := final.(FinalResult)
	if !fr.Injected || fr.Text != "Halo dari TinyType." || fr.Target != "Notepad (notepad.exe)" {
		t.Fatalf("final result = %+v", fr)
	}
	hist, err := store.LoadHistory()
	if err != nil || len(hist) != 1 || hist[0].Text != "Halo dari TinyType." || !hist[0].Injected {
		t.Fatalf("history = %+v err=%v", hist, err)
	}
	if svc.Active() {
		t.Fatal("service should be inactive after finalization")
	}

	// Event order sanity: listening, preview(s), processing, final, success.
	joined := strings.Join(log.names(), ",")
	for _, want := range []string{EventState, EventPreview, EventFinal, EventHistory} {
		if !strings.Contains(joined, want) {
			t.Fatalf("event log missing %s: %s", want, joined)
		}
	}
}

func TestNoSpeechDoesNotInjectOrAddHistory(t *testing.T) {
	svc, fasr, _, finj, log, store := newFixture(t)
	fasr.transcribe = func(pcm []float32, lang string) (string, []transcript.Word, error) {
		return "", nil, nil
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := svc.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	waitForState(t, svc, StateSuccess)
	if got := svc.State().Message; got != "Tidak ada ucapan terdeteksi" {
		t.Fatalf("state message = %q", got)
	}
	if len(finj.injectionCalls()) != 0 {
		t.Fatalf("empty transcript must not be injected: %v", finj.injectionCalls())
	}
	hist, _ := store.LoadHistory()
	if len(hist) != 0 {
		t.Fatalf("empty transcript must not be added to history: %+v", hist)
	}
	final, _ := log.last(EventFinal)
	if fr := final.(FinalResult); fr.Text != "" {
		t.Fatalf("final text = %q", fr.Text)
	}
}

func TestInjectionFailureKeepsTranscriptAndHistory(t *testing.T) {
	svc, fasr, _, finj, log, store := newFixture(t)
	fasr.transcribe = func(pcm []float32, lang string) (string, []transcript.Word, error) {
		return "Halo dari TinyType.", nil, nil
	}
	finj.injectFn = func(text string, target inject.Target, restore bool) inject.Result {
		return inject.Result{OK: false, CopiedToClipboard: true, Target: target.Label(), Error: "jendela tujuan sudah ditutup; teks disalin ke clipboard"}
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	_ = svc.Stop()
	waitForState(t, svc, StateError)

	state := svc.State()
	if !strings.Contains(state.Hint, "jendela tujuan sudah ditutup") || !strings.Contains(state.Hint, "clipboard") {
		t.Fatalf("error hint = %q", state.Hint)
	}
	final, _ := log.last(EventFinal)
	fr := final.(FinalResult)
	if fr.Text != "Halo dari TinyType." || fr.Injected || !fr.CopiedToClipboard {
		t.Fatalf("final = %+v", fr)
	}
	snap := svc.Snapshot()
	if snap.Transcript.Text != "Halo dari TinyType." || !snap.Transcript.Final {
		t.Fatalf("preview lost transcript: %+v", snap.Transcript)
	}
	hist, _ := store.LoadHistory()
	if len(hist) != 1 || hist[0].Injected || !hist[0].CopiedToClipboard {
		t.Fatalf("history = %+v", hist)
	}
}

func TestSecondPassErrorFallsBackToStreaming(t *testing.T) {
	svc, fasr, faudio, finj, _, _ := newFixture(t)
	fasr.sessionFactory = func() *fakeSession {
		return &fakeSession{onPush: func(chunk []float32) (string, error) {
			return `[{"type":"partial","open":[{"text":"Halo"},{"text":"cadangan."}]}]`, nil
		}}
	}
	fasr.transcribe = func(pcm []float32, lang string) (string, []transcript.Word, error) {
		return "", nil, errors.New("disk decode error")
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	faudio.lastStream().chunks <- make([]float32, 5120)
	waitFor(t, 2*time.Second, "streaming partial", func() bool {
		raw, ok := logLastPreview(svc)
		return ok && raw == "Halo cadangan."
	})
	_ = svc.Stop()
	waitForState(t, svc, StateSuccess)
	calls := finj.injectionCalls()
	if len(calls) != 1 || calls[0] != "Halo cadangan." {
		t.Fatalf("fallback injection = %v", calls)
	}
}

func logLastPreview(svc *Service) (string, bool) {
	snap := svc.Snapshot()
	return snap.Transcript.Text, snap.Transcript.Text != ""
}

func TestAudioStartErrorIsReportedAndSessionClosed(t *testing.T) {
	svc, fasr, faudio, _, log, _ := newFixture(t)
	faudio.startErr = errors.New("akses mikrofon ditolak")
	err := svc.Start()
	if err == nil {
		t.Fatal("expected Start error")
	}
	if svc.State().State != StateError || !strings.Contains(svc.State().Hint, "akses mikrofon ditolak") {
		t.Fatalf("state = %+v", svc.State())
	}
	if sess := fasr.lastSession(); sess == nil || !sess.isClosed() {
		t.Fatal("ASR session must be closed when audio start fails")
	}
	if svc.Active() {
		t.Fatal("service must not stay active after failed start")
	}
	final, _ := log.last(EventFinal)
	if final != nil {
		t.Fatalf("failed start must not emit a final result: %+v", final)
	}

	// Recover: fix audio and retry from error state.
	faudio.mu.Lock()
	faudio.startErr = nil
	faudio.mu.Unlock()
	if err := svc.Start(); err != nil {
		t.Fatalf("retry Start: %v", err)
	}
	waitForState(t, svc, StateListening)
	_ = svc.Stop()
	waitForState(t, svc, StateSuccess)
}

func TestASRSessionErrorIsReported(t *testing.T) {
	svc, fasr, _, _, _, _ := newFixture(t)
	fasr.newSessionErr = errors.New("model tidak cocok")
	err := svc.Start()
	if err == nil || svc.State().State != StateError {
		t.Fatalf("err=%v state=%+v", err, svc.State())
	}
	if svc.Active() {
		t.Fatal("must not stay active")
	}
}

func TestRepeatedTogglesIgnoredWhileProcessing(t *testing.T) {
	svc, fasr, _, finj, _, _ := newFixture(t)
	started := make(chan struct{})
	release := make(chan struct{})
	fasr.transcribe = func(pcm []float32, lang string) (string, []transcript.Word, error) {
		close(started)
		<-release
		return "Final setelah diproses.", nil, nil
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	_ = svc.Stop()
	<-started
	if svc.State().State != StateProcessing {
		t.Fatalf("state = %s, want processing", svc.State().State)
	}
	for i := 0; i < 3; i++ {
		if err := svc.Toggle(); err != nil {
			t.Fatalf("Toggle during processing: %v", err)
		}
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start during processing: %v", err)
	}
	close(release)
	waitForState(t, svc, StateSuccess)
	if fasr.newSessionCalls != 1 {
		t.Fatalf("new sessions during processing = %d, want 1", fasr.newSessionCalls)
	}
	if calls := finj.injectionCalls(); len(calls) != 1 || calls[0] != "Final setelah diproses." {
		t.Fatalf("injection calls = %v", calls)
	}
}

func TestStopIsIdempotentAndRepeatedHotkeyDoesNotDoubleClose(t *testing.T) {
	svc, fasr, _, finj, _, _ := newFixture(t)
	fasr.transcribe = func(pcm []float32, lang string) (string, []transcript.Word, error) {
		return "Sekali saja.", nil, nil
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	_ = svc.Stop()
	_ = svc.Stop()
	_ = svc.Stop()
	waitForState(t, svc, StateSuccess)
	if len(finj.injectionCalls()) != 1 {
		t.Fatalf("injection calls = %d, want 1", len(finj.injectionCalls()))
	}
}

func TestShutdownStopsActiveDictation(t *testing.T) {
	svc, fasr, _, finj, _, _ := newFixture(t)
	fasr.transcribe = func(pcm []float32, lang string) (string, []transcript.Word, error) {
		return "Teks terakhir sebelum ditutup.", nil, nil
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	svc.Shutdown(3 * time.Second)
	if svc.Active() {
		t.Fatal("still active after Shutdown")
	}
	if len(finj.injectionCalls()) != 1 {
		t.Fatalf("expected finalization on shutdown, got %v", finj.injectionCalls())
	}
}

func TestStartPassesConfiguredLanguage(t *testing.T) {
	var gotLang string
	svc, fasr, _, _, _, _ := newFixture(t, func(c *config.Config) {
		c.Language = "ms"
		c.Hotkey = keyboard.Hotkey{Modifiers: []string{"ALT", "SHIFT"}, Key: "A"}
	})
	fasr.sessionFactory = func() *fakeSession {
		return &fakeSession{}
	}
	// Wrap NewSession by using transcribe callback to observe language.
	fasr.transcribe = func(pcm []float32, lang string) (string, []transcript.Word, error) {
		gotLang = lang
		return "", nil, nil
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	_ = svc.Stop()
	waitForState(t, svc, StateSuccess)
	if gotLang != "ms" {
		t.Fatalf("Transcribe language = %q, want ms", gotLang)
	}
}
