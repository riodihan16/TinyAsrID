package keyboard

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestNormalizeAndDisplay(t *testing.T) {
	cases := []struct {
		in      Hotkey
		display string
	}{
		{Hotkey{Modifiers: []string{"ctrl"}, Key: "space"}, "Ctrl + Space"},
		{Hotkey{Modifiers: []string{"shift", "ctrl"}, Key: "d"}, "Ctrl + Shift + D"},
		{Hotkey{Modifiers: []string{"ALT", "SHIFT"}, Key: "A"}, "Alt + Shift + A"},
		{Hotkey{Modifiers: []string{"win", "ctrl"}, Key: "F12"}, "Ctrl + Win + F12"},
		{Hotkey{Modifiers: []string{"ctrl", "ctrl", "alt"}, Key: "pageup"}, "Ctrl + Alt + Page Up"},
		{Hotkey{Modifiers: []string{"ctrl"}, Key: "arrowleft"}, "Ctrl + ←"},
	}
	for _, tc := range cases {
		norm, err := tc.in.Normalize()
		if err != nil {
			t.Fatalf("Normalize(%v): %v", tc.in, err)
		}
		if got := norm.Display(); got != tc.display {
			t.Fatalf("Display(%v) = %q, want %q", tc.in, got, tc.display)
		}
	}
}

func TestNormalizeRejectsInvalid(t *testing.T) {
	invalid := []Hotkey{
		{Modifiers: nil, Key: "SPACE"},
		{Modifiers: []string{"CTRL"}, Key: ""},
		{Modifiers: []string{"CTRL"}, Key: "CTRL"},
		{Modifiers: []string{"HYPER"}, Key: "SPACE"},
		{Modifiers: []string{"CTRL"}, Key: "F25"},
		{Modifiers: []string{"CTRL"}, Key: "?"},
	}
	for _, hk := range invalid {
		if _, err := hk.Normalize(); err == nil {
			t.Fatalf("expected %+v to be rejected", hk)
		}
	}
}

func TestSupportedKeysCoverRequirement(t *testing.T) {
	keys := map[string]bool{}
	for _, k := range SupportedKeys() {
		keys[k] = true
	}
	for _, k := range []string{"A", "Z", "0", "9", "F1", "F24", "SPACE", "TAB", "INSERT", "HOME", "END", "PAGEUP", "PAGEDOWN", "UP", "DOWN", "LEFT", "RIGHT"} {
		if !keys[k] {
			t.Fatalf("missing supported key %s", k)
		}
	}
}

