package sysinfo

import (
	"testing"
	"time"
)

func TestSampleReturnsPlausibleValues(t *testing.T) {
	m := NewMonitor()
	first := m.Sample()
	if first.MemoryMB <= 0 {
		t.Fatalf("working set should be > 0 MB, got %v", first.MemoryMB)
	}
	if first.Goroutines < 1 {
		t.Fatalf("goroutines = %d", first.Goroutines)
	}
	time.Sleep(150 * time.Millisecond)
	second := m.Sample()
	if second.CPUPercent < 0 || second.CPUPercent > 100 {
		t.Fatalf("cpu percent out of range: %v", second.CPUPercent)
	}
	if second.MemoryMB <= 0 {
		t.Fatalf("working set = %v", second.MemoryMB)
	}
	t.Logf("CPU=%.2f%% Mem=%.1fMB Goroutines=%d", second.CPUPercent, second.MemoryMB, second.Goroutines)
}
