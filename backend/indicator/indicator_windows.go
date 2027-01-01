//go:build windows

// Package indicator shows a small always-on-top, click-through status pill
// while TinyType is listening or processing, so the user gets visible feedback
// even when the main window is hidden in the tray.
package indicator

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmPaint           = 0x000F
	wmTimer           = 0x0113
	wmIndicatorUpdate = 0x800A // WM_APP + 10

	wsPopup         = 0x80000000
	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExNoActivate  = 0x08000000

	swHide           = 0
	swShowNoActivate = 4
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	hwndTopmost      = ^uintptr(0) // (HWND)-1

	spiGetWorkArea = 0x0030
	timerID        = 1

	width  = 410
	height = 70

	// COLORREF is 0x00BBGGRR.
	colorBackground = 0x00131112 // RGB(18, 17, 19)
	colorTitle      = 0x00F5F4F4 // RGB(244, 244, 245)
	colorSubtitle   = 0x00AAA1A1 // RGB(161, 161, 170)
	colorSignal     = 0x0051F7C8 // RGB(200, 247, 81)
	colorAmber      = 0x0042B9F5 // RGB(245, 185, 66)
	colorCoral      = 0x005E6BFF // RGB(255, 107, 94)

	successHideDelay = 2200 * time.Millisecond
	errorHideDelay   = 3600 * time.Millisecond
)

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	gdi32                    = syscall.NewLazyDLL("gdi32.dll")
	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procPostMessageW         = user32.NewProc("PostMessageW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procSetWindowPos         = user32.NewProc("SetWindowPos")
	procSetWindowRgn         = user32.NewProc("SetWindowRgn")
	procCreateRoundRectRgn   = gdi32.NewProc("CreateRoundRectRgn")
	procShowWindow           = user32.NewProc("ShowWindow")
	procSetTimer             = user32.NewProc("SetTimer")
	procKillTimer            = user32.NewProc("KillTimer")
	procInvalidateRect       = user32.NewProc("InvalidateRect")
	procUpdateWindow         = user32.NewProc("UpdateWindow")
	procBeginPaint           = user32.NewProc("BeginPaint")
	procEndPaint             = user32.NewProc("EndPaint")
	procGetClientRect        = user32.NewProc("GetClientRect")
	procFillRect             = user32.NewProc("FillRect")
	procDrawTextW            = user32.NewProc("DrawTextW")
	procSystemParametersInfo = user32.NewProc("SystemParametersInfoW")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procGetModuleHandleW     = kernel32.NewProc("GetModuleHandleW")
	procCreateSolidBrush     = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procSetTextColor         = gdi32.NewProc("SetTextColor")
	procSetBkMode            = gdi32.NewProc("SetBkMode")
	procCreateFontW          = gdi32.NewProc("CreateFontW")
	procEllipse              = gdi32.NewProc("Ellipse")
	procCreatePen            = gdi32.NewProc("CreatePen")
	procMoveToEx             = gdi32.NewProc("MoveToEx")
	procLineTo               = gdi32.NewProc("LineTo")
	procGetStockObject       = gdi32.NewProc("GetStockObject")
)

var kernel32 = syscall.NewLazyDLL("kernel32.dll")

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

