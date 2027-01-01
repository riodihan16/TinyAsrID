//go:build windows

package inject

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"tinytype/backend/clipboard"
)

var helperWndProc uintptr

const (
	wmDestroy = 0x0002
	wmTimer   = 0x0113
	wmClose   = 0x0010
)

// TestHelperEditWindow is the child process for the real Ctrl+V test. It
// creates a native Win32 EDIT control and runs a message loop.
func TestHelperEditWindow(t *testing.T) {
	if os.Getenv("TINYTYPE_EDIT_HELPER") != "1" {
		return
	}
	runtime.LockOSThread()

	u := syscall.NewLazyDLL("user32.dll")
	k := syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassExW := u.NewProc("RegisterClassExW")
	procCreateWindowExW := u.NewProc("CreateWindowExW")
	procDefWindowProcW := u.NewProc("DefWindowProcW")
	procShowWindow := u.NewProc("ShowWindow")
	procUpdateWindow := u.NewProc("UpdateWindow")
	procSetForegroundWindow := u.NewProc("SetForegroundWindow")
	procSetFocus := u.NewProc("SetFocus")
	procGetMessageW := u.NewProc("GetMessageW")
	procTranslateMessage := u.NewProc("TranslateMessage")
	procDispatchMessageW := u.NewProc("DispatchMessageW")
	procPostQuitMessage := u.NewProc("PostQuitMessage")
	procDestroyWindow := u.NewProc("DestroyWindow")
	procGetModuleHandleW := k.NewProc("GetModuleHandleW")

	helperWndProc = syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
		switch msg {
		case wmDestroy:
			procPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return r
	})

	className, _ := syscall.UTF16PtrFromString("TinyTypeInjectTestWindow")
	title, _ := syscall.UTF16PtrFromString("TinyType Injection Test")
	editClass, _ := syscall.UTF16PtrFromString("EDIT")
	empty, _ := syscall.UTF16PtrFromString("")
	hInst, _, _ := procGetModuleHandleW.Call(0)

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
	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   helperWndProc,
		HInstance:     hInst,
		HbrBackground: 6, // COLOR_WINDOW + 1
		LpszClassName: className,
	}
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		fmt.Println("HELPER_ERROR RegisterClassExW", err)
		os.Exit(2)
	}

	const wsOverlappedWindow = 0x00CF0000
	const wsVisible = 0x10000000
	mainHwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow|wsVisible, 120, 120, 640, 340, 0, 0, hInst, 0)
	if mainHwnd == 0 {
		fmt.Println("HELPER_ERROR CreateWindowExW main", err)
		os.Exit(2)
	}
	const editStyle = 0x50000000 | 0x00800000 | 0x0004 | 0x0040 | 0x1000 | 0x0001 // WS_CHILD|WS_VISIBLE|WS_BORDER|ES_MULTILINE|ES_AUTOVSCROLL|ES_WANTRETURN|ES_NOHIDESEL
	editHwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(editClass)), uintptr(unsafe.Pointer(empty)),
		editStyle, 12, 12, 600, 270, mainHwnd, 0, hInst, 0)
	if editHwnd == 0 {
		fmt.Println("HELPER_ERROR CreateWindowExW edit", err)
		os.Exit(2)
	}

	procShowWindow.Call(mainHwnd, 5) // SW_SHOW
	procUpdateWindow.Call(mainHwnd)
	procSetForegroundWindow.Call(mainHwnd)
	procSetFocus.Call(editHwnd)

	fmt.Printf("READY %d %d\n", mainHwnd, editHwnd)
	os.Stdout.Sync()

	type winMSG struct {
		HWnd    uintptr
		Message uint32
		WParam  uintptr
		LParam  uintptr
		Time    uint32
		Pt      struct{ X, Y int32 }
		Private uint32
	}
	var msg winMSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	_ = procDestroyWindow
}

type helperWindow struct {
	cmd      *exec.Cmd
	mainHWND uintptr
	editHWND uintptr
	pid      uint32
}

func startHelperWindow(t *testing.T) *helperWindow {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	cmd := exec.Command(exe, "-test.run=^TestHelperEditWindow$", "-test.v")
	cmd.Env = append(os.Environ(), "TINYTYPE_EDIT_HELPER=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	h := &helperWindow{cmd: cmd, pid: uint32(cmd.Process.Pid)}
	reader := bufio.NewReader(stdout)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		if err != nil {
			break
		}
		if strings.HasPrefix(line, "READY ") {
			parts := strings.Fields(line)
			if len(parts) == 3 {
				m, _ := strconv.ParseUint(parts[1], 10, 64)
				e, _ := strconv.ParseUint(parts[2], 10, 64)
				h.mainHWND, h.editHWND = uintptr(m), uintptr(e)
			}
			break
		}
		if strings.HasPrefix(line, "HELPER_ERROR") {
			t.Skipf("helper window could not be created: %s", strings.TrimSpace(line))
		}
	}
	if h.mainHWND == 0 || h.editHWND == 0 {
		_ = cmd.Process.Kill()
		t.Skip("helper window did not become ready (no interactive desktop?)")
	}
	t.Cleanup(func() {
		procPostMessageW := syscall.NewLazyDLL("user32.dll").NewProc("PostMessageW")
		procPostMessageW.Call(h.mainHWND, wmClose, 0, 0)
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	})
	// Give the helper a moment to become the foreground window.
	time.Sleep(250 * time.Millisecond)
	return h
}

