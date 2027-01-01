//go:build windows

// Package clipboard wraps the Win32 clipboard for CF_UNICODETEXT.
package clipboard

/*
#cgo LDFLAGS: -luser32 -lkernel32
#include <windows.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <wchar.h>

static int tt_open_clipboard(void) {
	for (int i = 0; i < 60; i++) {
		if (OpenClipboard(NULL)) return 1;
		Sleep(10);
	}
	return 0;
}

static int tt_clip_read(uint16_t **out, size_t *out_len, int *had) {
	*out = NULL; *out_len = 0; *had = 0;
	if (!tt_open_clipboard()) return 0;
	if (!IsClipboardFormatAvailable(CF_UNICODETEXT)) { CloseClipboard(); return 1; }
	*had = 1;
	HANDLE h = GetClipboardData(CF_UNICODETEXT);
	if (!h) { CloseClipboard(); return 0; }
	const wchar_t *src = (const wchar_t*)GlobalLock(h);
	if (!src) { CloseClipboard(); return 0; }
	size_t n = wcslen(src);
	uint16_t *buf = (uint16_t*)malloc((n + 1) * sizeof(uint16_t));
	if (!buf) { GlobalUnlock(h); CloseClipboard(); return 0; }
	memcpy(buf, src, (n + 1) * sizeof(uint16_t));
	GlobalUnlock(h);
	CloseClipboard();
	*out = buf; *out_len = n;
	return 1;
}

static int tt_clip_write(const uint16_t *text, size_t len) {
	HGLOBAL mem = GlobalAlloc(GMEM_MOVEABLE, (len + 1) * sizeof(uint16_t));
	if (!mem) return 0;
	uint16_t *dst = (uint16_t*)GlobalLock(mem);
	if (!dst) { GlobalFree(mem); return 0; }
	if (len > 0) memcpy(dst, text, len * sizeof(uint16_t));
	dst[len] = 0;
	GlobalUnlock(mem);
	if (!tt_open_clipboard()) { GlobalFree(mem); return 0; }
	if (!EmptyClipboard()) { CloseClipboard(); GlobalFree(mem); return 0; }
	if (!SetClipboardData(CF_UNICODETEXT, mem)) { CloseClipboard(); GlobalFree(mem); return 0; }
	CloseClipboard();
	return 1;
}

static uint32_t tt_clip_sequence(void) { return GetClipboardSequenceNumber(); }
*/
import "C"

import (
	"errors"
	"runtime"
	"unicode/utf16"
	"unsafe"
)

// GetText returns the current clipboard text. hadText is false when the
// clipboard holds no CF_UNICODETEXT (for example an image); other formats are
// never modified by TinyType.
func GetText() (text string, hadText bool, err error) {
	var out *C.uint16_t
	var length C.size_t
	var had C.int
	if C.tt_clip_read(&out, &length, &had) == 0 {
		return "", false, errors.New("tidak dapat membaca clipboard (sedang digunakan aplikasi lain?)")
	}
	if out == nil {
		return "", had != 0, nil
	}
	defer C.free(unsafe.Pointer(out))
	units := unsafe.Slice((*uint16)(unsafe.Pointer(out)), int(length))
	return string(utf16.Decode(units)), true, nil
}

// SetText replaces the clipboard content with Unicode text.
func SetText(text string) error {
	units := utf16.Encode([]rune(text))
	var ptr *C.uint16_t
	if len(units) > 0 {
		ptr = (*C.uint16_t)(unsafe.Pointer(&units[0]))
	}
	ok := C.tt_clip_write(ptr, C.size_t(len(units)))
	runtime.KeepAlive(units)
	if ok == 0 {
		return errors.New("gagal menulis teks ke clipboard (sedang digunakan aplikasi lain?)")
	}
	return nil
}

// SequenceNumber changes whenever the clipboard content changes.
func SequenceNumber() uint32 {
	return uint32(C.tt_clip_sequence())
}