type paintStruct struct {
	HDC         uintptr
	FErase      int32
	RcPaint     struct{ Left, Top, Right, Bottom int32 }
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type rect struct {
	Left, Top, Right, Bottom int32
}

var (
	managersMu sync.Mutex
	managers   = map[uintptr]*Manager{}
	wndProc    = syscall.NewCallback(indicatorWindowProc)
	classOnce  sync.Once
	classErr   error
)

const windowClassName = "TinyTypeIndicatorWindow"

// Manager owns the floating status pill.
type Manager struct {
	mu       sync.Mutex
	hwnd     uintptr
	state    string
	title    string
	subtitle string
	accent   uint32
	hideAt   time.Time
	phase    int
	done     chan struct{}
	stopped  bool
}

// Start creates the (initially hidden) overlay window and its message loop.
func Start() (*Manager, error) {
	m := &Manager{done: make(chan struct{}), state: "hidden"}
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

	classOnce.Do(func() {
		hInst, _, _ := procGetModuleHandleW.Call(0)
		className, _ := syscall.UTF16PtrFromString(windowClassName)
		wc := wndClassEx{
			CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			LpfnWndProc:   wndProc,
			HInstance:     hInst,
			LpszClassName: className,
		}
		if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 && err != syscall.Errno(1410) {
			classErr = fmt.Errorf("RegisterClassExW indikator: %v", err)
		}
	})
	if classErr != nil {
		ready <- classErr
		return
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString(windowClassName)
	title, _ := syscall.UTF16PtrFromString("TinyType Indicator")
	hwnd, _, createErr := procCreateWindowExW.Call(
		wsExTopmost|wsExTransparent|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		wsPopup, 0, 0, 0, 0, 0, 0, hInst, 0,
	)
	if hwnd == 0 {
		ready <- fmt.Errorf("gagal membuat jendela indikator: %v", createErr)
		return
	}
	m.mu.Lock()
	m.hwnd = hwnd
	m.mu.Unlock()
	managersMu.Lock()
	managers[hwnd] = m
	managersMu.Unlock()
	defer func() {
		managersMu.Lock()
		delete(managers, hwnd)
		managersMu.Unlock()
	}()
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

// Show displays the pill for one dictation state. States "idle", "loading",
// "hidden" (or any unknown state) hide it. "listening" and "processing" stay
// visible until another state arrives; "success" and "error" auto-hide.
func (m *Manager) Show(state, title, subtitle string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.stopped || m.hwnd == 0 {
		m.mu.Unlock()
		return
	}
	m.state = state
	m.title = title
	m.subtitle = subtitle
	m.hideAt = time.Time{}
	switch state {
	case "listening":
		m.accent = colorSignal
	case "processing":
		m.accent = colorAmber
	case "success":
		m.accent = colorSignal
		m.hideAt = time.Now().Add(successHideDelay)
	case "error":
		m.accent = colorCoral
		m.hideAt = time.Now().Add(errorHideDelay)
	default:
		m.state = "hidden"
	}
	hwnd := m.hwnd
	m.mu.Unlock()
	procPostMessageW.Call(hwnd, wmIndicatorUpdate, 0, 0)
}

// Hide hides the indicator until Show is called again.
func (m *Manager) Hide() {
	if m == nil {
		return
	}
	m.Show("hidden", "", "")
}

// IsVisible reports whether the overlay window is currently shown.
func (m *Manager) IsVisible() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	hwnd := m.hwnd
	m.mu.Unlock()
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

// HWND returns the overlay window handle (0 before Start completes).
func (m *Manager) HWND() uintptr {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hwnd
}

// Stop hides and destroys the overlay and ends its message loop.
func (m *Manager) Stop() {
	if m == nil {
		return
	}
	m.mu.Lock()
	hwnd := m.hwnd
	if m.stopped || hwnd == 0 {
		m.mu.Unlock()
		return
	}
	m.stopped = true
	m.mu.Unlock()
	procPostMessageW.Call(hwnd, wmClose, 0, 0)
	select {
	case <-m.done:
	case <-time.After(3 * time.Second):
	}
}

func indicatorWindowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	managersMu.Lock()
	m := managers[hwnd]
	managersMu.Unlock()

	switch msg {
	case wmIndicatorUpdate:
		if m != nil {
			m.applyUpdate(hwnd)
		}
		return 0
	case wmTimer:
		if m != nil {
			m.onTimer(hwnd)
		}
		return 0
	case wmPaint:
		if m != nil {
			m.paint(hwnd)
			return 0
		}
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func (m *Manager) applyUpdate(hwnd uintptr) {
	m.mu.Lock()
	state := m.state
	hideAt := m.hideAt
	m.mu.Unlock()

	if state == "hidden" || state == "" {
		procKillTimer.Call(hwnd, timerID)
		procShowWindow.Call(hwnd, swHide)
		return
	}

	var wa rect
	procSystemParametersInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if wa.Right == 0 && wa.Bottom == 0 {
		wa.Right, wa.Bottom = 1920, 1080
	}
	x := int(wa.Right) - width - 20
	y := int(wa.Bottom) - height - 20
	if x < int(wa.Left) {
		x = int(wa.Left)
	}
	if y < int(wa.Top) {
		y = int(wa.Top)
	}

	rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, width+1, height+1, 34, 34)
	if rgn != 0 {
		procSetWindowRgn.Call(hwnd, rgn, 1)
	}
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(x), uintptr(y), width, height, swpNoActivate|swpShowWindow)
	interval := uintptr(110)
	if state == "listening" || state == "processing" {
		interval = 40
	}
	procSetTimer.Call(hwnd, timerID, interval, 0)
	_ = hideAt
	procInvalidateRect.Call(hwnd, 0, 0)
	procUpdateWindow.Call(hwnd)
}

func (m *Manager) onTimer(hwnd uintptr) {
	m.mu.Lock()
	m.phase++
	state := m.state
	hideAt := m.hideAt
	expired := !hideAt.IsZero() && time.Now().After(hideAt)
	if expired {
		m.state = "hidden"
		m.hideAt = time.Time{}
		state = "hidden"
	}
	m.mu.Unlock()

	if expired {
		procKillTimer.Call(hwnd, timerID)
		procShowWindow.Call(hwnd, swHide)
		return
	}
	if state == "listening" || state == "processing" {
		procInvalidateRect.Call(hwnd, 0, 0)
	}
}

func (m *Manager) paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
	if w <= 0 || h <= 0 {
		return
	}

	m.mu.Lock()
	state := m.state
	title := m.title
	subtitle := m.subtitle
	accent := m.accent
	phase := m.phase
	m.mu.Unlock()

	bg, _, _ := procCreateSolidBrush.Call(colorBackground)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), bg)
	procDeleteObject.Call(bg)

	// Left accent strip (clipped by the rounded window region).
	strip := rect{Left: 0, Top: 0, Right: 5, Bottom: int32(h)}
	bar, _, _ := procCreateSolidBrush.Call(uintptr(accent))
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&strip)), bar)
	procDeleteObject.Call(bar)

	// Status glyph.
	cx, cy := int32(34), int32(h/2)
	drawGlyph(hdc, state, accent, cx, cy, int32(phase))

	// Title + subtitle.
	titleFont := makeFont(-15, 650)
	subFont := makeFont(-12, 400)
	old := selectFont(hdc, titleFont)
	// Leave 62 px on the left for the accent strip and status glyph.
	setText(hdc, colorTitle, 62, 11, uintptr(w-76), 25, title)
	selectFont(hdc, subFont)
	setText(hdc, colorSubtitle, 62, 37, uintptr(w-76), 22, subtitle)
	selectFont(hdc, old)
	procDeleteObject.Call(titleFont)
	procDeleteObject.Call(subFont)
}

