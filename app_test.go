package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"tinytype/backend/config"
	"tinytype/backend/dictation"
	"tinytype/backend/keyboard"
)

func TestHelperHoldHotkey(t *testing.T) {
	if os.Getenv("TINYTYPE_APP_HOTKEY_HELPER") != "1" {
		return
	}
	m := keyboard.NewManager(func() {})
	hk := keyboard.Hotkey{Modifiers: []string{"ALT", "SHIFT"}, Key: "F17"}
	if err := m.Start(hk); err != nil {
		fmt.Println("ERROR", err)
		os.Exit(2)
	}
	fmt.Println("READY")
	select {}
}

func TestInstallWithFallbackWhenDesiredIsTaken(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	cmd := exec.Command(exe, "-test.run=^TestHelperHoldHotkey$", "-test.v")
	cmd.Env = append(os.Environ(), "TINYTYPE_APP_HOTKEY_HELPER=1")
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
	for i := 0; i < 20; i++ {
		line, err := reader.ReadString('\n')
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

	desired := keyboard.Hotkey{Modifiers: []string{"ALT", "SHIFT"}, Key: "F17"}
	m := keyboard.NewManager(func() {})
	defer m.Stop()

	active, warning, ok := installWithFallback(m, desired)
	if !ok {
		t.Fatalf("expected a fallback to be registered, warning=%q", warning)
	}
	if active.Display() == desired.Display() {
		t.Fatalf("desired shortcut was held by another process but got registered? active=%s", active.Display())
	}
	if !strings.Contains(warning, "Sementara menggunakan") || !strings.Contains(warning, desired.Display()) {
		t.Fatalf("unexpected warning: %q", warning)
	}
	cur, registered := m.Current()
	if !registered || cur.Display() != active.Display() {
		t.Fatalf("manager current=%q registered=%v, want %q", cur.Display(), registered, active.Display())
	}
	t.Logf("desired %s unavailable; fallback active: %s", desired.Display(), active.Display())
}

func TestSaveConfigAppliesHotkeyAndPersists(t *testing.T) {
	store := config.NewStore(t.TempDir())
	cfg := config.Default()
	cfg.Hotkey = keyboard.Hotkey{Modifiers: []string{"ALT", "SHIFT"}, Key: "F17"}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("seed Save: %v", err)
	}

	svc := dictation.NewService(cfg, nil, nil, nil, store, nil)
	startupCalls := 0
	startupEnabled := false
	a := &App{
		store: store,
		cfg:   cfg,
		svc:   svc,
		startupFn: func(enabled bool, exePath string) error {
			startupCalls++
			startupEnabled = enabled
			return nil
		},
	}
	a.hotkeyMgr = a.newHotkeyManager()
	if err := a.hotkeyMgr.Start(cfg.Hotkey); err != nil {
		t.Skipf("RegisterHotKey unavailable: %v", err)
	}
	defer a.hotkeyMgr.Stop()

	next := cfg
	next.Hotkey = keyboard.Hotkey{Modifiers: []string{"ALT", "SHIFT"}, Key: "F16"}
	next.Language = "ms"
	next.MicrophoneID = "mic-abc"
	next.MicrophoneName = "Mikrofon Uji"
	next.StartMinimized = true
	next.LaunchAtStartup = true
	next.RestoreClipboard = false
	next.ShowIndicator = false
	next.InputGain = 1.75

	saved, err := a.SaveConfig(next)
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if saved.Hotkey.Display() != "Alt + Shift + F16" {
		t.Fatalf("saved hotkey = %q", saved.Hotkey.Display())
	}
	if startupCalls != 1 || !startupEnabled {
		t.Fatalf("startupFn calls=%d enabled=%v", startupCalls, startupEnabled)
	}
	if cur, ok := a.hotkeyMgr.Current(); !ok || cur.Display() != "Alt + Shift + F16" {
		t.Fatalf("registered hotkey = %q ok=%v", cur.Display(), ok)
	}

	reloaded, err := config.NewStore(store.Dir).Load()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Hotkey.Display() != "Alt + Shift + F16" || reloaded.Language != "ms" ||
		reloaded.MicrophoneID != "mic-abc" || reloaded.MicrophoneName != "Mikrofon Uji" ||
		!reloaded.StartMinimized || !reloaded.LaunchAtStartup || reloaded.RestoreClipboard || reloaded.ShowIndicator || reloaded.InputGain != 1.75 {
		t.Fatalf("persisted config mismatch: %+v", reloaded)
	}

	// An invalid shortcut must be rejected and leave the previous one in place.
	bad := saved
	bad.Hotkey = keyboard.Hotkey{Modifiers: []string{"CTRL"}, Key: "NOTAKEY"}
	if _, err := a.SaveConfig(bad); err == nil {
		t.Fatal("expected invalid hotkey error")
	}
	if cur, ok := a.hotkeyMgr.Current(); !ok || cur.Display() != "Alt + Shift + F16" {
		t.Fatalf("previous hotkey not kept: %q ok=%v", cur.Display(), ok)
	}
	still, _ := store.Load()
	if still.Hotkey.Display() != "Alt + Shift + F16" {
		t.Fatalf("failed save modified config: %q", still.Hotkey.Display())
	}
}

