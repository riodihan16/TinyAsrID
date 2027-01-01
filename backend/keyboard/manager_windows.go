//go:build windows

package keyboard

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmHotkey    = 0x0312
	wmAppUpdate = 0x8001
	wmAppStop   = 0x8002
	modNoRepeat = 0x4000
	hotkeyID    = 1
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procRegisterHotKey     = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procPostThreadMessageW = user32.NewProc("PostThreadMessageW")
	procPeekMessageW       = user32.NewProc("PeekMessageW")
	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")
)

// ErrNotRunning is returned when Update/Stop is called before Start.
var ErrNotRunning = errors.New("hotkey manager belum berjalan")

type winMSG struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	Private uint32
}

type updateRequest struct {
	hk  Hotkey
	ack chan error
}

// Manager registers exactly one global hotkey at a time on a dedicated,
// thread-locked Win32 message loop.
type Manager struct {
	onTrigger func()

	opMu sync.Mutex // serializes Start/Update/Stop

	mu         sync.Mutex
	current    Hotkey
	registered bool
	running    bool
	threadID   uint32
	requests   chan updateRequest
	done       chan struct{}
}

// NewManager creates a manager. onTrigger is called from its own goroutine for
// every WM_HOTKEY message; it must not block.
func NewManager(onTrigger func()) *Manager {
	if onTrigger == nil {
		onTrigger = func() {}
	}
	return &Manager{onTrigger: onTrigger}
}

// Start launches the message-loop thread and registers hk. It returns only
// after registration succeeded or failed.
func (m *Manager) Start(hk Hotkey) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	norm, err := hk.Normalize()
	if err != nil {
		return err
	}

	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return errors.New("hotkey manager sudah berjalan")
	}
	m.requests = make(chan updateRequest, 16)
	m.done = make(chan struct{})
	m.running = true
	m.mu.Unlock()

	ready := make(chan error, 1)
	go m.loop(norm, ready)
	return <-ready
}

func (m *Manager) loop(initial Hotkey, ready chan error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var msg winMSG
	// Ensure this thread's message queue exists before publishing its id.
	procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	tid, _, _ := procGetCurrentThreadID.Call()

	m.mu.Lock()
	m.threadID = uint32(tid)
	m.mu.Unlock()

	current := initial
	if err := register(initial); err != nil {
		m.mu.Lock()
		m.registered = false
		m.running = false
		m.current = Hotkey{}
		close(m.done)
		m.mu.Unlock()
		ready <- err
		return
	}
	m.mu.Lock()
	m.current = initial
	m.registered = true
	m.mu.Unlock()
	ready <- nil

	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		switch msg.Message {
		case wmHotkey:
			// Never run user work on the message-loop thread.
			go m.onTrigger()
		case wmAppUpdate:
			for {
				select {
				case req := <-m.requests:
					req.ack <- m.applyUpdate(&current, req.hk)
				default:
					goto drained
				}
			}
		case wmAppStop:
			if current.ModFlags() != 0 {
				_ = unregister()
			}
			m.mu.Lock()
			m.registered = false
			m.current = Hotkey{}
			m.running = false
			m.mu.Unlock()
			// Leave the loop directly. Do NOT call PostQuitMessage here: it would
			// leave an unconsumed WM_QUIT in this OS thread's queue, and Go may
			// reuse the same thread for the next Manager, whose GetMessage would
			// then immediately return 0 and silently kill the new message loop.
			goto finished
		}
	drained:
	}

finished:
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	close(done)
}

// applyUpdate runs on the message-loop thread. It always unregisters the old
// shortcut before registering the new one, and restores the old one if the new
// shortcut cannot be registered.
func (m *Manager) applyUpdate(current *Hotkey, next Hotkey) error {
	if current.Display() == next.Display() && current.Key == next.Key {
		return nil
	}
	old := *current
	_ = unregister()
	if err := register(next); err != nil {
		if restoreErr := register(old); restoreErr != nil {
			m.mu.Lock()
			m.registered = false
			m.current = Hotkey{}
			m.mu.Unlock()
			return fmt.Errorf("%w (shortcut lama %s juga gagal dipasang kembali: %v)", err, old.Display(), restoreErr)
		}
		return err
	}
	*current = next
	m.mu.Lock()
	m.current = next
	m.registered = true
	m.mu.Unlock()
	return nil
}

// Update atomically switches to hk. On failure the previous shortcut remains
// registered (if Windows allows it) and the error explains why.
func (m *Manager) Update(hk Hotkey) error {
	norm, err := hk.Normalize()
	if err != nil {
		return err
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return ErrNotRunning
	}
	tid := m.threadID
	requests := m.requests
	m.mu.Unlock()

	ack := make(chan error, 1)
	requests <- updateRequest{hk: norm, ack: ack}
	if err := postThreadMessage(tid, wmAppUpdate); err != nil {
		return fmt.Errorf("gagal mengirim permintaan perubahan shortcut: %w", err)
	}
	select {
	case err := <-ack:
		return err
	case <-time.After(3 * time.Second):
		return errors.New("Windows tidak merespons perubahan shortcut (timeout). Shortcut lama tetap dipertahankan bila masih aktif")
	}
}

// Stop unregisters the shortcut and ends the message loop.
func (m *Manager) Stop() {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	tid := m.threadID
	done := m.done
	m.mu.Unlock()

	if err := postThreadMessage(tid, wmAppStop); err != nil {
		return
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

// Current returns the currently registered shortcut, if any.
func (m *Manager) Current() (Hotkey, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.registered {
		return Hotkey{}, false
	}
	out := m.current
	out.Modifiers = append([]string(nil), m.current.Modifiers...)
	return out, true
}

func register(hk Hotkey) error {
	flags := hk.ModFlags() | modNoRepeat
	r1, _, err := procRegisterHotKey.Call(0, hotkeyID, uintptr(flags), uintptr(hk.VK()))
	if r1 == 0 {
		return formatRegisterError(hk, err)
	}
	return nil
}

func unregister() error {
	r1, _, err := procUnregisterHotKey.Call(0, hotkeyID)
	if r1 == 0 {
		return err
	}
	return nil
}

func postThreadMessage(threadID uint32, msg uint32) error {
	r1, _, err := procPostThreadMessageW.Call(uintptr(threadID), uintptr(msg), 0, 0)
	if r1 == 0 {
		return err
	}
	return nil
}

func formatRegisterError(hk Hotkey, err error) error {
	if errors.Is(err, syscall.Errno(1409)) { // ERROR_HOTKEY_ALREADY_REGISTERED
		return fmt.Errorf("shortcut %s sudah digunakan oleh aplikasi lain. Pilih kombinasi lain", hk.Display())
	}
	if errors.Is(err, syscall.Errno(5)) { // ERROR_ACCESS_DENIED
		return fmt.Errorf("Windows menolak pendaftaran shortcut %s (akses ditolak). Pilih kombinasi lain", hk.Display())
	}
	return fmt.Errorf("Windows tidak dapat mendaftarkan shortcut %s: %v", hk.Display(), err)
}
