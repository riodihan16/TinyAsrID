// Package asr binds TinyASR's official C API (include/tinyasr.h) through cgo.
//
// The model is loaded once and reused for every dictation. Live streaming uses
// tinyasr_session_*; finalization uses tinyasr_file_* which performs the
// full-context second pass and is the only text TinyType injects.
package asr

/*
#cgo CFLAGS: -I${SRCDIR}/../../third_party/tinyasr/prebuilt/windows-x64/include
#cgo LDFLAGS: -L${SRCDIR}/../../third_party/tinyasr/prebuilt/windows-x64 -ltinyasr -lws2_32 -luserenv -lbcrypt -lntdll -lole32 -lshell32 -ladvapi32 -lpdh -lpsapi
#include <stdlib.h>
#include "tinyasr.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"tinytype/backend/logging"
	"tinytype/backend/transcript"
)

const (
	// SampleRate is the only rate TinyASR accepts.
	SampleRate = 16000
	errBufSize = 1024
)

// Paths points at the three unpacked model files.
type Paths struct {
	ASR  string `json:"asr"`
	VAD  string `json:"vad"`
	Para string `json:"para"`
}

// Engine owns one loaded tinyasr_models instance. All C calls are serialized
// by mu because tinyasr_session_* objects are not thread-safe.
type Engine struct {
	mu       sync.Mutex
	models   *C.tinyasr_models
	paths    Paths
	loadedAt time.Time
	threads  uint32
}

// Session is a live streaming recognition session.
type Session struct {
	engine *Engine
	ptr    *C.tinyasr_session
	lang   string
	closed bool
}

// Version returns tinyasr_version(), the API/model version implemented by the
// linked library (10 for the bundled build).
func Version() uint32 {
	return uint32(C.tinyasr_version())
}

// Load reads the recognizer and VAD model once. It returns an error with
// TinyASR's own message when a file is missing, corrupted or incompatible.
func (e *Engine) Load(paths Paths) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.models != nil {
		return errors.New("model TinyASR sudah dimuat")
	}
	if strings.TrimSpace(paths.ASR) == "" || strings.TrimSpace(paths.VAD) == "" {
		return errors.New("lokasi model TinyASR belum lengkap")
	}
	for _, p := range []string{paths.ASR, paths.VAD} {
		if st, err := os.Stat(p); err != nil {
			return fmt.Errorf("file model tidak ditemukan: %s", p)
		} else if st.IsDir() || st.Size() == 0 {
			return fmt.Errorf("file model tidak valid: %s", p)
		}
	}

	cASR := C.CString(paths.ASR)
	cVAD := C.CString(paths.VAD)
	defer C.free(unsafe.Pointer(cASR))
	defer C.free(unsafe.Pointer(cVAD))

	errBuf := make([]byte, errBufSize)
	errPtr := (*C.char)(unsafe.Pointer(&errBuf[0]))
	start := time.Now()
	m := C.tinyasr_load_file(cASR, cVAD, errPtr, C.size_t(len(errBuf)))
	if m == nil {
		msg := C.GoString(errPtr)
		if msg == "" {
			msg = "kesalahan tidak diketahui"
		}
		return fmt.Errorf("gagal memuat model TinyASR: %s", msg)
	}

	if strings.TrimSpace(paths.Para) != "" {
		if st, err := os.Stat(paths.Para); err == nil && !st.IsDir() && st.Size() > 0 {
			cPara := C.CString(paths.Para)
			if C.tinyasr_set_para_file(m, cPara, errPtr, C.size_t(len(errBuf))) == 0 {
				logging.Warnf("model paragraf tinypar tidak dapat dimuat: %s", C.GoString(errPtr))
			}
			C.free(unsafe.Pointer(cPara))
		} else {
			logging.Warnf("model paragraf tinypar tidak ditemukan: %s", paths.Para)
		}
	}

	threads := defaultThreads()
	C.tinyasr_set_threads(m, C.uint32_t(threads))

	e.models = m
	e.paths = paths
	e.loadedAt = time.Now()
	e.threads = threads
	logging.Infof("TinyASR %d model dimuat dalam %d ms (%d threads)", Version(), time.Since(start).Milliseconds(), threads)
	return nil
}

func defaultThreads() uint32 {
	if raw := strings.TrimSpace(os.Getenv("TINYTYPE_ASR_THREADS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 64 {
			return uint32(n)
		}
	}
	n := runtime.NumCPU()
	if n < 1 {
		n = 1
	}
	if n > 4 {
		n = 4
	}
	return uint32(n)
}

// Loaded reports whether a model is currently loaded.
func (e *Engine) Loaded() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.models != nil
}

// Threads returns the thread count passed to tinyasr_set_threads.
func (e *Engine) Threads() uint32 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.threads
}

// Close frees the loaded model. Active sessions must be closed first.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.models != nil {
		C.tinyasr_free(e.models)
		e.models = nil
		logging.Infof("model TinyASR dibebaskan")
	}
}

// NewSession starts a live streaming session for exactly one language code.
func (e *Engine) NewSession(lang string) (*Session, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.models == nil {
		return nil, errors.New("model TinyASR belum dimuat")
	}
	if strings.TrimSpace(lang) == "" {
		return nil, errors.New("bahasa belum dipilih")
	}
	cLang := C.CString(lang)
	defer C.free(unsafe.Pointer(cLang))
	errBuf := make([]byte, errBufSize)
	errPtr := (*C.char)(unsafe.Pointer(&errBuf[0]))
	// beam 0 = TinyASR default (4), low_cpu 0 = full quality.
	s := C.tinyasr_session_new(e.models, cLang, nil, 0, 0, errPtr, C.size_t(len(errBuf)))
	if s == nil {
		return nil, fmt.Errorf("gagal memulai sesi TinyASR: %s", C.GoString(errPtr))
	}
	return &Session{engine: e, ptr: s, lang: lang}, nil
}

// Push feeds 16 kHz mono float32 samples and returns TinyASR's raw JSON event
// array. Returned string is copied before the next C call.
func (s *Session) Push(pcm []float32) (string, error) {
	if s == nil || s.ptr == nil || s.closed {
		return "", errors.New("sesi TinyASR sudah ditutup")
	}
	if len(pcm) == 0 {
		return "", nil
	}
	s.engine.mu.Lock()
	defer s.engine.mu.Unlock()
	ev := C.tinyasr_session_push(s.ptr, (*C.float)(unsafe.Pointer(&pcm[0])), C.size_t(len(pcm)))
	if ev == nil {
		return "", errors.New("tinyasr_session_push mengembalikan NULL")
	}
	return C.GoString(ev), nil
}

// Finish flushes the live session and returns the last JSON events.
func (s *Session) Finish() (string, error) {
	if s == nil || s.ptr == nil || s.closed {
		return "", errors.New("sesi TinyASR sudah ditutup")
	}
	s.engine.mu.Lock()
	defer s.engine.mu.Unlock()
	ev := C.tinyasr_session_finish(s.ptr)
	if ev == nil {
		return "", errors.New("tinyasr_session_finish mengembalikan NULL")
	}
	return C.GoString(ev), nil
}

// Close frees the live session. Safe to call more than once.
func (s *Session) Close() {
	if s == nil || s.ptr == nil || s.closed {
		return
	}
	s.engine.mu.Lock()
	C.tinyasr_session_free(s.ptr)
	s.closed = true
	s.ptr = nil
	s.engine.mu.Unlock()
}

// Transcribe runs TinyASR's full-context second pass over a complete recording
// using the official tinyasr_file_* iterator. It returns the joined final text
// and the individual words.
func (e *Engine) Transcribe(pcm []float32, lang string) (string, []transcript.Word, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.models == nil {
		return "", nil, errors.New("model TinyASR belum dimuat")
	}
	if strings.TrimSpace(lang) == "" {
		return "", nil, errors.New("bahasa belum dipilih")
	}
	if len(pcm) == 0 {
		return "", nil, nil
	}

	cLang := C.CString(lang)
	defer C.free(unsafe.Pointer(cLang))
	errBuf := make([]byte, errBufSize)
	errPtr := (*C.char)(unsafe.Pointer(&errBuf[0]))
	f := C.tinyasr_file_new(e.models, cLang, 0, errPtr, C.size_t(len(errBuf)))
	if f == nil {
		return "", nil, fmt.Errorf("gagal memulai transkripsi TinyASR: %s", C.GoString(errPtr))
	}
	defer C.tinyasr_file_free(f)

	var words []transcript.Word
	drain := func() error {
		for {
			raw := C.tinyasr_file_next(f)
			if raw == nil {
				return nil
			}
			batch, err := transcript.ParseWords(C.GoString(raw))
			if err != nil {
				return err
			}
			words = append(words, batch...)
		}
	}

	const chunk = SampleRate // 1 second per push; the iterator handles any chunk size.
	for off := 0; off < len(pcm); off += chunk {
		end := off + chunk
		if end > len(pcm) {
			end = len(pcm)
		}
		C.tinyasr_file_push(f, (*C.float)(unsafe.Pointer(&pcm[off])), C.size_t(end-off))
		if err := drain(); err != nil {
			return "", nil, err
		}
	}
	C.tinyasr_file_finish(f)
	if err := drain(); err != nil {
		return "", nil, err
	}
	return transcript.JoinWords(words), words, nil
}
