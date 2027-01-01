// Package models resolves TinyASR model files and downloads them on first run.
//
// Models are deliberately kept outside the executable. TinyType looks for an
// external "models" directory next to the executable, in the working
// directory, and finally in %LOCALAPPDATA%\TinyType\models. Missing files are
// fetched from the official TelegramMessenger/TinyASR repository on Hugging
// Face, verified by SHA-256, unzipped and atomically moved into place.
package models

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tinytype/backend/asr"
	"tinytype/backend/logging"
)

const hfBase = "https://huggingface.co/TelegramMessenger/TinyASR/resolve/main/models/"

// FileSpec describes one runtime model and its official gzipped download.
type FileSpec struct {
	Name      string `json:"name"`
	GZName    string `json:"gzName"`
	URL       string `json:"url"`
	Label     string `json:"label"`
	RawSHA256 string `json:"rawSha256"`
	GzSHA256  string `json:"gzSha256"`
	RawSize   int64  `json:"rawSize"`
	GzSize    int64  `json:"gzSize"`
}

// DefaultSpecs are the files needed for Indonesian/Malay recognition with
// Silero VAD and optional paragraph formatting.
func DefaultSpecs() []FileSpec {
	return []FileSpec{
		{
			Name: "id-ms.tzf", GZName: "id-ms.tzf.gz", URL: hfBase + "id-ms.tzf.gz",
			Label: "Model bahasa Indonesia/Melayu", RawSHA256: "6cf71c6dff66da4e56b82cba4aa1b2042674cd3da3ba599e84e9fdf9b3533b3b",
			GzSHA256: "5f4dc3a9a59b4ffbac3dfcef3cbd487c1859cb3967f38c1400e7a85230ae7eac", RawSize: 37020915, GzSize: 31307736,
		},
		{
			Name: "silero_vad.onnx", GZName: "silero_vad.onnx.gz", URL: hfBase + "silero_vad.onnx.gz",
			Label: "Silero VAD", RawSHA256: "f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31",
			GzSHA256: "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13", RawSize: 2204103, GzSize: 1936861,
		},
		{
			Name: "tinypar.tpar", GZName: "tinypar.tpar.gz", URL: hfBase + "tinypar.tpar.gz",
			Label: "Model pemformatan paragraf (opsional)", RawSHA256: "0a1d94dd4580a67ba3a38946ff66681e2640bf02e411604410a12b6103896ac9",
			GzSHA256: "cc84c450dd4e4fd84932e09f1e4154cced22ce2026a2e949d26ceeca072a4d50", RawSize: 809036, GzSize: 714826,
		},
	}
}

// States reported to the UI.
const (
	StateMissing     = "missing"
	StateDownloading = "downloading"
	StateLoading     = "loading"
	StateReady       = "ready"
	StateError       = "error"
)

// Status is the model setup snapshot sent to the frontend.
type Status struct {
	State         string  `json:"state"`
	Message       string  `json:"message"`
	Progress      float64 `json:"progress"`
	CurrentFile   string  `json:"currentFile"`
	Dir           string  `json:"dir"`
	DownloadBytes int64   `json:"downloadBytes"`
	TotalBytes    int64   `json:"totalBytes"`
	Error         string  `json:"error"`
}

// Manager resolves and prepares model files.
type Manager struct {
	mu     sync.Mutex
	specs  []FileSpec
	client *http.Client
	dir    string
	status Status
}

// NewManager creates a model manager. A nil client uses a 15-minute-timeout
// HTTP client.
func NewManager(specs []FileSpec, client *http.Client, dir string) *Manager {
	if len(specs) == 0 {
		specs = DefaultSpecs()
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Minute}
	}
	m := &Manager{specs: specs, client: client, dir: dir}
	m.status = Status{State: StateMissing, Dir: dir, Message: "Model TinyASR belum tersedia"}
	if m.Ready() {
		m.status.State = StateReady
		m.status.Message = "Model TinyASR siap"
	}
	return m
}

// Specs returns a copy of the model file specs.
func (m *Manager) Specs() []FileSpec { return append([]FileSpec(nil), m.specs...) }

// Dir returns the active models directory.
func (m *Manager) Dir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dir
}

// SetDir switches the models directory and refreshes readiness.
func (m *Manager) SetDir(dir string) {
	m.mu.Lock()
	m.dir = dir
	m.status.Dir = dir
	m.mu.Unlock()
	if m.Ready() {
		m.updateStatus(func(s *Status) {
			s.State = StateReady
			s.Message = "Model TinyASR siap"
			s.Error = ""
			s.Progress = 1
		})
	} else {
		m.updateStatus(func(s *Status) {
			s.State = StateMissing
			s.Message = "Model TinyASR belum tersedia"
			s.Error = ""
			s.Progress = 0
		})
	}
}