func makeFont(height int32, weight int) uintptr {
	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	f, _, _ := procCreateFontW.Call(
		uintptr(uint32(height)), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)),
	)
	return f
}

func selectFont(hdc, font uintptr) uintptr {
	old, _, _ := procSelectObject.Call(hdc, font)
	return old
}

func setText(hdc, color, x, y, w, h uintptr, text string) {
	procSetBkMode.Call(hdc, 1) // TRANSPARENT
	procSetTextColor.Call(hdc, color)
	u := windowsString(text)
	if len(u) == 0 {
		return
	}
	r := rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: int32(y + h)}
	const dtLeft = 0x00000000
	const dtVCenter = 0x00000004
	const dtSingleLine = 0x00000020
	const dtEndEllipsis = 0x00008000
	const dtNoPrefix = 0x00000800
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&r)),
		dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)
}

func windowsString(s string) []uint16 {
	// UTF-16 with terminating NUL.
	u := syscall.StringToUTF16(s)
	return u
}

func fillEllipse(hdc, brush uintptr, cx, cy, r int32) {
	old, _, _ := procSelectObject.Call(hdc, brush)
	procEllipse.Call(hdc, uintptr(cx-r), uintptr(cy-r), uintptr(cx+r+1), uintptr(cy+r+1))
	procSelectObject.Call(hdc, old)
}

func strokeEllipse(hdc, pen, brush uintptr, cx, cy, r int32) {
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	procEllipse.Call(hdc, uintptr(cx-r), uintptr(cy-r), uintptr(cx+r+1), uintptr(cy+r+1))
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
}

func drawGlyph(hdc uintptr, state string, accent uint32, cx, cy, phase int32) {
	brush, _, _ := procCreateSolidBrush.Call(uintptr(accent))
	defer procDeleteObject.Call(brush)
	nullBrush, _, _ := procGetStockObject.Call(5) // NULL_BRUSH

	switch state {
	case "listening":
		// Pulsing filled dot plus an expanding ring, matching the UI's mic ring.
		fillEllipse(hdc, brush, cx, cy, 7)
		ring := int32(10 + (phase % 9))
		pen, _, _ := procCreatePen.Call(0, 2, uintptr(accent))
		strokeEllipse(hdc, pen, nullBrush, cx, cy, ring)
		procDeleteObject.Call(pen)
	case "processing":
		// Three dots with a moving highlight.
		for i := int32(0); i < 3; i++ {
			r := int32(3)
			if (phase/3+i)%3 == 0 {
				r = 4
			}
			fillEllipse(hdc, brush, cx-10+i*10, cy, r)
		}
	case "success":
		fillEllipse(hdc, brush, cx, cy, 9)
		pen, _, _ := procCreatePen.Call(0, 2, colorBackground)
		old, _, _ := procSelectObject.Call(hdc, pen)
		procMoveToEx.Call(hdc, uintptr(cx-4), uintptr(cy), 0)
		procLineTo.Call(hdc, uintptr(cx-1), uintptr(cy+3))
		procLineTo.Call(hdc, uintptr(cx+4), uintptr(cy-3))
		procSelectObject.Call(hdc, old)
		procDeleteObject.Call(pen)
	default: // error
		fillEllipse(hdc, brush, cx, cy, 9)
		pen, _, _ := procCreatePen.Call(0, 2, colorBackground)
		old, _, _ := procSelectObject.Call(hdc, pen)
		procMoveToEx.Call(hdc, uintptr(cx), uintptr(cy-4), 0)
		procLineTo.Call(hdc, uintptr(cx), uintptr(cy+1))
		procMoveToEx.Call(hdc, uintptr(cx), uintptr(cy+4), 0)
		procLineTo.Call(hdc, uintptr(cx), uintptr(cy+6))
		procSelectObject.Call(hdc, old)
		procDeleteObject.Call(pen)
	}
}
