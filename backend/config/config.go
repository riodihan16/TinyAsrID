// Package config persists TinyType settings and transcription history under
// %LOCALAPPDATA%\TinyType (or an injected directory in tests).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tinytype/backend/keyboard"
)

const (
	AppName       = "TinyType"
	AppVersion    = "1.0.0"
	DefaultLang   = "id"
	MinInputGain  = 0.25
	MaxInputGain  = 3.0
	MaxHistory    = 50
	configFile    = "config.json"
	historyFile   = "history.json"
	startupRegVal = "TinyType"
)

// SupportedLanguage describes a language available in the migrated id-ms pack.
type SupportedLanguage struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// SupportedLanguages lists the languages available in models/id-ms.tzf.
func SupportedLanguages() []SupportedLanguage {
	return []SupportedLanguage{
		{Code: "id", Label: "Bahasa Indonesia"},
		{Code: "ms", Label: "Bahasa Melayu"},
	}
}

// Config is the persisted application configuration.
type Config struct {
	Hotkey           keyboard.Hotkey `json:"hotkey"`
	MicrophoneID     string          `json:"microphoneId"`
	MicrophoneName   string          `json:"microphoneName"`
	Language         string          `json:"language"`
	StartMinimized   bool            `json:"startMinimized"`
	LaunchAtStartup  bool            `json:"launchAtStartup"`
	RestoreClipboard bool            `json:"restoreClipboard"`
	ShowIndicator    bool            `json:"showIndicator"`
	InputGain        float64         `json:"inputGain"`
}

// Default returns the documented defaults: Ctrl+Space, Indonesian, clipboard
// restoration on, floating background indicator on, default microphone, 1.0x
// gain.
func Default() Config {
	return Config{
		Hotkey:           keyboard.DefaultHotkey(),
		Language:         DefaultLang,
		RestoreClipboard: true,
		ShowIndicator:    true,
		InputGain:        1.0,
	}
}

// Normalize validates and canonicalizes a config in place.
func (c *Config) Normalize() error {
	hk, err := c.Hotkey.Normalize()
	if err != nil {
		return fmt.Errorf("shortcut global tidak valid: %w", err)
	}
	c.Hotkey = hk

	c.Language = strings.ToLower(strings.TrimSpace(c.Language))
	if c.Language == "" {
		c.Language = DefaultLang
	}
	validLang := false
	for _, l := range SupportedLanguages() {
		if l.Code == c.Language {
			validLang = true
			break
		}
	}
	if !validLang {
		return fmt.Errorf("bahasa %q tidak didukung oleh model yang terpasang", c.Language)
	}

	if c.InputGain == 0 {
		c.InputGain = 1.0
	}
	if c.InputGain < MinInputGain || c.InputGain > MaxInputGain {
		return fmt.Errorf("level masukan harus antara %.2f dan %.2f", MinInputGain, MaxInputGain)
	}
	c.MicrophoneID = strings.TrimSpace(c.MicrophoneID)
	c.MicrophoneName = strings.TrimSpace(c.MicrophoneName)
	return nil
}

// LanguageLabel returns the display name of a language code.
func LanguageLabel(code string) string {
	for _, l := range SupportedLanguages() {
		if l.Code == code {
			return l.Label
		}
	}
	return code
}

// Store reads and writes TinyType files in one directory.
type Store struct {
	Dir string
}

// NewStore creates a store rooted at dir.
func NewStore(dir string) *Store {
	return &Store{Dir: dir}
}

// DefaultDir is %LOCALAPPDATA%\TinyType.
func DefaultDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if d, err := os.UserConfigDir(); err == nil {
			base = d
		} else {
			base = "."
		}
	}
	return filepath.Join(base, "TinyType")
}

// ConfigPath is the config file location.
func (s *Store) ConfigPath() string { return filepath.Join(s.Dir, configFile) }

// HistoryPath is the history file location.
func (s *Store) HistoryPath() string { return filepath.Join(s.Dir, historyFile) }

// LogDir is the log directory.
func (s *Store) LogDir() string { return filepath.Join(s.Dir, "logs") }

// ModelDir is where first-run model downloads are stored.
func (s *Store) ModelDir() string { return filepath.Join(s.Dir, "models") }

// Load reads config.json. A missing file yields Default with nil error. A
// corrupt file is preserved as config.corrupt-<timestamp>.json and an error is
// returned together with Default so callers can log and keep starting.
func (s *Store) Load() (Config, error) {
	data, err := os.ReadFile(s.ConfigPath())
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("baca konfigurasi: %w", err)
	}
	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		backup := filepath.Join(s.Dir, fmt.Sprintf("config.corrupt-%d.json", time.Now().Unix()))
		_ = os.WriteFile(backup, data, 0o600)
		return Default(), fmt.Errorf("konfigurasi rusak (disalin ke %s): %w", backup, err)
	}
	if err := cfg.Normalize(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Save validates and atomically writes config.json.
func (s *Store) Save(cfg Config) error {
	if err := cfg.Normalize(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return fmt.Errorf("buat folder konfigurasi: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.ConfigPath(), append(data, '\n'))
}

// HistoryEntry is one finished dictation.
type HistoryEntry struct {
	ID                string `json:"id"`
	Text              string `json:"text"`
	CreatedAt         string `json:"createdAt"`
	DurationMs        int64  `json:"durationMs"`
	Language          string `json:"language"`
	Injected          bool   `json:"injected"`
	CopiedToClipboard bool   `json:"copiedToClipboard"`
	Target            string `json:"target"`
}

// LoadHistory returns history, newest first. A missing or corrupt file yields
// an empty list and, for corrupt files, an error.
func (s *Store) LoadHistory() ([]HistoryEntry, error) {
	data, err := os.ReadFile(s.HistoryPath())
	if errors.Is(err, os.ErrNotExist) {
		return []HistoryEntry{}, nil
	}
	if err != nil {
		return []HistoryEntry{}, fmt.Errorf("baca riwayat: %w", err)
	}
	var entries []HistoryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return []HistoryEntry{}, fmt.Errorf("riwayat rusak: %w", err)
	}
	if entries == nil {
		entries = []HistoryEntry{}
	}
	return entries, nil
}

// AddHistory prepends an entry and keeps at most MaxHistory entries.
func (s *Store) AddHistory(entry HistoryEntry) ([]HistoryEntry, error) {
	entries, err := s.LoadHistory()
	if err != nil {
		entries = []HistoryEntry{}
	}
	if entry.CreatedAt == "" {
		entry.CreatedAt = time.Now().Format(time.RFC3339)
	}
	entries = append([]HistoryEntry{entry}, entries...)
	if len(entries) > MaxHistory {
		entries = entries[:MaxHistory]
	}
	return entries, s.saveHistory(entries)
}

// ClearHistory removes all history entries.
func (s *Store) ClearHistory() error {
	return s.saveHistory([]HistoryEntry{})
}

func (s *Store) saveHistory(entries []HistoryEntry) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	if entries == nil {
		entries = []HistoryEntry{}
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.HistoryPath(), append(data, '\n'))
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
