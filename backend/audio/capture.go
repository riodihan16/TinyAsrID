// Package audio captures microphone audio through miniaudio (WASAPI on
// Windows) and delivers 16 kHz mono float32 chunks, the exact format TinyASR
// requires. The package never writes audio to disk.
package audio

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/gen2brain/malgo"
)

// SampleRate is TinyASR's only accepted input rate.
const SampleRate = 16000

// ChunkBuffer is the number of callback chunks buffered between the audio
// thread and the dictation consumer (~20 ms each).
const ChunkBuffer = 512

// Device is a capture device shown in the UI.
type Device struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
}

// Config selects a microphone and applies a linear input gain.
type Config struct {
	DeviceID string
	Gain     float64
}

// Capture is one running microphone stream.
type Capture struct {
	ctx    *malgo.AllocatedContext
	device *malgo.Device
	chunks chan []float32
	drops  atomic.Uint64
	frames atomic.Uint64

	sampleRate uint32
	channels   uint32
	format     string

	mu     sync.Mutex
	closed bool
}

// ListDevices enumerates capture endpoints. The default device is listed first.
func ListDevices() ([]Device, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal mengakses sistem audio: %w", err)
	}
	defer func() {
		_ = ctx.Uninit()
		ctx.Free()
	}()

	infos, err := ctx.Devices(malgo.Capture)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca daftar mikrofon: %w", err)
	}
	out := make([]Device, 0, len(infos))
	for i := range infos {
		info := &infos[i]
		name := strings.TrimSpace(info.Name())
		if name == "" {
			name = "Mikrofon tanpa nama"
		}
		out = append(out, Device{ID: info.ID.String(), Name: name, IsDefault: info.IsDefault != 0})
	}
	// Stable order: default first, then alphabetical by name.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && less(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

func less(a, b Device) bool {
	if a.IsDefault != b.IsDefault {
		return a.IsDefault
	}
	return strings.ToLower(a.Name) < strings.ToLower(b.Name)
}

// Start opens the selected capture device (empty DeviceID means the Windows
// default microphone) and starts streaming.
func Start(cfg Config) (*Capture, error) {
	if cfg.Gain <= 0 {
		cfg.Gain = 1.0
	}
	gain := float32(cfg.Gain)

	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, friendlyError(err)
	}

	deviceConfig := malgo.DefaultDeviceConfig(malgo.Capture)
	deviceConfig.Capture.Format = malgo.FormatF32
	deviceConfig.Capture.Channels = 1
	deviceConfig.SampleRate = SampleRate
	deviceConfig.PeriodSizeInMilliseconds = 20
	deviceConfig.PerformanceProfile = malgo.LowLatency
	deviceConfig.Capture.ShareMode = malgo.Shared

	var selectedID malgo.DeviceID
	useSelected := false
	if id := strings.TrimSpace(cfg.DeviceID); id != "" {
		parsed, parseErr := malgo.ParseDeviceID(id)
		if parseErr != nil {
			_ = ctx.Uninit()
			ctx.Free()
			return nil, fmt.Errorf("perangkat mikrofon yang dipilih tidak valid: %w", parseErr)
		}
		selectedID = parsed
		useSelected = true
		deviceConfig.Capture.DeviceID = unsafe.Pointer(&selectedID[0])
	}

	cap := &Capture{chunks: make(chan []float32, ChunkBuffer)}
	callbacks := malgo.DeviceCallbacks{
		Data: func(_, in []byte, framecount uint32) {
			if len(in) == 0 || framecount == 0 {
				return
			}
			pcm := convertFloat32(in, framecount, gain)
			if pcm == nil {
				return
			}
			cap.frames.Add(uint64(len(pcm)))
			select {
			case cap.chunks <- pcm:
			default:
				cap.drops.Add(1)
			}
		},
	}
	// Keep the device ID alive until ma_device_init has copied it.
	device, err := malgo.InitDevice(ctx.Context, deviceConfig, callbacks)
	runtime.KeepAlive(&selectedID)
	if err != nil {
		_ = ctx.Uninit()
		ctx.Free()
		if useSelected {
			return nil, fmt.Errorf("%w. Perangkat yang dipilih mungkin sudah terputus", friendlyError(err))
		}
		return nil, friendlyError(err)
	}
	if err := device.Start(); err != nil {
		device.Uninit()
		_ = ctx.Uninit()
		ctx.Free()
		return nil, friendlyError(err)
	}
	cap.ctx = ctx
	cap.device = device
	cap.sampleRate = device.SampleRate()
	cap.channels = device.CaptureChannels()
	cap.format = formatName(device.CaptureFormat())
	return cap, nil
}