// Ready reports whether the required model files (recognizer + VAD) exist.
func (m *Manager) Ready() bool {
	dir := m.Dir()
	if dir == "" {
		return false
	}
	for _, spec := range m.specs {
		if spec.Name == "tinypar.tpar" {
			continue
		}
		if !fileUsable(filepath.Join(dir, spec.Name)) {
			return false
		}
	}
	return len(m.specs) > 0
}

func fileUsable(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Size() > 0
}

// Paths returns the expected paths inside the active directory.
func (m *Manager) Paths() asr.Paths {
	dir := m.Dir()
	return asr.Paths{
		ASR:  filepath.Join(dir, "id-ms.tzf"),
		VAD:  filepath.Join(dir, "silero_vad.onnx"),
		Para: filepath.Join(dir, "tinypar.tpar"),
	}
}

// HasFile reports whether a spec's unpacked file exists.
func (m *Manager) HasFile(name string) bool {
	return fileUsable(filepath.Join(m.Dir(), name))
}

// ResolveDir picks the models directory:
//  1. explicit (TINYTYPE_MODELS_DIR) when non-empty;
//  2. <exeDir>/models when required files exist;
//  3. <cwd>/models when required files exist;
//  4. <appDataDir>/models when required files exist;
//  5. <appDataDir>/models as the download destination.
func (m *Manager) ResolveDir(explicit, exeDir, cwd, appDataDir string) string {
	if strings.TrimSpace(explicit) != "" {
		dir := filepath.Clean(explicit)
		m.SetDir(dir)
		return dir
	}
	type candidate struct {
		dir  string
		kind string
	}
	candidates := []candidate{
		{filepath.Join(exeDir, "models"), "executable"},
		{filepath.Join(cwd, "models"), "working-directory"},
		{filepath.Join(appDataDir, "models"), "appdata"},
	}
	for _, c := range candidates {
		if m.dirReady(c.dir) {
			m.SetDir(c.dir)
			logging.Infof("model TinyASR ditemukan di folder %s: %s", c.kind, c.dir)
			return c.dir
		}
	}
	dest := filepath.Join(appDataDir, "models")
	m.SetDir(dest)
	logging.Infof("model TinyASR belum lengkap; folder unduhan: %s", dest)
	return dest
}

func (m *Manager) dirReady(dir string) bool {
	for _, spec := range m.specs {
		if spec.Name == "tinypar.tpar" {
			continue
		}
		if !fileUsable(filepath.Join(dir, spec.Name)) {
			return false
		}
	}
	return len(m.specs) > 0
}

// Status returns the latest status copy.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// SetReady marks the model files as downloaded and successfully loaded.
func (m *Manager) SetReady() {
	m.updateStatus(func(s *Status) {
		s.State = StateReady
		s.Message = "Model TinyASR siap"
		s.Progress = 1
		s.CurrentFile = ""
		s.Error = ""
	})
}

// SetLoading marks the model files as being loaded by TinyASR.
func (m *Manager) SetLoading() {
	m.updateStatus(func(s *Status) {
		s.State = StateLoading
		s.Message = "Memuat model TinyASR..."
		s.Error = ""
		s.Progress = 1
	})
}

// SetError marks model loading/preparation as failed.
func (m *Manager) SetError(msg string) {
	m.updateStatus(func(s *Status) {
		s.State = StateError
		s.Message = "Model TinyASR gagal disiapkan"
		s.Error = msg
	})
}

func (m *Manager) updateStatus(fn func(*Status)) {
	m.mu.Lock()
	fn(&m.status)
	m.status.Dir = m.dir
	m.mu.Unlock()
}

