//go:build windows

// Package tray implements the TinyType system-tray icon with the native Win32
// Shell_NotifyIcon API (Wails v2 has no built-in tray).
package tray

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"tinytype/backend/logging"
)

const (
	wmNull          = 0x0000
	wmClose         = 0x0010
	wmDestroy       = 0x0002
	wmApp           = 0x8000
	wmTrayCallback  = wmApp + 1
	wmTrayRefresh   = wmApp + 2
	wmRButtonUp     = 0x0205
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nimAdd     = 0x00000000
	nimModify  = 0x00000001
	nimDelete  = 0x00000002

	idiApplication = 32512
	trayIconID     = 1
	menuOpen       = 1001
	menuToggle     = 1002
	menuExit       = 1003

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
)

var (
	user32                     = syscall.NewLazyDLL("user32.dll")
	shell32                    = syscall.NewLazyDLL("shell32.dll")
	kernel32                   = syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procLoadIconW              = user32.NewProc("LoadIconW")
	procExtractIconExW         = shell32.NewProc("ExtractIconExW")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procShellNotifyIconGetRect = shell32.NewProc("Shell_NotifyIconGetRect")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procEnableMenuItem         = user32.NewProc("EnableMenuItem")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
)

// Callbacks are invoked from their own goroutines.
type Callbacks struct {
	OnOpen   func()
	OnToggle func()
	OnExit   func()
	// State returns the current dictation state name: "loading", "idle",
	// "listening", "processing", "success" or "error". It is read when the
	// tooltip/menu is built, so the tray always reflects current behavior.
	State func() string
}

// notifyIconData mirrors the 64-bit NOTIFYICONDATAW structure.
type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

// notifyIconIdentifier mirrors the 64-bit NOTIFYICONIDENTIFIER structure.
type notifyIconIdentifier struct {
	CbSize   uint32
	HWnd     uintptr
	UID      uint32
	GuidItem [16]byte
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type winMSG struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	Private uint32
}

var (
	managersMu        sync.Mutex
	managers          = map[uintptr]*Manager{}
	wndProc           = syscall.NewCallback(trayWindowProc)
	classOnce         sync.Once
	classErr          error
	taskbarCreatedMsg uint32
)

const windowClassName = "TinyTypeTrayHiddenWindow"

// Manager owns the tray icon and its hidden message window.
type Manager struct {
	cb   Callbacks
	hwnd uintptr
	nid  notifyIconData
	done chan struct{}
}

// Start creates the hidden window and adds the tray icon.
func Start(cb Callbacks) (*Manager, error) {
	if cb.State == nil {
		cb.State = func() string { return "idle" }
	}
	m := &Manager{cb: cb, done: make(chan struct{})}
	ready := make(chan error, 1)
	go m.loop(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) loop(ready chan error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(m.done)

	classOnce.Do(initWindowClass)
	if classErr != nil {
		ready <- classErr
		return
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString(windowClassName)
	title, _ := syscall.UTF16PtrFromString("TinyType Tray")
	hwnd, _, createErr := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		0, 0, 0, 0, 0, 0, 0, hInst, 0)
	if hwnd == 0 {
		ready <- fmt.Errorf("gagal membuat jendela tray: %v", createErr)
		return
	}
	m.hwnd = hwnd
	managersMu.Lock()
	managers[hwnd] = m
	managersMu.Unlock()
	defer func() {
		managersMu.Lock()
		delete(managers, hwnd)
		managersMu.Unlock()
	}()

	m.nid = notifyIconData{
		CbSize:           uint32(unsafe.Sizeof(notifyIconData{})),
		HWnd:             hwnd,
		UID:              trayIconID,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: wmTrayCallback,
	}
	// Prefer the TinyType icon embedded in the executable so the item in the
	// hidden-icons area is recognisable. Fall back to the stock app icon (for
	// example inside a `go test` binary that has no app icon resource).
	m.nid.HIcon = loadTrayIcon()
	m.setTipLocked()
	if r, _, err := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&m.nid))); r == 0 {
		procDestroyWindow.Call(hwnd)
		ready <- fmt.Errorf("gagal menambahkan ikon tray (Windows Explorer tidak tersedia?): %v", err)
		return
	}
	ready <- nil

	var msg winMSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// loadTrayIcon extracts the first icon group of this executable. Wails embeds
// build/windows/icon.ico, so the tray item matches the lime TinyType mark.
func loadTrayIcon() uintptr {
	if exe, err := os.Executable(); err == nil {
		p, convErr := syscall.UTF16PtrFromString(exe)
		if convErr == nil {
			var large, small uintptr
			n, _, _ := procExtractIconExW.Call(uintptr(unsafe.Pointer(p)), 0,
				uintptr(unsafe.Pointer(&large)), uintptr(unsafe.Pointer(&small)), 1)
			if n > 0 {
				if large != 0 {
					return large
				}
				if small != 0 {
					return small
				}
			}
		}
	}
	icon, _, _ := procLoadIconW.Call(0, idiApplication)
	return icon
}