func TestSaveConfigUnchangedWorks(t *testing.T) {
	store := config.NewStore(t.TempDir())
	cfg := config.Default()
	svc := dictation.NewService(cfg, nil, nil, nil, store, nil)
	a := &App{store: store, cfg: cfg, svc: svc, startupFn: func(bool, string) error { return nil }}
	if _, err := a.SaveConfig(cfg); err != nil {
		t.Fatalf("unchanged save should work: %v", err)
	}
}

func TestIndicatorContentFollowsDictationState(t *testing.T) {
	cases := []struct {
		name      string
		st        dictation.StateUpdate
		shortcut  string
		wantState string
		wantTitle string
		wantSub   string
	}{
		{"listening uses active shortcut", dictation.StateUpdate{State: dictation.StateListening}, "Ctrl + Shift + D", "listening", "TinyType mendengarkan...", "Tekan Ctrl + Shift + D untuk selesai"},
		{"listening fallback shortcut", dictation.StateUpdate{State: dictation.StateListening}, "", "listening", "TinyType mendengarkan...", "Tekan Ctrl + Space untuk selesai"},
		{"processing", dictation.StateUpdate{State: dictation.StateProcessing}, "Ctrl + Space", "processing", "Memproses transkripsi...", "Second pass TinyASR berjalan lokal di perangkat"},
		{"success", dictation.StateUpdate{State: dictation.StateSuccess, Message: "Transkripsi selesai", Hint: "Teks ditempelkan ke Notepad"}, "Ctrl + Space", "success", "Transkripsi selesai", "Teks ditempelkan ke Notepad"},
		{"success empty transcript", dictation.StateUpdate{State: dictation.StateSuccess, Message: "Tidak ada ucapan terdeteksi", Hint: "Tidak ada teks yang ditempelkan"}, "Ctrl + Space", "success", "Tidak ada ucapan terdeteksi", "Tidak ada teks yang ditempelkan"},
		{"error", dictation.StateUpdate{State: dictation.StateError, Message: "Gagal menempelkan teks", Hint: "Jendela tujuan sudah ditutup"}, "Ctrl + Space", "error", "Gagal menempelkan teks", "Jendela tujuan sudah ditutup"},
		{"idle hides", dictation.StateUpdate{State: dictation.StateIdle, Message: "Siap digunakan"}, "Ctrl + Space", "hidden", "", ""},
		{"loading hides", dictation.StateUpdate{State: dictation.StateLoading}, "Ctrl + Space", "hidden", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state, title, sub := indicatorContent(tc.st, tc.shortcut)
			if state != tc.wantState || title != tc.wantTitle || sub != tc.wantSub {
				t.Fatalf("got (%q, %q, %q), want (%q, %q, %q)", state, title, sub, tc.wantState, tc.wantTitle, tc.wantSub)
			}
		})
	}
}
