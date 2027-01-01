// Package dictation orchestrates one dictation lifecycle:
//
//	idle -> listening (streaming preview) -> processing (second pass) -> success/error
//
// The only text ever passed to the injector is the finalized second-pass
// transcript. Streaming partials and commits are displayed in TinyType but
// never typed into the target application.
package dictation

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"tinytype/backend/audio"
	"tinytype/backend/config"
	"tinytype/backend/inject"
	"tinytype/backend/logging"
	"tinytype/backend/transcript"
)

// UI states.
const (
	StateLoading    = "loading"
	StateIdle       = "idle"
	StateListening  = "listening"
	StateProcessing = "processing"
	StateSuccess    = "success"
	StateError      = "error"
)

// Event names emitted to the frontend.
const (
	EventState   = "dictation:state"
	EventPreview = "dictation:preview"
	EventFinal   = "dictation:final"
	EventLevel   = "dictation:level"
	EventHistory = "history:changed"
)

// ErrBusy is returned when an action is ignored because a transition is in progress.
var ErrBusy = errors.New("dikte sedang berlangsung")

// StreamSession is the subset of *asr.Session used by the dictation service.
type StreamSession interface {
	Push(pcm []float32) (string, error)
	Finish() (string, error)
	Close()
}

// ASR is the ASR engine interface used by the service.
type ASR interface {
	NewSession(lang string) (StreamSession, error)
	Transcribe(pcm []float32, lang string) (string, []transcript.Word, error)
}

// AudioStream is the subset of *audio.Capture used by the service.
type AudioStream interface {
	Chunks() <-chan []float32
	Stop()
	Drops() uint64
}

// AudioBackend opens a microphone stream.
type AudioBackend interface {
	Start(cfg audio.Config) (AudioStream, error)
}

// Injector delivers final text to the remembered window.
type Injector interface {
	CaptureTarget() inject.Target
	Inject(text string, target inject.Target, restoreClipboard bool) inject.Result
}

// Emitter pushes events to the UI.
type Emitter func(event string, data any)