// Info reports the negotiated capture format.
func (c *Capture) Info() (sampleRate uint32, channels uint32, format string) {
	return c.sampleRate, c.channels, c.format
}

func formatName(f malgo.FormatType) string {
	switch f {
	case malgo.FormatF32:
		return "f32"
	case malgo.FormatS16:
		return "s16"
	case malgo.FormatS24:
		return "s24"
	case malgo.FormatS32:
		return "s32"
	case malgo.FormatU8:
		return "u8"
	default:
		return fmt.Sprintf("format-%d", int(f))
	}
}

// convertFloat32 copies miniaudio's float32 capture buffer, applies gain and
// clamps to [-1, 1]. It never keeps a reference to the C buffer.
func convertFloat32(in []byte, framecount uint32, gain float32) []float32 {
	n := int(framecount)
	if max := len(in) / 4; n > max {
		n = max
	}
	if n <= 0 {
		return nil
	}
	src := unsafe.Slice((*float32)(unsafe.Pointer(&in[0])), n)
	out := make([]float32, n)
	for i, v := range src {
		x := v * gain
		if x > 1 {
			x = 1
		} else if x < -1 {
			x = -1
		}
		if x != x { // NaN
			x = 0
		}
		out[i] = x
	}
	return out
}

// Chunks yields 16 kHz mono float32 audio chunks. The channel is never closed;
// stop reading after Stop returns.
func (c *Capture) Chunks() <-chan []float32 { return c.chunks }

// Drops is the number of callback chunks discarded because the consumer was
// too slow.
func (c *Capture) Drops() uint64 { return c.drops.Load() }

// Frames is the total number of captured samples.
func (c *Capture) Frames() uint64 { return c.frames.Load() }

// Stop releases the microphone. Safe to call multiple times.
func (c *Capture) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	if c.device != nil {
		_ = c.device.Stop()
		c.device.Uninit()
		c.device = nil
	}
	if c.ctx != nil {
		_ = c.ctx.Uninit()
		c.ctx.Free()
		c.ctx = nil
	}
}

// friendlyError translates common miniaudio failures into actionable Indonesian
// messages while preserving the original error text.
func friendlyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, malgo.ErrAccessDenied):
		return fmt.Errorf("akses mikrofon ditolak. Izinkan TinyType mengakses mikrofon di Pengaturan Windows > Privasi & keamanan > Mikrofon (%w)", err)
	case errors.Is(err, malgo.ErrNoDevice), errors.Is(err, malgo.ErrDoesNotExist):
		return fmt.Errorf("mikrofon tidak ditemukan. Pastikan perangkat audio terhubung lalu coba lagi (%w)", err)
	case errors.Is(err, malgo.ErrAlreadyInUse), errors.Is(err, malgo.ErrBusy):
		return fmt.Errorf("mikrofon sedang digunakan aplikasi lain. Tutup aplikasi tersebut lalu coba lagi (%w)", err)
	case errors.Is(err, malgo.ErrInvalidDeviceConfig), errors.Is(err, malgo.ErrFormatNotSupported):
		return fmt.Errorf("perangkat audio tidak mendukung format 16 kHz mono yang dibutuhkan TinyASR (%w)", err)
	case errors.Is(err, malgo.ErrFailedToOpenBackendDevice), errors.Is(err, malgo.ErrFailedToInitBackend):
		return fmt.Errorf("perangkat audio tidak dapat dibuka. Periksa mikrofon dan izin privasi Windows (%w)", err)
	default:
		return fmt.Errorf("gagal memulai mikrofon: %w", err)
	}
}
