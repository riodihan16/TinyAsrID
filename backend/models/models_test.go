package models

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func gzBytes(data []byte) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return b.Bytes()
}

func sha(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func TestResolveDirPreferenceOrder(t *testing.T) {
	specs := []FileSpec{{Name: "a.tzf"}, {Name: "vad.onnx"}}
	base := t.TempDir()
	exeDir := filepath.Join(base, "exe")
	cwd := filepath.Join(base, "cwd")
	appData := filepath.Join(base, "appdata")
	for _, d := range []string{exeDir, cwd, appData} {
		if err := os.MkdirAll(filepath.Join(d, "models"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m := NewManager(specs, nil, "")
	// Nothing ready -> appdata download destination.
	if got := m.ResolveDir("", exeDir, cwd, appData); got != filepath.Join(appData, "models") {
		t.Fatalf("fallback = %q", got)
	}
	// cwd wins over appdata.
	for _, n := range []string{"a.tzf", "vad.onnx"} {
		_ = os.WriteFile(filepath.Join(cwd, "models", n), []byte("x"), 0o600)
	}
	if got := m.ResolveDir("", exeDir, cwd, appData); got != filepath.Join(cwd, "models") {
		t.Fatalf("cwd = %q", got)
	}
	// exe dir wins over cwd.
	for _, n := range []string{"a.tzf", "vad.onnx"} {
		_ = os.WriteFile(filepath.Join(exeDir, "models", n), []byte("x"), 0o600)
	}
	if got := m.ResolveDir("", exeDir, cwd, appData); got != filepath.Join(exeDir, "models") {
		t.Fatalf("exe = %q", got)
	}
	// explicit wins over everything.
	explicit := filepath.Join(base, "explicit")
	if got := m.ResolveDir(explicit, exeDir, cwd, appData); got != explicit {
		t.Fatalf("explicit = %q", got)
	}
}

func TestPrepareDownloadsVerifiesExtractsAndReuses(t *testing.T) {
	rawA := []byte("this is the recognizer model payload")
	rawB := []byte("this is the vad model payload, a bit longer")
	gzA, gzB := gzBytes(rawA), gzBytes(rawB)

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/a.tzf.gz":
			_, _ = w.Write(gzA)
		case "/vad.onnx.gz":
			_, _ = w.Write(gzB)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	specs := []FileSpec{
		{Name: "a.tzf", GZName: "a.tzf.gz", URL: srv.URL + "/a.tzf.gz", Label: "A", RawSHA256: sha(rawA), GzSHA256: sha(gzA), RawSize: int64(len(rawA)), GzSize: int64(len(gzA))},
		{Name: "vad.onnx", GZName: "vad.onnx.gz", URL: srv.URL + "/vad.onnx.gz", Label: "VAD", RawSHA256: sha(rawB), GzSHA256: sha(gzB), RawSize: int64(len(rawB)), GzSize: int64(len(gzB))},
	}
	dir := filepath.Join(t.TempDir(), "models")
	m := NewManager(specs, srv.Client(), dir)
	if m.Ready() {
		t.Fatal("should not be ready before download")
	}
	var progressCalls int
	if err := m.Prepare(context.Background(), func(Status) { progressCalls++ }); err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("HTTP hits = %d, want 2", hits.Load())
	}
	if progressCalls == 0 {
		t.Fatal("expected progress callbacks")
	}
	gotA, _ := os.ReadFile(filepath.Join(dir, "a.tzf"))
	gotB, _ := os.ReadFile(filepath.Join(dir, "vad.onnx"))
	if !bytes.Equal(gotA, rawA) || !bytes.Equal(gotB, rawB) {
		t.Fatal("extracted files differ from source")
	}
	if !m.Ready() {
		t.Fatal("should be ready after Prepare")
	}
	st := m.Status()
	if st.State != StateReady || st.Progress != 1 {
		t.Fatalf("unexpected final status: %+v", st)
	}

	// Second Prepare must reuse existing files and not hit the network.
	if err := m.Prepare(context.Background(), nil); err != nil {
		t.Fatalf("second Prepare: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("files were downloaded again: hits=%d", hits.Load())
	}
}

func TestPrepareRejectsBadChecksum(t *testing.T) {
	raw := []byte("payload")
	gz := gzBytes(raw)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(gz)
	}))
	defer srv.Close()
	spec := FileSpec{Name: "a.tzf", GZName: "a.tzf.gz", URL: srv.URL + "/a.tzf.gz", Label: "A", GzSHA256: "deadbeef", RawSHA256: sha(raw), GzSize: int64(len(gz))}
	dir := filepath.Join(t.TempDir(), "models")
	m := NewManager([]FileSpec{spec}, srv.Client(), dir)
	err := m.Prepare(context.Background(), nil)
	if err == nil {
		t.Fatal("expected checksum error")
	}
	if fileUsable(filepath.Join(dir, "a.tzf")) {
		t.Fatal("bad download must not produce an unpacked model")
	}
	if m.Status().State != StateError {
		t.Fatalf("status = %+v", m.Status())
	}
}

func TestPrepareRejectsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer srv.Close()
	spec := FileSpec{Name: "a.tzf", GZName: "a.tzf.gz", URL: srv.URL + "/a.tzf.gz", Label: "A"}
	m := NewManager([]FileSpec{spec}, srv.Client(), filepath.Join(t.TempDir(), "models"))
	if err := m.Prepare(context.Background(), nil); err == nil {
		t.Fatal("expected HTTP error")
	}
}

func TestDefaultSpecsMatchOfficialManifest(t *testing.T) {
	specs := DefaultSpecs()
	if len(specs) != 3 {
		t.Fatalf("expected 3 default files, got %d", len(specs))
	}
	byName := map[string]FileSpec{}
	for _, s := range specs {
		byName[s.Name] = s
	}
	if byName["id-ms.tzf"].GzSize != 31307736 || byName["silero_vad.onnx"].GzSize != 1936861 || byName["tinypar.tpar"].GzSize != 714826 {
		t.Fatalf("unexpected compressed sizes: %+v", specs)
	}
	if byName["id-ms.tzf"].RawSize != 37020915 || byName["silero_vad.onnx"].RawSize != 2204103 || byName["tinypar.tpar"].RawSize != 809036 {
		t.Fatalf("unexpected uncompressed sizes: %+v", specs)
	}
	for _, s := range specs {
		if s.URL == "" || s.RawSHA256 == "" || s.GzSHA256 == "" {
			t.Fatalf("incomplete spec: %+v", s)
		}
	}
}