// Prepare ensures every model file exists, downloading and unpacking as
// needed. onProgress (optional) is called with snapshots during long work.
func (m *Manager) Prepare(ctx context.Context, onProgress func(Status)) error {
	dir := m.Dir()
	if dir == "" {
		return errors.New("folder model belum ditentukan")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("buat folder model: %w", err)
	}

	var totalGZ int64
	for _, spec := range m.specs {
		totalGZ += spec.GzSize
	}
	var finishedGZ int64

	for _, spec := range m.specs {
		if err := ctx.Err(); err != nil {
			m.SetError("Persiapan model dibatalkan")
			return err
		}
		rawPath := filepath.Join(dir, spec.Name)
		gzPath := filepath.Join(dir, spec.GZName)

		if fileUsable(rawPath) {
			finishedGZ += spec.GzSize
			continue
		}

		if fileUsable(gzPath) && spec.GzSHA256 != "" && !fileMatchesSHA256(gzPath, spec.GzSHA256) {
			logging.Warnf("checksum model terkompresi tidak cocok, mengunduh ulang: %s", spec.GZName)
			_ = os.Remove(gzPath)
		}

		if !fileUsable(gzPath) {
			m.updateStatus(func(s *Status) {
				s.State = StateDownloading
				s.Message = "Mengunduh " + spec.Label + "..."
				s.CurrentFile = spec.GZName
				s.Error = ""
			})
			logging.Infof("mengunduh model %s", spec.GZName)
			base := finishedGZ
			err := m.download(ctx, spec, gzPath, func(downloaded, contentLength int64) {
				total := totalGZ
				if total <= 0 {
					total = spec.GzSize
				}
				cur := base + downloaded
				if cur > total {
					cur = total
				}
				m.emitProgress(onProgress, StateDownloading, "Mengunduh "+spec.Label+"...", spec.GZName, cur, total)
			})
			if err != nil {
				msg := fmt.Sprintf("Gagal mengunduh %s: %v. Periksa koneksi internet lalu coba lagi.", spec.Label, err)
				m.SetError(msg)
				return errors.New(msg)
			}
		}

		m.updateStatus(func(s *Status) {
			s.State = StateDownloading
			s.Message = "Mengekstrak " + spec.Label + "..."
			s.CurrentFile = spec.Name
		})
		if err := m.decompress(ctx, spec, gzPath, rawPath); err != nil {
			msg := fmt.Sprintf("Gagal mengekstrak %s: %v", spec.Label, err)
			m.SetError(msg)
			return errors.New(msg)
		}
		finishedGZ += spec.GzSize
		m.emitProgress(onProgress, StateDownloading, "Model "+spec.Label+" siap", "", finishedGZ, totalGZ)
	}

	m.updateStatus(func(s *Status) {
		s.State = StateReady
		s.Message = "Model TinyASR siap"
		s.Progress = 1
		s.CurrentFile = ""
		s.Error = ""
		s.DownloadBytes = totalGZ
		s.TotalBytes = totalGZ
	})
	if onProgress != nil {
		onProgress(m.Status())
	}
	return nil
}

func (m *Manager) emitProgress(onProgress func(Status), state, message, current string, done, total int64) {
	if total <= 0 {
		total = 1
	}
	if done > total {
		done = total
	}
	m.updateStatus(func(s *Status) {
		s.State = state
		s.Message = message
		s.CurrentFile = current
		s.DownloadBytes = done
		s.TotalBytes = total
		s.Progress = float64(done) / float64(total)
	})
	if onProgress != nil {
		onProgress(m.Status())
	}
}

func (m *Manager) download(ctx context.Context, spec FileSpec, dest string, onBytes func(downloaded, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "TinyType/1.0 (+offline voice keyboard)")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server mengembalikan HTTP %d", resp.StatusCode)
	}

	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}

	hash := sha256.New()
	buf := make([]byte, 256*1024)
	var downloaded int64
	lastReport := time.Now()
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				cleanup()
				return err
			}
			hash.Write(buf[:n])
			downloaded += int64(n)
			if time.Since(lastReport) > 100*time.Millisecond {
				onBytes(downloaded, resp.ContentLength)
				lastReport = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			cleanup()
			return readErr
		}
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	onBytes(downloaded, downloaded)

	got := hex.EncodeToString(hash.Sum(nil))
	if spec.GzSHA256 != "" && !strings.EqualFold(got, spec.GzSHA256) {
		_ = os.Remove(tmp)
		return fmt.Errorf("checksum SHA-256 tidak cocok")
	}
	if spec.GzSize > 0 && downloaded != spec.GzSize {
		_ = os.Remove(tmp)
		return fmt.Errorf("ukuran unduhan %d byte, seharusnya %d byte", downloaded, spec.GzSize)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (m *Manager) decompress(ctx context.Context, spec FileSpec, gzPath, rawPath string) error {
	in, err := os.Open(gzPath)
	if err != nil {
		return err
	}
	defer in.Close()
	zr, err := gzip.NewReader(in)
	if err != nil {
		return fmt.Errorf("file gzip tidak valid: %w", err)
	}
	defer zr.Close()

	tmp := rawPath + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = out.Close()
		_ = os.Remove(tmp)
	}
	hash := sha256.New()
	buf := make([]byte, 256*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			cleanup()
			return err
		}
		n, readErr := zr.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				cleanup()
				return err
			}
			hash.Write(buf[:n])
			written += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			cleanup()
			return fmt.Errorf("gagal mengekstrak gzip: %w", readErr)
		}
	}
	if err := out.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	got := hex.EncodeToString(hash.Sum(nil))
	if spec.RawSHA256 != "" && !strings.EqualFold(got, spec.RawSHA256) {
		_ = os.Remove(tmp)
		return fmt.Errorf("checksum SHA-256 hasil ekstrak tidak cocok")
	}
	if spec.RawSize > 0 && written != spec.RawSize {
		_ = os.Remove(tmp)
		return fmt.Errorf("ukuran hasil ekstrak %d byte, seharusnya %d byte", written, spec.RawSize)
	}
	if err := os.Rename(tmp, rawPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func fileMatchesSHA256(path, want string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want)
}
