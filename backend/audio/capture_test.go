package audio

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
)

func TestConvertFloat32GainClampAndCopy(t *testing.T) {
	frames := []float32{0.5, -0.5, 0.9, -0.9}
	raw := make([]byte, len(frames)*4)
	for i, v := range frames {
		bits := math.Float32bits(v)
		raw[i*4] = byte(bits)
		raw[i*4+1] = byte(bits >> 8)
		raw[i*4+2] = byte(bits >> 16)
		raw[i*4+3] = byte(bits >> 24)
	}
	got := convertFloat32(raw, uint32(len(frames)), 2.0)
	want := []float32{1.0, -1.0, 1.0, -1.0}
	if len(got) != len(want) {
		t.Fatalf("len=%d want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%v want %v", i, got[i], want[i])
		}
	}

	// Gain below 1 leaves headroom.
	got = convertFloat32(raw, 2, 0.5)
	if math.Abs(float64(got[0])-0.25) > 1e-6 || math.Abs(float64(got[1])+0.25) > 1e-6 {
		t.Fatalf("gain 0.5 result = %v", got)
	}

	// The output must not alias the input buffer.
	rawBefore := append([]byte(nil), raw...)
	got[0] = 123
	for i := range raw {
		if raw[i] != rawBefore[i] {
			t.Fatal("output aliases input")
		}
	}
}

func TestConvertFloat32HandlesShortAndEmptyBuffers(t *testing.T) {
	if got := convertFloat32(nil, 10, 1); got != nil {
		t.Fatalf("nil input produced %v", got)
	}
	if got := convertFloat32([]byte{1, 2, 3}, 10, 1); got != nil {
		t.Fatalf("too-short input produced %v", got)
	}
}

func TestFriendlyErrorMessages(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{malgo.ErrAccessDenied, "akses mikrofon ditolak"},
		{malgo.ErrNoDevice, "mikrofon tidak ditemukan"},
		{malgo.ErrAlreadyInUse, "sedang digunakan"},
		{malgo.ErrFailedToOpenBackendDevice, "tidak dapat dibuka"},
		{malgo.ErrFormatNotSupported, "16 kHz mono"},
	}
	for _, tc := range cases {
		got := friendlyError(tc.err).Error()
		if !strings.Contains(strings.ToLower(got), strings.ToLower(tc.want)) {
			t.Fatalf("friendlyError(%v) = %q, want substring %q", tc.err, got, tc.want)
		}
	}
}

func TestListDevicesOnThisMachine(t *testing.T) {
	devs, err := ListDevices()
	if err != nil {
		t.Skipf("sistem audio tidak tersedia di lingkungan uji: %v", err)
	}
	t.Logf("%d capture device(s):", len(devs))
	for i, d := range devs {
		t.Logf("  [%d] %q default=%v id=%s", i, d.Name, d.IsDefault, d.ID)
	}
	if len(devs) > 0 && !devs[0].IsDefault {
		// A default device should sort first if one exists.
		anyDefault := false
		for _, d := range devs {
			anyDefault = anyDefault || d.IsDefault
		}
		if anyDefault {
			t.Fatalf("default device should be first: %+v", devs)
		}
	}
}

func TestCaptureLifecycle(t *testing.T) {
	cap, err := Start(Config{Gain: 1.0})
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "tidak ditemukan") || strings.Contains(msg, "ditolak") || strings.Contains(msg, "tidak dapat dibuka") {
			t.Skipf("mikrofon tidak tersedia di lingkungan uji: %v", err)
		}
		t.Fatalf("Start: %v", err)
	}
	defer cap.Stop()

	rate, channels, format := cap.Info()
	if rate != SampleRate || channels != 1 || format != "f32" {
		t.Fatalf("negotiated capture format = %d Hz / %d ch / %s, want 16000 Hz / 1 ch / f32", rate, channels, format)
	}

	chunks := 0
	deadline := time.After(3 * time.Second)
	for chunks < 2 {
		select {
		case <-cap.Chunks():
			chunks++
		case <-deadline:
			t.Fatalf("no audio chunks received within 3s (frames=%d, drops=%d)", cap.Frames(), cap.Drops())
		}
	}
	t.Logf("received %d chunk(s), %d frame(s), %d drop(s), format=%d/%d/%s", chunks, cap.Frames(), cap.Drops(), rate, channels, format)
	cap.Stop()
	cap.Stop() // idempotent
}
