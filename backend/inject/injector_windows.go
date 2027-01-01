//go:build windows

// Package inject inserts finalized text into the application that had focus
// when dictation began. It preserves and restores clipboard text where safe,
// activates only the remembered target window, and falls back to copying the
// transcript to the clipboard if pasting is not possible.
package inject

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"tinytype/backend/clipboard"
	"tinytype/backend/logging"
)

const (
	restoreDelay      = 220 * time.Millisecond
	foregroundTimeout = 300 * time.Millisecond
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procIsWindow                 = user32.NewProc("IsWindow")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procIsIconic                 = user32.NewProc("IsIconic")
	procShowWindow               = user32.NewProc("ShowWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procSetFocus                 = user32.NewProc("SetFocus")
	procGetGUIThreadInfo         = user32.NewProc("GetGUIThreadInfo")
	procGetAncestor              = user32.NewProc("GetAncestor")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procSendInput                = user32.NewProc("SendInput")
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentThreadID       = kernel32.NewProc("GetCurrentThreadId")
)

// Target identifies the window that had keyboard focus when dictation began.
type Target struct {
	HWND      uintptr `json:"-"`
	FocusHWND uintptr `json:"-"`
	PID       uint32  `json:"pid"`
	Title     string  `json:"title"`
	Process   string  `json:"process"`
}

// Label is a human-friendly name for UI messages.
func (t Target) Label() string {
	switch {
	case t.Title != "" && t.Process != "":
		return t.Title + " (" + t.Process + ")"
	case t.Title != "":
		return t.Title
	case t.Process != "":
		return t.Process
	default:
		return "aplikasi tujuan"
	}
}

// Result reports what happened to the finalized text.
type Result struct {
	OK                bool   `json:"ok"`
	CopiedToClipboard bool   `json:"copiedToClipboard"`
	RestoredClipboard bool   `json:"restoredClipboard"`
	Target            string `json:"target"`
	Error             string `json:"error"`
}

// Injector remembers the last non-TinyType foreground window and performs
// clipboard/keystroke injection into an explicit target.
type Injector struct {
	mu           sync.Mutex
	lastExternal Target
	injectMu     sync.Mutex
}

// NewInjector creates an injector.
func NewInjector() *Injector { return &Injector{} }

// RunTracker periodically records the foreground window when it is not one of
// TinyType's own windows. This makes the UI microphone button usable even when
// TinyType itself is focused, without ever pasting into TinyType.
func (i *Injector) RunTracker(ctx context.Context) {
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			hwnd, _, _ := procGetForegroundWindow.Call()
			if hwnd == 0 {
				continue
			}
			pid := windowPID(hwnd)
			if pid == 0 || pid == uint32(os.Getpid()) {
				continue
			}
			i.remember(Target{HWND: hwnd, PID: pid})
		}
	}
}

func (i *Injector) remember(t Target) {
	i.mu.Lock()
	i.lastExternal = t
	i.mu.Unlock()
}

// CaptureTarget returns the current foreground window, unless it belongs to
// TinyType, in which case the last external foreground window is used.
func (i *Injector) CaptureTarget() Target {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd != 0 {
		t := Describe(hwnd)
		if t.PID != uint32(os.Getpid()) && t.PID != 0 {
			i.remember(t)
			return t
		}
	}
	i.mu.Lock()
	t := i.lastExternal
	i.mu.Unlock()
	if t.HWND != 0 {
		return Describe(t.HWND)
	}
	return t
}

// Describe fills in the title, PID and process name of a window handle.
func Describe(hwnd uintptr) Target {
	t := Target{HWND: hwnd}
	if hwnd == 0 {
		return t
	}
	t.PID = windowPID(hwnd)
	t.Title, t.Process = windowMetadata(hwnd, t.PID)
	t.FocusHWND = focusedChild(hwnd, t.PID)
	return t
}

// guiThreadInfo mirrors the Win32 GUITHREADINFO structure.
type guiThreadInfo struct {
	CbSize        uint32
	Flags         uint32
	HwndActive    uintptr
	HwndFocus     uintptr
	HwndCapture   uintptr
	HwndMenuOwner uintptr
	HwndMoveSize  uintptr
	HwndCaret     uintptr
	RcCaret       struct{ Left, Top, Right, Bottom int32 }
}

