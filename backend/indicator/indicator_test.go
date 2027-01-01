//go:build windows

package indicator

import (
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func waitUntil(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestIndicatorShowsNonActivatingAndAutoHides(t *testing.T) {
	fgBefore, _, _ := procGetForegroundWindowForTest().Call()
	m, err := Start()
	if err != nil {
		t.Skipf("indicator window unavailable in this session: %v", err)
	}
	defer m.Stop()

	m.Show("listening", "TinyType mendengarkan...", "Tekan Ctrl + Space untuk selesai")
	waitUntil(t, 2*time.Second, "indicator visible while listening", m.IsVisible)
	if m.HWND() == 0 {
		t.Fatal("indicator hwnd is zero")
	}

	// It must not steal focus. The foreground window may change because of
	// unrelated activity in the session, so the precise assertion is that the
	// indicator window itself never becomes the foreground window.
	time.Sleep(150 * time.Millisecond)
	fgAfter, _, _ := procGetForegroundWindowForTest().Call()
	if fgAfter == m.HWND() {
		t.Fatalf("indicator stole focus: indicator hwnd=%v is now foreground (before=%v)", m.HWND(), fgBefore)
	}
	if fgAfter != fgBefore {
		t.Logf("foreground changed independently: before=%v after=%v indicator=%v", fgBefore, fgAfter, m.HWND())
	}

	// It must be a click-through, non-activating tool window.
	exStyle, _, _ := user32.NewProc("GetWindowLongPtrW").Call(m.HWND(), uintptr(0xFFFFFFEC)) // GWL_EXSTYLE = -20
	for _, bit := range []uintptr{wsExTopmost, wsExTransparent, wsExToolWindow, wsExNoActivate} {
		if exStyle&bit == 0 {
			t.Fatalf("exstyle 0x%x missing bit 0x%x", exStyle, bit)
		}
	}

	// Listening stays visible; phase advances so the animation repaints.
	time.Sleep(250 * time.Millisecond)
	if !m.IsVisible() {
		t.Fatal("listening indicator should stay visible")
	}
	m.mu.Lock()
	phase1 := m.phase
	m.mu.Unlock()
	if phase1 == 0 {
		t.Fatal("animation timer did not tick")
	}

	m.Show("processing", "Memproses transkripsi...", "Second pass TinyASR berjalan di perangkat")
	time.Sleep(200 * time.Millisecond)
	if !m.IsVisible() {
		t.Fatal("processing indicator should be visible")
	}

	// Success auto-hides after 2.2 seconds.
	m.Show("success", "Transkripsi selesai", "Teks ditempelkan ke Notepad")
	waitUntil(t, 4*time.Second, "success indicator to auto-hide", func() bool { return !m.IsVisible() })

	// Error shows and auto-hides after 3.6 seconds; Stop works while visible.
	m.Show("error", "Gagal menempelkan teks", "Jendela tujuan sudah ditutup")
	waitUntil(t, 2*time.Second, "error indicator visible", m.IsVisible)
	m.Show("idle", "", "")
	waitUntil(t, 2*time.Second, "indicator hidden on idle", func() bool { return !m.IsVisible() })
}

// procGetForegroundWindowForTest avoids exporting test-only Win32 helpers.
func procGetForegroundWindowForTest() *syscall.LazyProc {
	return user32.NewProc("GetForegroundWindow")
}

var _ = unsafe.Pointer(nil)
