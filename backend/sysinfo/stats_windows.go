//go:build windows

// Package sysinfo samples real system/process metrics for the status bar.
package sysinfo

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemTimes          = kernel32.NewProc("GetSystemTimes")
	procGetCurrentProcess       = kernel32.NewProc("GetCurrentProcess")
	procK32GetProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")
)

type fileTime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

func (f fileTime) uint64() uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }

type processMemoryCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

// Stats is a point-in-time measurement.
type Stats struct {
	CPUPercent float64 `json:"cpuPercent"`
	MemoryMB   float64 `json:"memoryMB"`
	Goroutines int     `json:"goroutines"`
}

// Monitor remembers the previous GetSystemTimes sample so CPU usage can be
// computed as a delta.
type Monitor struct {
	mu         sync.Mutex
	havePrev   bool
	prevIdle   uint64
	prevKernel uint64
	prevUser   uint64
}

// NewMonitor creates a CPU sampler.
func NewMonitor() *Monitor { return &Monitor{} }

// Sample returns CPU usage since the previous Sample (0 on the first call),
// current process working set, and goroutine count.
func (m *Monitor) Sample() Stats {
	stats := Stats{MemoryMB: workingSetMB(), Goroutines: runtime.NumGoroutine()}
	var idle, kernel, user fileTime
	if r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r == 0 {
		return stats
	}
	i, k, u := idle.uint64(), kernel.uint64(), user.uint64()

	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.havePrev {
		m.prevIdle, m.prevKernel, m.prevUser = i, k, u
		m.havePrev = true
		return stats
	}
	dIdle := i - m.prevIdle
	dKernel := k - m.prevKernel
	dUser := u - m.prevUser
	m.prevIdle, m.prevKernel, m.prevUser = i, k, u
	dTotal := dKernel + dUser
	if dTotal == 0 || dIdle > dTotal {
		return stats
	}
	pct := float64(dTotal-dIdle) / float64(dTotal) * 100
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	stats.CPUPercent = pct
	return stats
}

func workingSetMB() float64 {
	var pmc processMemoryCounters
	pmc.Cb = uint32(unsafe.Sizeof(pmc))
	h, _, _ := procGetCurrentProcess.Call()
	if r, _, _ := procK32GetProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.Cb)); r == 0 {
		return 0
	}
	return float64(pmc.WorkingSetSize) / (1024 * 1024)
}