// focusedChild returns the child control that has keyboard focus inside the
// target top-level window, so focus can be restored if the target ever needs
// to be re-activated before pasting.
func focusedChild(hwnd uintptr, pid uint32) uintptr {
	tid, _, _ := procGetWindowThreadProcessID.Call(hwnd, 0)
	if tid == 0 {
		return 0
	}
	gti := guiThreadInfo{CbSize: uint32(unsafe.Sizeof(guiThreadInfo{}))}
	if r, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&gti))); r == 0 {
		return 0
	}
	if gti.HwndFocus == 0 || gti.HwndFocus == hwnd {
		return 0
	}
	root, _, _ := procGetAncestor.Call(gti.HwndFocus, 2) // GA_ROOT
	if root != hwnd {
		return 0
	}
	return gti.HwndFocus
}

func windowPID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func windowMetadata(hwnd uintptr, pid uint32) (title, process string) {
	if n, _, _ := procGetWindowTextLengthW.Call(hwnd); n > 0 {
		buf := make([]uint16, int(n)+1)
		procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		title = windows.UTF16ToString(buf)
	}
	if pid != 0 {
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
			defer windows.CloseHandle(h)
			buf := make([]uint16, 1024)
			size := uint32(len(buf))
			if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err == nil {
				process = filepath.Base(windows.UTF16ToString(buf[:size]))
			}
		}
	}
	return title, process
}

// Inject pastes text into target with Ctrl+V and optionally restores the
// previous clipboard text afterwards.
func (i *Injector) Inject(text string, target Target, restoreClipboard bool) Result {
	res := Result{Target: target.Label()}
	if text == "" {
		res.Error = "tidak ada teks untuk ditempelkan"
		return res
	}

	i.injectMu.Lock()
	defer i.injectMu.Unlock()

	usable, reason := targetUsable(target)
	if !usable {
		res.Error = reason
		if err := clipboard.SetText(text); err == nil {
			res.CopiedToClipboard = true
		}
		logging.Warnf("injeksi dilewati: %s", reason)
		return res
	}

	prev, hadPrev, prevErr := clipboard.GetText()
	if prevErr != nil {
		logging.Warnf("clipboard sebelumnya tidak dapat dibaca: %v", prevErr)
	}
	if err := clipboard.SetText(text); err != nil {
		res.Error = fmt.Sprintf("gagal menyalin teks ke clipboard: %v", err)
		return res
	}
	seqAfterSet := clipboard.SequenceNumber()
	res.CopiedToClipboard = true

	if !ensureForeground(target) {
		res.Error = "jendela tujuan tidak dapat diaktifkan kembali; teks tetap tersedia di clipboard"
		return res
	}

	if err := sendCtrlV(); err != nil {
		res.Error = fmt.Sprintf("gagal mengirim Ctrl+V: %v; teks tetap tersedia di clipboard", err)
		return res
	}
	res.OK = true

	if restoreClipboard && hadPrev {
		time.Sleep(restoreDelay)
		// Only restore if nothing else changed the clipboard in the meantime.
		if clipboard.SequenceNumber() == seqAfterSet && prevErr == nil {
			if err := clipboard.SetText(prev); err == nil {
				res.RestoredClipboard = true
			} else {
				logging.Warnf("clipboard sebelumnya tidak dapat dipulihkan: %v", err)
			}
		}
	}
	return res
}

// CopyFallback copies text to the clipboard without injecting it.
func CopyFallback(text string) error {
	return clipboard.SetText(text)
}

func targetUsable(target Target) (bool, string) {
	if target.HWND == 0 {
		return false, "jendela tujuan tidak diketahui; teks disalin ke clipboard"
	}
	ok, _, _ := procIsWindow.Call(target.HWND)
	if ok == 0 {
		return false, "jendela tujuan sudah ditutup; teks disalin ke clipboard"
	}
	pid := windowPID(target.HWND)
	if target.PID != 0 && pid != target.PID {
		return false, "jendela tujuan sudah tidak valid (handle dipakai proses lain); teks disalin ke clipboard"
	}
	if pid == uint32(os.Getpid()) {
		return false, "TinyType tidak akan menempelkan teks ke jendelanya sendiri; teks disalin ke clipboard"
	}
	// UIPI blocks synthetic input from a normal process into an elevated one.
	if isProcessElevated(pid) && !isProcessElevated(uint32(os.Getpid())) {
		return false, "aplikasi tujuan berjalan sebagai Administrator, sehingga TinyType tidak dapat menempelkan teks; teks disalin ke clipboard"
	}
	return true, ""
}