// StateUpdate is the UI state payload.
type StateUpdate struct {
	State   string `json:"state"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
	Target  string `json:"target,omitempty"`
}

// Preview is the live transcript payload.
type Preview struct {
	Committed string `json:"committed"`
	Partial   string `json:"partial"`
	Text      string `json:"text"`
	Words     int    `json:"words"`
	Chars     int    `json:"chars"`
	Final     bool   `json:"final"`
}

// FinalResult describes one completed dictation.
type FinalResult struct {
	ID                string `json:"id"`
	Text              string `json:"text"`
	CreatedAt         string `json:"createdAt"`
	DurationMs        int64  `json:"durationMs"`
	Language          string `json:"language"`
	Injected          bool   `json:"injected"`
	CopiedToClipboard bool   `json:"copiedToClipboard"`
	RestoredClipboard bool   `json:"restoredClipboard"`
	Target            string `json:"target"`
	Error             string `json:"error"`
}

// Level is the microphone input-level payload.
type Level struct {
	RMS  float64 `json:"rms"`
	Peak float64 `json:"peak"`
}

// Snapshot is the full service state for bootstrap/reload.
type Snapshot struct {
	State      StateUpdate  `json:"state"`
	Transcript Preview      `json:"transcript"`
	Final      *FinalResult `json:"final"`
	Target     string       `json:"target"`
}

// Service coordinates audio, ASR, injection and history.
type Service struct {
	mu      sync.Mutex
	deps    deps
	cfg     config.Config
	state   StateUpdate
	preview Preview
	final   *FinalResult
	target  inject.Target

	active  bool
	stopCh  chan struct{}
	doneCh  chan struct{}
	session StreamSession
	stream  AudioStream
}

type deps struct {
	asr   ASR
	audio AudioBackend
	inj   Injector
	store *config.Store
	emit  Emitter
}

// NewService creates a dictation service.
func NewService(cfg config.Config, asr ASR, audio AudioBackend, inj Injector, store *config.Store, emit Emitter) *Service {
	if emit == nil {
		emit = func(string, any) {}
	}
	s := &Service{
		deps:    deps{asr: asr, audio: audio, inj: inj, store: store, emit: emit},
		cfg:     cfg,
		state:   StateUpdate{State: StateLoading, Message: "Memuat model TinyASR...", Hint: "Menyiapkan pengenalan suara offline"},
		preview: Preview{},
	}
	return s
}

// SetConfig swaps the configuration used by the next dictation.
func (s *Service) SetConfig(cfg config.Config) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
}

// Config returns the current service configuration copy.
func (s *Service) Config() config.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// SetLoading marks the model as loading.
func (s *Service) SetLoading(message, hint string) {
	if message == "" {
		message = "Memuat model TinyASR..."
	}
	if hint == "" {
		hint = "Menyiapkan pengenalan suara offline"
	}
	s.updateState(StateUpdate{State: StateLoading, Message: message, Hint: hint})
}

// SetIdle marks the service ready for dictation.
func (s *Service) SetIdle() {
	s.updateState(StateUpdate{State: StateIdle, Message: "Siap digunakan", Hint: "Tekan shortcut global untuk mulai"})
}

// SetError moves the service into the error state.
func (s *Service) SetError(message, detail string) {
	if message == "" {
		message = "Terjadi kesalahan"
	}
	s.updateState(StateUpdate{State: StateError, Message: message, Hint: detail})
}

func (s *Service) updateState(st StateUpdate) {
	s.mu.Lock()
	s.state = st
	s.mu.Unlock()
	s.deps.emit(EventState, st)
}

// State returns the current state.
func (s *Service) State() StateUpdate {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Snapshot returns the full current state.
func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	var finalCopy *FinalResult
	if s.final != nil {
		f := *s.final
		finalCopy = &f
	}
	return Snapshot{State: s.state, Transcript: s.preview, Final: finalCopy, Target: s.target.Label()}
}

// Active reports whether a dictation goroutine owns resources.
func (s *Service) Active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

// Start begins listening. It is a no-op if a dictation is already active.
func (s *Service) Start() error {
	s.mu.Lock()
	if s.active {
		s.mu.Unlock()
		return nil
	}
	if s.state.State == StateLoading || s.state.State == StateProcessing {
		s.mu.Unlock()
		return nil
	}
	cfg := s.cfg
	s.active = true
	stopCh := make(chan struct{})
	s.stopCh = stopCh
	s.doneCh = make(chan struct{})
	s.final = nil
	s.preview = Preview{}
	target := s.deps.inj.CaptureTarget()
	s.target = target
	s.mu.Unlock()

	logging.Infof("dikte dimulai; target=%q pid=%d lang=%s mic=%q gain=%.2f", target.Title, target.PID, cfg.Language, cfg.MicrophoneName, cfg.InputGain)

	// Start the ASR session first, then the microphone.
	sess, err := s.deps.asr.NewSession(cfg.Language)
	if err != nil {
		s.failStart(fmt.Errorf("gagal memulai pengenalan suara: %w", err))
		return err
	}
	stream, err := s.deps.audio.Start(audio.Config{DeviceID: cfg.MicrophoneID, Gain: cfg.InputGain})
	if err != nil {
		sess.Close()
		s.failStart(err)
		return err
	}

	s.mu.Lock()
	s.session = sess
	s.stream = stream
	s.mu.Unlock()

	s.deps.emit(EventPreview, s.previewSnapshot())
	s.updateState(StateUpdate{State: StateListening, Message: "Mendengarkan...", Hint: "Tekan shortcut global untuk selesai", Target: target.Label()})
	go s.run(sess, stream, cfg, target, stopCh)
	return nil
}

func (s *Service) failStart(err error) {
	s.mu.Lock()
	s.active = false
	s.stopCh = nil
	if s.deps.store != nil {
		// Nothing to persist; kept for symmetry with run cleanup.
	}
	done := s.doneCh
	s.doneCh = nil
	s.mu.Unlock()
	if done != nil {
		close(done)
	}
	logging.Errorf("gagal memulai dikte: %v", err)
	s.updateState(StateUpdate{State: StateError, Message: "Gagal memulai dikte", Hint: err.Error()})
}

// Stop asks the active dictation to finish. Finalization continues in the
// background and is reported through events.
func (s *Service) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active || s.stopCh == nil {
		return nil
	}
	close(s.stopCh)
	s.stopCh = nil
	return nil
}

// Toggle starts listening from idle/success/error, or stops while listening.
// Repeated calls during a transition are ignored.
func (s *Service) Toggle() error {
	s.mu.Lock()
	state := s.state.State
	active := s.active
	stopCh := s.stopCh
	s.mu.Unlock()

	switch state {
	case StateListening:
		if active && stopCh != nil {
			return s.Stop()
		}
		return nil
	case StateIdle, StateSuccess, StateError:
		return s.Start()
	default:
		// loading / processing: ignore repeated activations
		return nil
	}
}

// Wait blocks until the active dictation (including finalization) completes.
func (s *Service) Wait() {
	s.mu.Lock()
	done := s.doneCh
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}

// Shutdown stops an active dictation and waits for cleanup, at most timeout.
func (s *Service) Shutdown(timeout time.Duration) {
	s.mu.Lock()
	active := s.active
	done := s.doneCh
	s.mu.Unlock()
	if !active {
		return
	}
	_ = s.Stop()
	select {
	case <-done:
	case <-time.After(timeout):
		logging.Warnf("penutupan layanan dikte melewati batas waktu %s", timeout)
	}
}

func (s *Service) previewSnapshot() Preview {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.preview
}

func (s *Service) setPreview(p Preview) {
	s.mu.Lock()
	s.preview = p
	s.mu.Unlock()
	s.deps.emit(EventPreview, p)
}

func (s *Service) run(sess StreamSession, stream AudioStream, cfg config.Config, target inject.Target, stopCh <-chan struct{}) {
	started := time.Now()
	var acc transcript.Accumulator
	var recorded []float32
	var pending []float32

	lastLevel := time.Time{}
	emitLevel := func(chunk []float32) {
		if len(chunk) == 0 || time.Since(lastLevel) < 45*time.Millisecond {
			return
		}
		lastLevel = time.Now()
		var sumSq, peak float64
		for _, v := range chunk {
			x := float64(v)
			sumSq += x * x
			if a := math.Abs(x); a > peak {
				peak = a
			}
		}
		s.deps.emit(EventLevel, Level{RMS: math.Sqrt(sumSq / float64(len(chunk))), Peak: peak})
	}

	applyEvents := func(raw string) {
		if err := acc.ApplyJSON(raw); err != nil {
			logging.Warnf("event TinyASR tidak dapat dibaca: %v", err)
			return
		}
		snap := acc.Snapshot()
		s.setPreview(Preview{Committed: snap.Committed, Partial: snap.Partial, Text: snap.Text, Words: snap.Words, Chars: snap.Chars})
	}
	pushChunk := func(chunk []float32) {
		if len(chunk) == 0 {
			return
		}
		raw, err := sess.Push(chunk)
		if err != nil {
			logging.Warnf("push ASR gagal: %v", err)
			return
		}
		applyEvents(raw)
	}
	consume := func(chunk []float32) {
		recorded = append(recorded, chunk...)
		emitLevel(chunk)
		pending = append(pending, chunk...)
		const pushSize = audio.SampleRate * 320 / 1000 // 320 ms native chunk
		for len(pending) >= pushSize {
			pushChunk(pending[:pushSize])
			pending = pending[pushSize:]
		}
	}

	chunks := stream.Chunks()
	stallTimer := time.NewTimer(3 * time.Second)
	defer stallTimer.Stop()
	stalled := false
collect:
	for {
		select {
		case chunk := <-chunks:
			if !stallTimer.Stop() {
				select {
				case <-stallTimer.C:
				default:
				}
			}
			stallTimer.Reset(3 * time.Second)
			if stalled {
				stalled = false
				s.updateState(StateUpdate{State: StateListening, Message: "Mendengarkan...", Hint: "Tekan shortcut global untuk selesai", Target: target.Label()})
			}
			consume(chunk)
		case <-stallTimer.C:
			if !stalled {
				stalled = true
				logging.Warnf("tidak ada data audio selama 3 detik; perangkat mungkin terputus")
				s.updateState(StateUpdate{
					State:   StateListening,
					Message: "Mendengarkan...",
					Hint:    "Tidak ada sinyal audio dari mikrofon. Periksa perangkat masukan atau izin mikrofon Windows.",
					Target:  target.Label(),
				})
			}
			stallTimer.Reset(3 * time.Second)
		case <-stopCh:
			break collect
		}
	}

	// Release the microphone first, then drain whatever the audio thread
	// already queued before the stop.
	stream.Stop()
	for {
		select {
		case chunk := <-chunks:
			consume(chunk)
		default:
			goto drained
		}
	}

drained:
	if len(pending) > 0 {
		pushChunk(pending)
		pending = nil
	}
	if raw, err := sess.Finish(); err != nil {
		logging.Warnf("finish sesi streaming gagal: %v", err)
	} else {
		applyEvents(raw)
	}
	sess.Close()

	_ = stream.Drops()
	audioDur := time.Duration(float64(len(recorded)) / audio.SampleRate * float64(time.Second))
	logging.Infof("dikte dihentikan: audio=%.2fs sampel=%d drop=%d", audioDur.Seconds(), len(recorded), stream.Drops())

	s.mu.Lock()
	s.session = nil
	s.stream = nil
	s.mu.Unlock()

	s.updateState(StateUpdate{State: StateProcessing, Message: "Memproses transkripsi...", Hint: "Menjalankan second pass TinyASR", Target: target.Label()})

	finalText, _, err := s.deps.asr.Transcribe(recorded, cfg.Language)
	if err != nil {
		// The second pass failed technically. The streaming result is the
		// best remaining local transcript; never drop it silently.
		streaming := strings.TrimSpace(acc.Snapshot().Text)
		logging.Errorf("second pass gagal: %v", err)
		if streaming == "" {
			s.finishWithError(nil, fmt.Errorf("gagal memproses transkripsi: %w", err), started)
			return
		}
		logging.Warnf("memakai hasil streaming sebagai cadangan karena second pass gagal")
		finalText = streaming
	}
	finalText = strings.TrimSpace(finalText)

	if finalText == "" {
		res := FinalResult{
			ID:         newID(),
			Text:       "",
			CreatedAt:  time.Now().Format(time.RFC3339),
			DurationMs: time.Since(started).Milliseconds(),
			Language:   cfg.Language,
		}
		s.setPreview(Preview{Final: true})
		s.mu.Lock()
		s.final = &res
		s.mu.Unlock()
		s.deps.emit(EventFinal, res)
		s.updateState(StateUpdate{State: StateSuccess, Message: "Tidak ada ucapan terdeteksi", Hint: "Tidak ada teks yang ditempelkan", Target: target.Label()})
		s.cleanupRun()
		logging.Infof("dikte selesai tanpa teks (durasi %d ms)", res.DurationMs)
		return
	}

	injectRes := s.deps.inj.Inject(finalText, target, cfg.RestoreClipboard)
	res := FinalResult{
		ID:                newID(),
		Text:              finalText,
		CreatedAt:         time.Now().Format(time.RFC3339),
		DurationMs:        time.Since(started).Milliseconds(),
		Language:          cfg.Language,
		Injected:          injectRes.OK,
		CopiedToClipboard: injectRes.CopiedToClipboard,
		RestoredClipboard: injectRes.RestoredClipboard,
		Target:            injectRes.Target,
		Error:             injectRes.Error,
	}
	if res.Target == "" {
		res.Target = target.Label()
	}

	s.setPreview(Preview{Committed: finalText, Text: finalText, Words: len(strings.Fields(finalText)), Chars: len([]rune(finalText)), Final: true})

	historySaved := false
	if s.deps.store != nil {
		if _, err := s.deps.store.AddHistory(config.HistoryEntry{
			ID:                res.ID,
			Text:              res.Text,
			CreatedAt:         res.CreatedAt,
			DurationMs:        res.DurationMs,
			Language:          res.Language,
			Injected:          res.Injected,
			CopiedToClipboard: res.CopiedToClipboard,
			Target:            res.Target,
		}); err != nil {
			logging.Errorf("gagal menyimpan riwayat: %v", err)
		} else {
			historySaved = true
		}
	}

	s.mu.Lock()
	s.final = &res
	s.mu.Unlock()
	s.deps.emit(EventFinal, res)
	if historySaved {
		s.deps.emit(EventHistory, nil)
	}

	if res.Injected {
		msg := "Transkripsi selesai"
		hint := "Teks ditempelkan ke " + res.Target
		if res.RestoredClipboard {
			hint += " · clipboard dipulihkan"
		}
		s.updateState(StateUpdate{State: StateSuccess, Message: msg, Hint: hint, Target: res.Target})
	} else {
		msg := "Gagal menempelkan teks"
		hint := res.Error
		if hint == "" {
			hint = "Teks tidak dapat ditempelkan ke aplikasi tujuan"
		}
		if res.CopiedToClipboard {
			hint += " Teks sudah disalin ke clipboard."
		}
		s.updateState(StateUpdate{State: StateError, Message: msg, Hint: hint, Target: res.Target})
	}
	s.cleanupRun()
	logging.Infof("dikte selesai: chars=%d injected=%v clipboard=%v restored=%v durasi=%d ms", len([]rune(res.Text)), res.Injected, res.CopiedToClipboard, res.RestoredClipboard, res.DurationMs)
}

func (s *Service) finishWithError(final *FinalResult, err error, started time.Time) {
	if final != nil {
		s.mu.Lock()
		s.final = final
		s.mu.Unlock()
		s.deps.emit(EventFinal, *final)
	}
	s.updateState(StateUpdate{State: StateError, Message: "Gagal memproses transkripsi", Hint: err.Error()})
	s.cleanupRun()
	logging.Errorf("dikte gagal setelah %d ms: %v", time.Since(started).Milliseconds(), err)
}

func (s *Service) cleanupRun() {
	s.mu.Lock()
	s.active = false
	s.stopCh = nil
	done := s.doneCh
	s.doneCh = nil
	s.mu.Unlock()
	if done != nil {
		close(done)
	}
}

func newID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
