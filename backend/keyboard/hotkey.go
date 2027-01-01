// Package keyboard owns the single global activation shortcut. It validates
// shortcuts, maps friendly key names to Windows virtual-key codes, and
// registers the hotkey through RegisterHotKey/UnregisterHotKey on a dedicated
// message-loop thread.
package keyboard

import (
	"fmt"
	"sort"
	"strings"
)

// Modifier names in canonical display order.
const (
	ModCtrl  = "CTRL"
	ModAlt   = "ALT"
	ModShift = "SHIFT"
	ModWin   = "WIN"
)

// Hotkey is the persisted shortcut shape: {"modifiers":["CTRL"],"key":"SPACE"}.
type Hotkey struct {
	Modifiers []string `json:"modifiers"`
	Key       string   `json:"key"`
}

// DefaultHotkey is Ctrl + Space, the documented default.
func DefaultHotkey() Hotkey {
	return Hotkey{Modifiers: []string{ModCtrl}, Key: "SPACE"}
}

// Modifier display order is Ctrl, Alt, Shift, Win.
var modifierOrder = []string{ModCtrl, ModAlt, ModShift, ModWin}

// keyToVK is the complete set of keys TinyType accepts. Single letters and
// digits are added in init.
var keyToVK = map[string]uint32{
	"SPACE":     0x20,
	"TAB":       0x09,
	"ENTER":     0x0D,
	"ESCAPE":    0x1B,
	"BACKSPACE": 0x08,
	"INSERT":    0x2D,
	"DELETE":    0x2E,
	"HOME":      0x24,
	"END":       0x23,
	"PAGEUP":    0x21,
	"PAGEDOWN":  0x22,
	"UP":        0x26,
	"DOWN":      0x28,
	"LEFT":      0x25,
	"RIGHT":     0x27,
}

func init() {
	for c := 'A'; c <= 'Z'; c++ {
		keyToVK[string(c)] = uint32(c)
	}
	for c := '0'; c <= '9'; c++ {
		keyToVK[string(c)] = uint32(c)
	}
	for i := 1; i <= 24; i++ {
		keyToVK[fmt.Sprintf("F%d", i)] = uint32(0x70 + i - 1)
	}
}

var keyAliases = map[string]string{
	"SPACEBAR":   "SPACE",
	"RETURN":     "ENTER",
	"ESC":        "ESCAPE",
	"DEL":        "DELETE",
	"INS":        "INSERT",
	"PAGE UP":    "PAGEUP",
	"PAGE DOWN":  "PAGEDOWN",
	"ARROWUP":    "UP",
	"ARROWDOWN":  "DOWN",
	"ARROWLEFT":  "LEFT",
	"ARROWRIGHT": "RIGHT",
}

var modifierAliases = map[string]string{
	"CTRL":    ModCtrl,
	"CONTROL": ModCtrl,
	"ALT":     ModAlt,
	"SHIFT":   ModShift,
	"WIN":     ModWin,
	"WINDOWS": ModWin,
	"META":    ModWin,
	"SUPER":   ModWin,
}

// SupportedKeys returns all accepted key names in a stable order.
func SupportedKeys() []string {
	keys := []string{
		"SPACE", "TAB", "ENTER", "ESCAPE", "BACKSPACE", "INSERT", "DELETE",
		"HOME", "END", "PAGEUP", "PAGEDOWN", "UP", "DOWN", "LEFT", "RIGHT",
	}
	for c := 'A'; c <= 'Z'; c++ {
		keys = append(keys, string(c))
	}
	for c := '0'; c <= '9'; c++ {
		keys = append(keys, string(c))
	}
	for i := 1; i <= 24; i++ {
		keys = append(keys, fmt.Sprintf("F%d", i))
	}
	return keys
}

// SupportedModifiers returns the accepted modifier names.
func SupportedModifiers() []string {
	return append([]string(nil), modifierOrder...)
}