func readEditText(t *testing.T, hwnd uintptr) string {
	t.Helper()
	procSendMessageW := syscall.NewLazyDLL("user32.dll").NewProc("SendMessageW")
	const wmGetTextLength = 0x000E
	const wmGetText = 0x000D
	n, _, _ := procSendMessageW.Call(hwnd, wmGetTextLength, 0, 0)
	buf := make([]uint16, int(n)+1)
	procSendMessageW.Call(hwnd, wmGetText, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	return windows.UTF16ToString(buf)
}

func waitForEditText(t *testing.T, hwnd uintptr, want string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var got string
	for time.Now().Before(deadline) {
		got = readEditText(t, hwnd)
		if got == want {
			return got
		}
		time.Sleep(25 * time.Millisecond)
	}
	return got
}

func TestInjectIntoNativeEditAndRestoreClipboard(t *testing.T) {
	originalClipboard, hadOriginal, _ := clipboard.GetText()
	defer func() {
		if hadOriginal {
			_ = clipboard.SetText(originalClipboard)
		}
	}()

	const previous = "isi clipboard sebelumnya — jangan hilang ✓"
	if err := clipboard.SetText(previous); err != nil {
		t.Fatalf("SetText: %v", err)
	}

	h := startHelperWindow(t)
	inj := NewInjector()
	target := Describe(h.mainHWND)
	if target.PID != h.pid || target.Title != "TinyType Injection Test" {
		t.Fatalf("unexpected target description: %+v", target)
	}

	const want = "Halo, ini percobaan menggunakan TinyType — 123! Üñîçødé ✓"
	res := inj.Inject(want, target, true)
	if !res.OK {
		t.Fatalf("Inject failed: %+v (foreground=%v)", res, Describe(currentForeground()))
	}
	if !res.CopiedToClipboard {
		t.Fatalf("expected clipboard use: %+v", res)
	}
	if !res.RestoredClipboard {
		t.Fatalf("expected clipboard restoration: %+v", res)
	}
	got := waitForEditText(t, h.editHWND, want)
	if got != want {
		t.Fatalf("EDIT control contains %q, want %q", got, want)
	}
	afterClipboard, _, _ := clipboard.GetText()
	if afterClipboard != previous {
		t.Fatalf("clipboard not restored: %q", afterClipboard)
	}
	if res.RestoredClipboard != true {
		t.Fatalf("RestoredClipboard flag = %v", res.RestoredClipboard)
	}
}

func TestInjectWithoutRestoreLeavesTextInClipboard(t *testing.T) {
	originalClipboard, hadOriginal, _ := clipboard.GetText()
	defer func() {
		if hadOriginal {
			_ = clipboard.SetText(originalClipboard)
		}
	}()

	if err := clipboard.SetText("sebelum"); err != nil {
		t.Fatalf("SetText: %v", err)
	}
	h := startHelperWindow(t)
	inj := NewInjector()
	target := Describe(h.mainHWND)

	const want = "Teks kedua tanpa pemulihan clipboard."
	res := inj.Inject(want, target, false)
	if !res.OK {
		t.Fatalf("Inject failed: %+v", res)
	}
	if res.RestoredClipboard {
		t.Fatalf("clipboard should not be restored when restore=false: %+v", res)
	}
	if got := waitForEditText(t, h.editHWND, want); got != want {
		t.Fatalf("EDIT control contains %q, want %q", got, want)
	}
	if cur, _, _ := clipboard.GetText(); cur != want {
		t.Fatalf("clipboard = %q, want transcript", cur)
	}
}

func TestInjectIntoGoneWindowFallsBackToClipboard(t *testing.T) {
	originalClipboard, hadOriginal, _ := clipboard.GetText()
	defer func() {
		if hadOriginal {
			_ = clipboard.SetText(originalClipboard)
		}
	}()

	inj := NewInjector()
	const want = "Teks ini tidak boleh hilang."
	res := inj.Inject(want, Target{HWND: 0x7FFFFFF0, PID: 999999, Title: "Jendela Hilang"}, true)
	if res.OK {
		t.Fatalf("inject into a gone window must not succeed: %+v", res)
	}
	if !res.CopiedToClipboard {
		t.Fatalf("expected clipboard fallback: %+v", res)
	}
	if cur, _, _ := clipboard.GetText(); cur != want {
		t.Fatalf("clipboard fallback = %q, want %q", cur, want)
	}
	if res.Error == "" {
		t.Fatal("expected an explanatory error")
	}
}

func currentForeground() uintptr {
	fg, _, _ := procGetForegroundWindow.Call()
	return fg
}

func TestCaptureTargetUsesForegroundOrLastExternal(t *testing.T) {
	inj := NewInjector()
	inj.remember(Target{HWND: 0, PID: 1234, Title: "Notepad", Process: "notepad.exe"})
	// When TinyType itself is foreground (or there is no foreground handle),
	// CaptureTarget must return the remembered external target.
	fg := currentForeground()
	if fg == 0 {
		got := inj.CaptureTarget()
		if got.PID != 1234 {
			t.Fatalf("expected remembered target, got %+v", got)
		}
	}
	// A zero target reports a friendly label.
	if (Target{}).Label() != "aplikasi tujuan" {
		t.Fatalf("unexpected empty label: %q", (Target{}).Label())
	}
}