func isProcessElevated(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var token windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer token.Close()
	var elevated uint32
	var returned uint32
	if err := windows.GetTokenInformation(token, windows.TokenElevation, (*byte)(unsafe.Pointer(&elevated)), uint32(unsafe.Sizeof(elevated)), &returned); err != nil {
		return false
	}
	return elevated != 0
}

// ensureForeground activates only the remembered target. It returns true only
// when Windows confirms that target is now the foreground window. If the
// target had to be re-activated, the child control that had focus when
// dictation started gets focus back before Ctrl+V is sent.
func ensureForeground(target Target) bool {
	// AttachThreadInput/SetFocus operate on the calling OS thread. Without
	// this lock the goroutine could migrate to another thread between the
	// AttachThreadInput call and SetFocus, which makes SetFocus fail with
	// "Access is denied" and Ctrl+V goes to the wrong control.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hwnd := target.HWND
	fg, _, _ := procGetForegroundWindow.Call()
	alreadyForeground := fg == hwnd
	if !alreadyForeground {
		if ok, _, _ := procIsWindow.Call(hwnd); ok == 0 {
			return false
		}
	}

	curTID, _, _ := procGetCurrentThreadID.Call()
	fgTID, _, _ := procGetWindowThreadProcessID.Call(fg, 0)
	targetTID, _, _ := procGetWindowThreadProcessID.Call(hwnd, 0)

	attachedFG := false
	attachedTarget := false
	if fgTID != 0 && fgTID != curTID {
		if r, _, _ := procAttachThreadInput.Call(curTID, fgTID, 1); r != 0 {
			attachedFG = true
		}
	}
	if targetTID != 0 && targetTID != curTID && targetTID != fgTID {
		if r, _, _ := procAttachThreadInput.Call(curTID, targetTID, 1); r != 0 {
			attachedTarget = true
		}
	}
	defer func() {
		if attachedTarget {
			procAttachThreadInput.Call(curTID, targetTID, 0)
		}
		if attachedFG {
			procAttachThreadInput.Call(curTID, fgTID, 0)
		}
	}()

	if !alreadyForeground {
		if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
			procShowWindow.Call(hwnd, 9) // SW_RESTORE
		}
		procBringWindowToTop.Call(hwnd)
		procSetForegroundWindow.Call(hwnd)

		deadline := time.Now().Add(foregroundTimeout)
		for {
			fg, _, _ = procGetForegroundWindow.Call()
			if fg == hwnd {
				break
			}
			if time.Now().After(deadline) {
				return false
			}
			time.Sleep(15 * time.Millisecond)
		}
	}

	// Put keyboard focus on the child control (edit box, etc.) that had focus
	// when the target was captured. This must be done even when the top-level
	// window was already in the foreground: focus can temporarily be on the
	// frame or another control, and Ctrl+V would then go nowhere. Never call
	// SetFocus on the top-level window itself.
	if target.FocusHWND != 0 {
		if ok, _, _ := procIsWindow.Call(target.FocusHWND); ok != 0 {
			if root, _, _ := procGetAncestor.Call(target.FocusHWND, 2); root == hwnd {
				procSetFocus.Call(target.FocusHWND)
				// Give the target thread a moment to process WM_SETFOCUS.
				time.Sleep(15 * time.Millisecond)
			}
		}
	}
	return true
}

type keybdInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

// input mirrors the 64-bit Win32 INPUT structure (40 bytes).
type input struct {
	Type uint32
	_    uint32
	Ki   keybdInput
	_    [8]byte
}

func sendCtrlV() error {
	const (
		inputKeyboard = 1
		vkControl     = 0x11
		vkV           = 0x56
		keyUp         = 0x0002
	)
	inputs := [4]input{
		{Type: inputKeyboard, Ki: keybdInput{WVk: vkControl}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: vkV}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: vkV, DwFlags: keyUp}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: vkControl, DwFlags: keyUp}},
	}
	r1, _, err := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	if int(r1) != len(inputs) {
		return fmt.Errorf("SendInput hanya mengirim %d dari %d event: %v", r1, len(inputs), err)
	}
	return nil
}
