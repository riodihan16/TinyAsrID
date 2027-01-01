package config

import (
	"os"
	"strings"
	"testing"

	"tinytype/backend/keyboard"
)

func TestDefaultIsValidAndCtrlSpace(t *testing.T) {
	cfg := Default()
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("default invalid: %v", err)
	}
	if cfg.Hotkey.Display() != "Ctrl + Space" {
		t.Fatalf("default hotkey = %q", cfg.Hotkey.Display())
	}
	if cfg.Language != "id" || !cfg.RestoreClipboard || !cfg.ShowIndicator || cfg.InputGain != 1.0 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestSaveLoadRoundTripAndPersistence(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	cfg := Default()
	cfg.Hotkey = keyboard.Hotkey{Modifiers: []string{"CTRL", "SHIFT"}, Key: "D"}
	cfg.Language = "ms"
	cfg.MicrophoneID = "mic-123"
	cfg.MicrophoneName = "USB Audio Device"
	cfg.StartMinimized = true
	cfg.LaunchAtStartup = true
	cfg.RestoreClipboard = false
	cfg.ShowIndicator = false
	cfg.InputGain = 1.75

	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Hotkey.Display() != "Ctrl + Shift + D" {
		t.Fatalf("hotkey = %q", loaded.Hotkey.Display())
	}
	if loaded.MicrophoneID != "mic-123" || loaded.MicrophoneName != "USB Audio Device" {
		t.Fatalf("microphone not persisted: %+v", loaded)
	}
	if loaded.Language != "ms" || !loaded.StartMinimized || !loaded.LaunchAtStartup || loaded.RestoreClipboard || loaded.ShowIndicator || loaded.InputGain != 1.75 {
		t.Fatalf("fields not persisted: %+v", loaded)
	}

	// A brand-new store on the same directory simulates an app restart.
	again, err := NewStore(dir).Load()
	if err != nil || again.Hotkey.Display() != "Ctrl + Shift + D" {
		t.Fatalf("restart persistence failed: %+v err=%v", again, err)
	}
}

func TestMissingConfigReturnsDefault(t *testing.T) {
	cfg, err := NewStore(t.TempDir()).Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Hotkey.Display() != "Ctrl + Space" {
		t.Fatalf("unexpected default: %+v", cfg)
	}
}

func TestCorruptConfigIsBackedUp(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if err := os.WriteFile(store.ConfigPath(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err == nil {
		t.Fatal("expected error for corrupt config")
	}
	if cfg.Hotkey.Display() != "Ctrl + Space" {
		t.Fatalf("should fall back to default: %+v", cfg)
	}
	matches, _ := os.ReadDir(dir)
	found := false
	for _, m := range matches {
		if strings.HasPrefix(m.Name(), "config.corrupt-") {
			found = true
		}
	}
	if !found {
		t.Fatal("corrupt config backup was not created")
	}
}

func TestNormalizeRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"no modifier", func(c *Config) { c.Hotkey = keyboard.Hotkey{Key: "SPACE"} }},
		{"unsupported key", func(c *Config) { c.Hotkey = keyboard.Hotkey{Modifiers: []string{"CTRL"}, Key: "F25"} }},
		{"unsupported language", func(c *Config) { c.Language = "en" }},
		{"gain too low", func(c *Config) { c.InputGain = 0.1 }},
		{"gain too high", func(c *Config) { c.InputGain = 9 }},
	}
	for _, tc := range cases {
		cfg := Default()
		tc.mutate(&cfg)
		if err := cfg.Normalize(); err == nil {
			t.Fatalf("%s: expected validation error", tc.name)
		}
	}
}

func TestOlderConfigWithoutShowIndicatorDefaultsToTrue(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	// A pre-indicator config.json has no "showIndicator" field.
	legacy := `{"hotkey":{"modifiers":["CTRL"],"key":"SPACE"},"microphoneId":"","microphoneName":"","language":"id","startMinimized":false,"launchAtStartup":false,"restoreClipboard":true,"inputGain":1}`
	if err := os.WriteFile(store.ConfigPath(), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.ShowIndicator {
		t.Fatal("legacy config should default showIndicator to true")
	}
}

func TestZeroGainLoadsAsDefault(t *testing.T) {
	cfg := Config{Hotkey: keyboard.DefaultHotkey(), Language: "id"}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	if cfg.InputGain != 1.0 {
		t.Fatalf("zero gain should become 1.0, got %v", cfg.InputGain)
	}
}

func TestHistoryAddLimitPersistClear(t *testing.T) {
	store := NewStore(t.TempDir())
	for i := 0; i < MaxHistory+5; i++ {
		entry := HistoryEntry{ID: "id", Text: "teks", Injected: true}
		// AddHistory is O(n) per call; 55 calls on a temp file is negligible.
		if _, err := store.AddHistory(entry); err != nil {
			t.Fatalf("AddHistory: %v", err)
		}
	}
	entries, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if len(entries) != MaxHistory {
		t.Fatalf("history length = %d, want %d", len(entries), MaxHistory)
	}
	if err := store.ClearHistory(); err != nil {
		t.Fatalf("ClearHistory: %v", err)
	}
	entries, err = store.LoadHistory()
	if err != nil || len(entries) != 0 {
		t.Fatalf("after clear: len=%d err=%v", len(entries), err)
	}
}