func initWindowClass() {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString(windowClassName)
	name, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	msg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(name)))
	taskbarCreatedMsg = uint32(msg)
	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   wndProc,
		HInstance:     hInst,
		LpszClassName: className,
	}
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		// ERROR_CLASS_ALREADY_EXISTS (1410) is fine.
		if err != syscall.Errno(1410) {
			classErr = fmt.Errorf("RegisterClassExW tray: %v", err)
		}
	}
}

func (m *Manager) setTipLocked() {
	tip := "TinyType — Siap"
	switch m.cb.State() {
	case "loading":
		tip = "TinyType — Menyiapkan model..."
	case "listening":
		tip = "TinyType — Mendengarkan... (tekan shortcut untuk selesai)"
	case "processing":
		tip = "TinyType — Memproses transkripsi..."
	case "success":
		tip = "TinyType — Transkripsi selesai"
	case "error":
		tip = "TinyType — Terjadi kesalahan"
	}
	tipUTF16 := windows.StringToUTF16(tip)
	copy(m.nid.SzTip[:], tipUTF16)
	if len(tipUTF16) > 0 {
		m.nid.SzTip[len(tipUTF16)-1] = 0
	}
}

func trayWindowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if taskbarCreatedMsg != 0 && uint32(msg) == taskbarCreatedMsg {
		// Explorer restarted: the shell forgot every tray icon, so add ours again.
		managersMu.Lock()
		m := managers[hwnd]
		managersMu.Unlock()
		if m != nil {
			if r, _, err := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&m.nid))); r == 0 {
				logging.Warnf("gagal mendaftarkan ulang ikon tray setelah Explorer restart: %v", err)
			}
		}
		return 0
	}

	managersMu.Lock()
	m := managers[hwnd]
	managersMu.Unlock()

	switch msg {
	case wmTrayCallback:
		if m != nil {
			switch lParam {
			case wmLButtonUp, wmLButtonDblClk:
				if m.cb.OnOpen != nil {
					go m.cb.OnOpen()
				}
			case wmRButtonUp:
				m.showMenu()
			}
		}
		return 0
	case wmTrayRefresh:
		if m != nil {
			m.setTipLocked()
			procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&m.nid)))
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		if m != nil {
			procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&m.nid)))
		}
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func (m *Manager) showMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendItem := func(id uintptr, label string) {
		text, _ := syscall.UTF16PtrFromString(label)
		procAppendMenuW.Call(menu, 0x0000, id, uintptr(unsafe.Pointer(text)))
	}
	appendItem(menuOpen, "Buka TinyType")
	procAppendMenuW.Call(menu, 0x0800, 0, 0) // MF_SEPARATOR
	switch m.cb.State() {
	case "listening":
		appendItem(menuToggle, "Hentikan Dikte")
	case "processing":
		appendItem(menuToggle, "Memproses transkripsi...")
		procEnableMenuItem.Call(menu, menuToggle, 0x0001) // MF_GRAYED
	default:
		appendItem(menuToggle, "Mulai Dikte")
	}
	procAppendMenuW.Call(menu, 0x0800, 0, 0)
	appendItem(menuExit, "Keluar")

	var pt struct{ X, Y int32 }
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(m.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, m.hwnd, 0)
	procPostMessageW.Call(m.hwnd, wmNull, 0, 0)

	switch cmd {
	case menuOpen:
		if m.cb.OnOpen != nil {
			go m.cb.OnOpen()
		}
	case menuToggle:
		if m.cb.OnToggle != nil {
			go m.cb.OnToggle()
		}
	case menuExit:
		if m.cb.OnExit != nil {
			go m.cb.OnExit()
		}
	}
}

// IconRect asks the shell where it placed the tray icon. A nil ok means the
// shell no longer knows about the icon (for example after Explorer crashed).
func (m *Manager) IconRect() (left, top, right, bottom int, ok bool) {
	if m == nil || m.hwnd == 0 {
		return 0, 0, 0, 0, false
	}
	id := notifyIconIdentifier{
		CbSize: uint32(unsafe.Sizeof(notifyIconIdentifier{})),
		HWnd:   m.hwnd,
		UID:    trayIconID,
	}
	var rc struct{ Left, Top, Right, Bottom int32 }
	r, _, _ := procShellNotifyIconGetRect.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&rc)))
	if int32(r) != 0 {
		return 0, 0, 0, 0, false
	}
	return int(rc.Left), int(rc.Top), int(rc.Right), int(rc.Bottom), true
}

// Refresh updates the tray tooltip from the current dictation state.
func (m *Manager) Refresh() {
	if m == nil || m.hwnd == 0 {
		return
	}
	procPostMessageW.Call(m.hwnd, wmTrayRefresh, 0, 0)
}

// Stop removes the icon and destroys the hidden window. Safe to call twice.
func (m *Manager) Stop() {
	if m == nil || m.hwnd == 0 {
		return
	}
	procPostMessageW.Call(m.hwnd, wmClose, 0, 0)
	select {
	case <-m.done:
	default:
	}
	<-m.done
}

// ErrNotStarted is kept for callers that want to check nil managers.
var ErrNotStarted = errors.New("tray belum berjalan")

// SizeOfNotifyIconData is exposed for tests documenting the ABI layout.
func SizeOfNotifyIconData() uint32 { return uint32(unsafe.Sizeof(notifyIconData{})) }