func TestManagerRegistersUpdatesAndStops(t *testing.T) {
	var triggers atomic.Int32
	m := NewManager(func() { triggers.Add(1) })

	// Ctrl+Shift+F19 is unlikely to be taken by another process.
	first := Hotkey{Modifiers: []string{"CTRL", "SHIFT"}, Key: "F19"}
	if err := m.Start(first); err != nil {
		t.Skipf("Windows menolak RegisterHotKey di lingkungan ini: %v", err)
	}
	defer m.Stop()

	cur, ok := m.Current()
	if !ok || cur.Display() != "Ctrl + Shift + F19" {
		t.Fatalf("current = %+v ok=%v", cur, ok)
	}

	second := Hotkey{Modifiers: []string{"ALT", "SHIFT"}, Key: "F20"}
	if err := m.Update(second); err != nil {
		t.Fatalf("Update: %v", err)
	}
	cur, ok = m.Current()
	if !ok || cur.Display() != "Alt + Shift + F20" {
		t.Fatalf("current after update = %+v ok=%v", cur, ok)
	}

	// Updating to the same shortcut must be a harmless no-op.
	if err := m.Update(second); err != nil {
		t.Fatalf("Update same: %v", err)
	}

	// Restore the default as the final state.
	if err := m.Update(DefaultHotkey()); err != nil {
		t.Fatalf("Update default: %v", err)
	}

	// Posting WM_HOTKEY to the loop thread must invoke the callback.
	// (This tests dispatch without depending on synthetic keyboard input.)
	m.mu.Lock()
	tid := m.threadID
	m.mu.Unlock()
	if err := postThreadMessage(tid, wmHotkey); err != nil {
		t.Fatalf("post WM_HOTKEY: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for triggers.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if triggers.Load() == 0 {
		t.Fatalf("WM_HOTKEY dispatch did not call trigger")
	}

	m.Stop()
	if _, ok := m.Current(); ok {
		t.Fatalf("shortcut still registered after Stop")
	}
}

func TestManagerUpdateRejectsInvalidAndKeepsOld(t *testing.T) {
	m := NewManager(func() {})
	if err := m.Start(DefaultHotkey()); err != nil {
		t.Skipf("RegisterHotKey unavailable: %v", err)
	}
	defer m.Stop()
	err := m.Update(Hotkey{Modifiers: []string{"CTRL"}, Key: "NOTAKEY"})
	if err == nil {
		t.Fatal("expected invalid key error")
	}
	if cur, ok := m.Current(); !ok || cur.Display() != "Ctrl + Space" {
		t.Fatalf("old shortcut was not kept: %+v ok=%v", cur, ok)
	}
}

// TestHelperHotkeyHolder is not a real test: it is the child process used by
// TestConflictWhenOtherProcessOwnsShortcut. Windows scopes RegisterHotKey
// conflicts per process/thread, so the competing registration must live in
// another process to reproduce the real-world conflict.
func TestHelperHotkeyHolder(t *testing.T) {
	if os.Getenv("TINYTYPE_HOTKEY_HELPER") != "1" {
		return
	}
	runtime.LockOSThread()
	hk := Hotkey{Modifiers: []string{"CTRL", "ALT", "SHIFT"}, Key: "F18"}
	if err := register(hk); err != nil {
		fmt.Println("ERROR", err)
		os.Exit(2)
	}
	fmt.Println("READY")
	select {}
}

func TestConflictWhenOtherProcessOwnsShortcut(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	cmd := exec.Command(exe, "-test.run=^TestHelperHotkeyHolder$", "-test.v")
	cmd.Env = append(os.Environ(), "TINYTYPE_HOTKEY_HELPER=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()

	reader := bufio.NewReader(stdout)
	var line string
	for i := 0; i < 20; i++ {
		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatalf("helper did not start: %v", err)
		}
		if strings.HasPrefix(line, "ERROR") {
			t.Skipf("RegisterHotKey unavailable in helper: %s", strings.TrimSpace(line))
		}
		if strings.HasPrefix(line, "READY") {
			break
		}
	}

	hk := Hotkey{Modifiers: []string{"CTRL", "ALT", "SHIFT"}, Key: "F18"}
	m := NewManager(func() {})
	err = m.Start(hk)
	if err == nil {
		m.Stop()
		t.Fatal("expected registration to fail while another process owns the shortcut")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "sudah digunakan") {
		t.Fatalf("unexpected conflict error: %v", err)
	}
	if _, ok := m.Current(); ok {
		t.Fatal("failed registration must not leave a shortcut registered")
	}
}

func TestFormatRegisterError(t *testing.T) {
	hk := Hotkey{Modifiers: []string{"CTRL"}, Key: "SPACE"}
	if got := formatRegisterError(hk, syscall.Errno(1409)).Error(); !strings.Contains(got, "sudah digunakan") {
		t.Fatalf("unexpected error text: %s", got)
	}
}

func TestStartInvalidHotkeyDoesNotStart(t *testing.T) {
	m := NewManager(func() {})
	if err := m.Start(Hotkey{Modifiers: []string{"CTRL"}, Key: "??"}); err == nil {
		t.Fatal("expected validation error")
	}
	if _, ok := m.Current(); ok {
		t.Fatal("invalid hotkey should not be registered")
	}
}
