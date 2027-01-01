//go:build windows

package tray

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

func TestNotifyIconDataABI(t *testing.T) {
	if got := SizeOfNotifyIconData(); got != 976 {
		t.Fatalf("size of NOTIFYICONDATAW = %d, want 976 (64-bit ABI)", got)
	}
	if got := unsafe.Sizeof(notifyIconIdentifier{}); got != 40 {
		t.Fatalf("size of NOTIFYICONIDENTIFIER = %d, want 40 (64-bit ABI)", got)
	}
}

func TestTrayLifecycleAndShellRegistration(t *testing.T) {
	var mu sync.Mutex
	state := "idle"
	setState := func(s string) {
		mu.Lock()
		state = s
		mu.Unlock()
	}
	var toggles atomic.Int32
	m, err := Start(Callbacks{
		OnOpen:   func() {},
		OnToggle: func() { toggles.Add(1) },
		OnExit:   func() {},
		State: func() string {
			mu.Lock()
			defer mu.Unlock()
			return state
		},
	})
	if err != nil {
		t.Skipf("system tray is not available in this session: %v", err)
	}
	defer m.Stop()

	if m.nid.HIcon == 0 {
		t.Fatal("tray icon handle is NULL")
	}
	if _, _, _, _, ok := m.IconRect(); !ok {
		t.Fatal("shell does not report a rectangle for the registered tray icon")
	}

	// State changes must refresh the tooltip via NIM_MODIFY without removing
	// the icon from the shell.
	for _, st := range []string{"listening", "processing", "success", "error", "idle"} {
		setState(st)
		m.Refresh()
		time.Sleep(60 * time.Millisecond)
		if _, _, _, _, ok := m.IconRect(); !ok {
			t.Fatalf("tray icon disappeared after state %q", st)
		}
	}
	if toggles.Load() != 0 {
		t.Fatal("callbacks must not fire without user interaction")
	}
}
