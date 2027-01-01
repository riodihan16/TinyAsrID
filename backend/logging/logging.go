// Package logging writes TinyType diagnostics to
// %LOCALAPPDATA%\TinyType\logs\tinytype.log.
//
// Privacy rule: callers must never log raw microphone audio or transcript text.
// Log messages carry event names, durations, counts, window titles and error
// strings only.
package logging

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
)

var (
	mu     sync.Mutex
	logger *log.Logger
	file   *os.File
	path   string
)

const maxLogBytes = 5 * 1024 * 1024

// Init opens (and rotates when needed) the log file. Calling it again closes
// the previous file first.
func Init(dir string) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = file.Close()
		file = nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("buat folder log: %w", err)
	}
	p := filepath.Join(dir, "tinytype.log")
	if st, err := os.Stat(p); err == nil && st.Size() > maxLogBytes {
		_ = os.Remove(p + ".old")
		_ = os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("buka file log: %w", err)
	}
	file = f
	path = p
	logger = log.New(f, "", log.Ldate|log.Ltime|log.Lmicroseconds)
	return p, nil
}

// Path returns the active log file path.
func Path() string {
	mu.Lock()
	defer mu.Unlock()
	return path
}

// Close flushes and closes the log file.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = file.Close()
		file = nil
	}
}

func write(level, format string, args ...any) {
	mu.Lock()
	defer mu.Unlock()
	if logger == nil {
		return
	}
	logger.Printf("%s %s", level, fmt.Sprintf(format, args...))
}

// Infof logs an informational line.
func Infof(format string, args ...any) { write("INFO", format, args...) }

// Warnf logs a warning line.
func Warnf(format string, args ...any) { write("WARN", format, args...) }

// Errorf logs an error line.
func Errorf(format string, args ...any) { write("ERROR", format, args...) }