// Normalize validates a hotkey and returns a canonical copy: uppercase
// modifiers in Ctrl, Alt, Shift, Win order with duplicates removed, and an
// uppercase canonical key name. At least one modifier is required so a plain
// letter cannot be swallowed globally.
func (h Hotkey) Normalize() (Hotkey, error) {
	seen := map[string]bool{}
	for _, raw := range h.Modifiers {
		mod, ok := modifierAliases[strings.ToUpper(strings.TrimSpace(raw))]
		if !ok {
			return Hotkey{}, fmt.Errorf("modifier %q tidak didukung. Gunakan Ctrl, Alt, Shift, atau Win", raw)
		}
		seen[mod] = true
	}
	mods := make([]string, 0, len(seen))
	for _, mod := range modifierOrder {
		if seen[mod] {
			mods = append(mods, mod)
		}
	}
	if len(mods) == 0 {
		return Hotkey{}, fmt.Errorf("shortcut harus memiliki minimal satu modifier (Ctrl, Alt, Shift, atau Win)")
	}

	key := strings.ToUpper(strings.TrimSpace(h.Key))
	if alias, ok := keyAliases[key]; ok {
		key = alias
	}
	if key == "" {
		return Hotkey{}, fmt.Errorf("tombol shortcut belum dipilih")
	}
	if _, isModifier := modifierAliases[key]; isModifier {
		return Hotkey{}, fmt.Errorf("tombol shortcut tidak boleh berupa modifier saja")
	}
	if _, ok := keyToVK[key]; !ok {
		return Hotkey{}, fmt.Errorf("tombol %q tidak didukung", h.Key)
	}
	sort.SliceStable(mods, func(i, j int) bool {
		return modifierIndex(mods[i]) < modifierIndex(mods[j])
	})
	return Hotkey{Modifiers: mods, Key: key}, nil
}

func modifierIndex(mod string) int {
	for i, m := range modifierOrder {
		if m == mod {
			return i
		}
	}
	return len(modifierOrder)
}

// VK returns the Windows virtual-key code. Validation must have succeeded.
func (h Hotkey) VK() uint32 {
	key := strings.ToUpper(h.Key)
	if alias, ok := keyAliases[key]; ok {
		key = alias
	}
	return keyToVK[key]
}

// ModFlags returns the RegisterHotKey modifier flags (without MOD_NOREPEAT).
func (h Hotkey) ModFlags() uint32 {
	if _, err := h.Normalize(); err != nil {
		return 0
	}
	var flags uint32
	for _, mod := range h.Modifiers {
		switch strings.ToUpper(mod) {
		case ModCtrl:
			flags |= 0x0002 // MOD_CONTROL
		case ModAlt:
			flags |= 0x0001 // MOD_ALT
		case ModShift:
			flags |= 0x0004 // MOD_SHIFT
		case ModWin:
			flags |= 0x0008 // MOD_WIN
		}
	}
	return flags
}

// Display renders the shortcut for the UI, e.g. "Ctrl + Space".
func (h Hotkey) Display() string {
	norm, err := h.Normalize()
	if err != nil {
		if strings.TrimSpace(h.Key) == "" {
			return "Belum diatur"
		}
		return strings.Join(h.Modifiers, " + ") + " + " + h.Key
	}
	parts := make([]string, 0, len(norm.Modifiers)+1)
	for _, mod := range norm.Modifiers {
		switch mod {
		case ModCtrl:
			parts = append(parts, "Ctrl")
		case ModAlt:
			parts = append(parts, "Alt")
		case ModShift:
			parts = append(parts, "Shift")
		case ModWin:
			parts = append(parts, "Win")
		}
	}
	parts = append(parts, displayKey(norm.Key))
	return strings.Join(parts, " + ")
}

func displayKey(key string) string {
	switch key {
	case "PAGEUP":
		return "Page Up"
	case "PAGEDOWN":
		return "Page Down"
	case "UP":
		return "↑"
	case "DOWN":
		return "↓"
	case "LEFT":
		return "←"
	case "RIGHT":
		return "→"
	}
	if len(key) == 1 {
		return key
	}
	if strings.HasPrefix(key, "F") {
		return key
	}
	lower := strings.ToLower(key)
	return strings.ToUpper(lower[:1]) + lower[1:]
}

// ValidateKey reports whether a key name is supported after alias resolution.
func ValidateKey(key string) error {
	k := strings.ToUpper(strings.TrimSpace(key))
	if alias, ok := keyAliases[k]; ok {
		k = alias
	}
	if _, isModifier := modifierAliases[k]; isModifier {
		return fmt.Errorf("tombol shortcut tidak boleh berupa modifier saja")
	}
	if _, ok := keyToVK[k]; !ok {
		return fmt.Errorf("tombol %q tidak didukung", key)
	}
	return nil
}
