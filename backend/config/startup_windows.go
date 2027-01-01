//go:build windows

package config

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// SetLaunchAtStartup adds or removes the current executable from the
// per-user Windows Run key (HKCU), so no administrator rights are needed.
func SetLaunchAtStartup(enabled bool, exePath string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("buka registry startup: %w", err)
	}
	defer key.Close()

	if !enabled {
		if err := key.DeleteValue(startupRegVal); err != nil && err != registry.ErrNotExist {
			return fmt.Errorf("hapus startup TinyType: %w", err)
		}
		return nil
	}
	if strings.TrimSpace(exePath) == "" {
		return fmt.Errorf("lokasi executable tidak diketahui")
	}
	command := `"` + exePath + `"`
	if err := key.SetStringValue(startupRegVal, command); err != nil {
		return fmt.Errorf("tulis startup TinyType: %w", err)
	}
	return nil
}

// IsLaunchAtStartupEnabled reports whether the Run value exists and points at
// exePath.
func IsLaunchAtStartupEnabled(exePath string) bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	val, _, err := key.GetStringValue(startupRegVal)
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.Trim(strings.TrimSpace(val), `"`), exePath)
}
