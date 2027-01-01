package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"tinytype/backend/asr"
	"tinytype/backend/audio"
	"tinytype/backend/clipboard"
	"tinytype/backend/config"
	"tinytype/backend/dictation"
	"tinytype/backend/indicator"
	"tinytype/backend/inject"
	"tinytype/backend/keyboard"
	"tinytype/backend/logging"
	"tinytype/backend/models"
	"tinytype/backend/sysinfo"
	"tinytype/backend/transcript"
	"tinytype/backend/tray"
)

// App is the Wails-bound application object.
type App struct {
	ctx context.Context

	store    *config.Store
	dataDir  string
	logPath  string
	modelMgr *models.Manager
	modelDir string
	engine   *asr.Engine
	svc      *dictation.Service
	inj      *inject.Injector
	sysMon   *sysinfo.Monitor

	bgCtx    context.Context
	bgCancel context.CancelFunc

	cfgMu sync.Mutex
	cfg   config.Config

	hotkeyMu         sync.Mutex
	hotkeyMgr        *keyboard.Manager
	activeHotkey     keyboard.Hotkey
	hotkeyRegistered bool
	hotkeySuspended  bool
	hotkeyWarning    string

	trayMu  sync.Mutex
	trayMgr *tray.Manager

	indicatorMu  sync.Mutex
	indicatorMgr *indicator.Manager

	loadMu  sync.Mutex
	loading bool

	startedAt time.Time

	// startupFn is injectable so tests never touch the user's registry.
	startupFn func(enabled bool, exePath string) error
}

// asrAdapter lets *asr.Engine satisfy dictation.ASR.
type asrAdapter struct{ engine *asr.Engine }

func (a *asrAdapter) NewSession(lang string) (dictation.StreamSession, error) {
	return a.engine.NewSession(lang)
}

func (a *asrAdapter) Transcribe(pcm []float32, lang string) (string, []transcript.Word, error) {
	return a.engine.Transcribe(pcm, lang)
}

// audioAdapter lets audio.Start satisfy dictation.AudioBackend.
type audioAdapter struct{}

func (audioAdapter) Start(cfg audio.Config) (dictation.AudioStream, error) {
	return audio.Start(cfg)
}

// HotkeyState is the live shortcut status.
type HotkeyState struct {
	Desired        keyboard.Hotkey `json:"desired"`
	Active         keyboard.Hotkey `json:"active"`
	ActiveDisplay  string          `json:"activeDisplay"`
	DesiredDisplay string          `json:"desiredDisplay"`
	Registered     bool            `json:"registered"`
	Suspended      bool            `json:"suspended"`
	Warning        string          `json:"warning"`
}

// RuntimeStats is polled by the status bar.
type RuntimeStats struct {
	CPUPercent       float64 `json:"cpuPercent"`
	MemoryMB         float64 `json:"memoryMB"`
	Goroutines       int     `json:"goroutines"`
	ModelLoaded      bool    `json:"modelLoaded"`
	ActiveHotkey     string  `json:"activeHotkey"`
	HotkeyRegistered bool    `json:"hotkeyRegistered"`
}

// Bootstrap is the complete initial state for the frontend.
type Bootstrap struct {
	AppName            string                     `json:"appName"`
	Version            string                     `json:"version"`
	Config             config.Config              `json:"config"`
	Snapshot           dictation.Snapshot         `json:"snapshot"`
	Devices            []audio.Device             `json:"devices"`
	DeviceError        string                     `json:"deviceError"`
	Model              models.Status              `json:"model"`
	ModelDir           string                     `json:"modelDir"`
	Hotkey             HotkeyState                `json:"hotkey"`
	Languages          []config.SupportedLanguage `json:"languages"`
	SupportedKeys      []string                   `json:"supportedKeys"`
	SupportedModifiers []string                   `json:"supportedModifiers"`
	LogPath            string                     `json:"logPath"`
	DataDir            string                     `json:"dataDir"`
	TinyASRVersion     uint32                     `json:"tinyasrVersion"`
	History            []config.HistoryEntry      `json:"history"`
	Models             []models.FileSpec          `json:"models"`
}

// NewApp loads configuration and initializes every backend service. It never
// opens the UI or registers a hotkey yet; that happens in startup/OnStartup.
func NewApp() *App {
	store := config.NewStore(config.DefaultDir())
	a := &App{
		store:     store,
		dataDir:   store.Dir,
		engine:    &asr.Engine{},
		inj:       inject.NewInjector(),
		sysMon:    sysinfo.NewMonitor(),
		startedAt: time.Now(),
		startupFn: config.SetLaunchAtStartup,
	}
	if logPath, err := logging.Init(store.LogDir()); err == nil {
		a.logPath = logPath
	}
	cfg, err := store.Load()
	if err != nil {
		logging.Errorf("konfigurasi tidak dapat dimuat, memakai bawaan: %v", err)
		cfg = config.Default()
	}
	if err := cfg.Normalize(); err != nil {
		logging.Errorf("konfigurasi tidak valid, memakai bawaan: %v", err)
		cfg = config.Default()
	}
	a.cfg = cfg

	a.modelMgr = models.NewManager(models.DefaultSpecs(), nil, "")
	exeDir := executableDir()
	cwd, _ := os.Getwd()
	a.modelDir = a.modelMgr.ResolveDir(os.Getenv("TINYTYPE_MODELS_DIR"), exeDir, cwd, store.Dir)

	a.svc = dictation.NewService(cfg, &asrAdapter{engine: a.engine}, audioAdapter{}, a.inj, store, a.emit)
	a.svc.SetLoading("Memuat model TinyASR...", "Menyiapkan pengenalan suara offline")
	return a
}

func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func executablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

func (a *App) startMinimized() bool {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	return a.cfg.StartMinimized
}

func (a *App) currentConfig() config.Config {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	return a.cfg
}

// startup is called by Wails when the runtime is ready.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.bgCtx, a.bgCancel = context.WithCancel(context.Background())
	logging.Infof("TinyType %s dimulai; data=%s model=%s", config.AppVersion, a.dataDir, a.modelDir)

	go a.inj.RunTracker(a.bgCtx)
	a.startIndicator()
	a.installStartupHotkey()
	a.startTray()
	a.triggerModelLoad()
}

// shutdown is called by Wails on exit.
func (a *App) shutdown(ctx context.Context) {
	logging.Infof("TinyType akan berhenti")
	if a.bgCancel != nil {
		a.bgCancel()
	}
	a.svc.Shutdown(8 * time.Second)
	a.stopHotkeyManager()
	a.stopIndicator()
	a.stopTray()
	a.engine.Close()
	logging.Infof("TinyType berhenti")
	logging.Close()
}

// emit forwards backend events to the frontend and refreshes tray state.
func (a *App) emit(event string, data any) {
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, event, data)
	}
	if event == dictation.EventState {
		if st, ok := data.(dictation.StateUpdate); ok {
			a.updateBackgroundIndicator(st)
		}
		a.refreshTray()
	}
}

// indicatorContent maps a dictation state to the text of the floating pill.
// It is pure so it can be unit-tested without opening a window.
func indicatorContent(st dictation.StateUpdate, shortcut string) (state, title, subtitle string) {
	if shortcut == "" {
		shortcut = keyboard.DefaultHotkey().Display()
	}
	switch st.State {
	case dictation.StateListening:
		return "listening", "TinyType mendengarkan...", "Tekan " + shortcut + " untuk selesai"
	case dictation.StateProcessing:
		return "processing", "Memproses transkripsi...", "Second pass TinyASR berjalan lokal di perangkat"
	case dictation.StateSuccess:
		title = st.Message
		if title == "" {
			title = "Transkripsi selesai"
		}
		subtitle = st.Hint
		if subtitle == "" {
			subtitle = "Teks final sudah diproses"
		}
		return "success", title, subtitle
	case dictation.StateError:
		title = st.Message
		if title == "" {
			title = "Terjadi kesalahan"
		}
		subtitle = st.Hint
		if subtitle == "" {
			subtitle = "Buka jendela TinyType untuk detail"
		}
		return "error", title, subtitle
	default:
		return "hidden", "", ""
	}
}

// updateBackgroundIndicator shows/hides the always-on-top click-through pill
// according to the current dictation state. If the user disabled it in
// Settings, the tray tooltip still reflects the state.
func (a *App) updateBackgroundIndicator(st dictation.StateUpdate) {
	a.indicatorMu.Lock()
	ind := a.indicatorMgr
	a.indicatorMu.Unlock()
	if ind == nil {
		return
	}
	cfg := a.currentConfig()
	if !cfg.ShowIndicator {
		ind.Hide()
		return
	}
	shortcut := a.hotkeyState().ActiveDisplay
	if shortcut == "" {
		shortcut = cfg.Hotkey.Display()
	}
	state, title, subtitle := indicatorContent(st, shortcut)
	if state == "hidden" {
		ind.Hide()
		return
	}
	ind.Show(state, title, subtitle)
}

func (a *App) refreshTray() {
	a.trayMu.Lock()
	tr := a.trayMgr
	a.trayMu.Unlock()
	if tr != nil {
		tr.Refresh()
	}
}

// --- UI-bound methods -----------------------------------------------------

// GetBootstrapState returns everything the frontend needs after mounting or
// reloading.
func (a *App) GetBootstrapState() Bootstrap {
	a.cfgMu.Lock()
	cfg := a.cfg
	a.cfgMu.Unlock()

	devices, deviceErr := audio.ListDevices()
	deviceErrMsg := ""
	if deviceErr != nil {
		deviceErrMsg = deviceErr.Error()
	}
	history, err := a.store.LoadHistory()
	if err != nil {
		logging.Warnf("riwayat tidak dapat dimuat: %v", err)
		history = []config.HistoryEntry{}
	}
	hks := a.hotkeyState()
	return Bootstrap{
		AppName:            config.AppName,
		Version:            config.AppVersion,
		Config:             cfg,
		Snapshot:           a.svc.Snapshot(),
		Devices:            devices,
		DeviceError:        deviceErrMsg,
		Model:              a.modelMgr.Status(),
		ModelDir:           a.modelMgr.Dir(),
		Hotkey:             hks,
		Languages:          config.SupportedLanguages(),
		SupportedKeys:      keyboard.SupportedKeys(),
		SupportedModifiers: keyboard.SupportedModifiers(),
		LogPath:            a.logPath,
		DataDir:            a.dataDir,
		TinyASRVersion:     asr.Version(),
		History:            history,
		Models:             a.modelMgr.Specs(),
	}
}

// GetSnapshot is a lighter refresh endpoint.
func (a *App) GetSnapshot() Bootstrap {
	return a.GetBootstrapState()
}

// StartDictation starts microphone capture and live transcription.
func (a *App) StartDictation() error {
	err := a.svc.Start()
	if err != nil {
		logging.Errorf("StartDictation: %v", err)
	}
	return err
}

// StopDictation stops capture and starts finalization.
func (a *App) StopDictation() error {
	return a.svc.Stop()
}

// ToggleDictation is used by the main microphone button.
func (a *App) ToggleDictation() error {
	err := a.svc.Toggle()
	if err != nil {
		logging.Errorf("ToggleDictation: %v", err)
	}
	return err
}

// GetDevices re-enumerates capture endpoints.
func (a *App) GetDevices() ([]audio.Device, error) {
	return audio.ListDevices()
}

// SaveConfig validates, applies and persists settings. A hotkey that Windows
// cannot register returns an error and leaves the previous shortcut active.
func (a *App) SaveConfig(next config.Config) (config.Config, error) {
	if err := next.Normalize(); err != nil {
		return a.currentConfig(), err
	}
	if a.svc.Active() {
		return a.currentConfig(), errors.New("hentikan dikte terlebih dahulu sebelum menyimpan pengaturan")
	}
	// cfgMu is held until the SaveConfig return paths below finish.

	a.cfgMu.Lock()
	old := a.cfg

	hotkeyChanged := old.Hotkey.Display() != next.Hotkey.Display()
	startupChanged := old.LaunchAtStartup != next.LaunchAtStartup

	if hotkeyChanged {
		if err := a.applyHotkeyChange(next.Hotkey); err != nil {
			a.cfgMu.Unlock()
			logging.Warnf("perubahan shortcut ditolak: %v", err)
			return old, err
		}
	}

	exe := executablePath()
	if startupChanged {
		if err := a.startupFn(next.LaunchAtStartup, exe); err != nil {
			if hotkeyChanged {
				_ = a.applyHotkeyChange(old.Hotkey)
			}
			a.cfgMu.Unlock()
			return old, fmt.Errorf("gagal mengatur TinyType saat Windows dinyalakan: %w", err)
		}
	}

	if err := a.store.Save(next); err != nil {
		if hotkeyChanged {
			_ = a.applyHotkeyChange(old.Hotkey)
		}
		if startupChanged {
			_ = a.startupFn(old.LaunchAtStartup, exe)
		}
		a.cfgMu.Unlock()
		return old, fmt.Errorf("gagal menyimpan konfigurasi: %w", err)
	}

	a.cfg = next
	a.svc.SetConfig(next)
	hkState := a.hotkeyStateFor(next.Hotkey)
	a.cfgMu.Unlock()
	logging.Infof("konfigurasi disimpan: hotkey=%s lang=%s mic=%q gain=%.2f startMinimized=%v launchAtStartup=%v restoreClipboard=%v",
		next.Hotkey.Display(), next.Language, next.MicrophoneName, next.InputGain, next.StartMinimized, next.LaunchAtStartup, next.RestoreClipboard)
	a.emit("hotkey:state", hkState)
	return next, nil
}

// RestoreDefaultHotkey registers Ctrl+Space and persists it.
func (a *App) RestoreDefaultHotkey() (config.Config, error) {
	cfg := a.currentConfig()
	cfg.Hotkey = keyboard.DefaultHotkey()
	return a.SaveConfig(cfg)
}

// SuspendHotkey temporarily unregisters the global shortcut while the user is
// recording a new one, so pressing the old combination does not start dictation.
func (a *App) SuspendHotkey() error {
	a.hotkeyMu.Lock()
	if a.hotkeySuspended {
		a.hotkeyMu.Unlock()
		return nil
	}
	if a.hotkeyMgr != nil {
		a.hotkeyMgr.Stop()
	}
	a.hotkeyRegistered = false
	a.hotkeySuspended = true
	a.hotkeyMu.Unlock()
	a.emit("hotkey:state", a.hotkeyState())
	return nil
}

// ResumeHotkey re-registers the previously active shortcut after a cancelled
// shortcut recording.
func (a *App) ResumeHotkey() error {
	cfg := a.currentConfig()
	a.hotkeyMu.Lock()
	if !a.hotkeySuspended {
		a.hotkeyMu.Unlock()
		return nil
	}
	a.hotkeySuspended = false
	if a.hotkeyMgr == nil {
		a.hotkeyMgr = a.newHotkeyManager()
	}
	var err error
	if a.activeHotkey.Key != "" {
		err = a.hotkeyMgr.Start(a.activeHotkey)
		if err == nil {
			a.hotkeyRegistered = true
			a.hotkeyMu.Unlock()
			a.emit("hotkey:state", a.hotkeyStateFor(cfg.Hotkey))
			return nil
		}
	}
	// Previous active shortcut could not be restored; try the configured one
	// with fallbacks so the app keeps a working activation method.
	active, warning, ok := installWithFallback(a.hotkeyMgr, cfg.Hotkey)
	a.activeHotkey = active
	a.hotkeyWarning = warning
	a.hotkeyRegistered = ok
	if err != nil && warning == "" {
		a.hotkeyWarning = err.Error()
	}
	a.hotkeyMu.Unlock()
	a.emit("hotkey:state", a.hotkeyStateFor(cfg.Hotkey))
	return nil
}

// GetHotkeyState returns the live shortcut status.
func (a *App) GetHotkeyState() HotkeyState { return a.hotkeyState() }

// GetHistory returns persisted transcript history, newest first.
func (a *App) GetHistory() ([]config.HistoryEntry, error) {
	return a.store.LoadHistory()
}

// ClearHistory deletes all persisted transcript history.
func (a *App) ClearHistory() error {
	err := a.store.ClearHistory()
	if err == nil {
		a.emit(dictation.EventHistory, nil)
	}
	return err
}

// CopyText copies arbitrary text (for the preview / history copy buttons).
func (a *App) CopyText(text string) error {
	if err := clipboard.SetText(text); err != nil {
		logging.Warnf("CopyText gagal: %v", err)
		return err
	}
	return nil
}

// RetryLoadModel retries model download/loading after an error.
func (a *App) RetryLoadModel() error {
	if a.engine.Loaded() {
		return nil
	}
	a.triggerModelLoad()
	return nil
}

// GetRuntimeStats returns measured CPU/memory/goroutine stats.
func (a *App) GetRuntimeStats() RuntimeStats {
	s := a.sysMon.Sample()
	hs := a.hotkeyState()
	return RuntimeStats{
		CPUPercent:       s.CPUPercent,
		MemoryMB:         s.MemoryMB,
		Goroutines:       s.Goroutines,
		ModelLoaded:      a.engine.Loaded(),
		ActiveHotkey:     hs.ActiveDisplay,
		HotkeyRegistered: hs.Registered,
	}
}

// HideToTray hides the main window; dictation keeps working via the global shortcut.
func (a *App) HideToTray() error {
	if a.ctx != nil {
		wailsruntime.WindowHide(a.ctx)
	}
	return nil
}

// ShowWindow brings the main window back.
func (a *App) ShowWindow() error {
	a.showWindow()
	return nil
}

// QuitApp exits TinyType completely, removing the tray icon.
func (a *App) QuitApp() error {
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
	return nil
}

// OpenLogFolder opens the log directory in File Explorer.
func (a *App) OpenLogFolder() error {
	return openFolder(a.store.LogDir())
}

// OpenModelsFolder opens the models directory in File Explorer.
func (a *App) OpenModelsFolder() error {
	return openFolder(a.modelMgr.Dir())
}

func openFolder(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return exec.Command("explorer.exe", dir).Start()
}

// --- hotkey -----------------------------------------------------------------

func (a *App) newHotkeyManager() *keyboard.Manager {
	return keyboard.NewManager(func() {
		if err := a.svc.Toggle(); err != nil {
			logging.Errorf("hotkey toggle: %v", err)
		}
	})
}

var fallbackHotkeys = []keyboard.Hotkey{
	{Modifiers: []string{"CTRL"}, Key: "SPACE"},
	{Modifiers: []string{"CTRL", "ALT"}, Key: "SPACE"},
	{Modifiers: []string{"CTRL", "SHIFT"}, Key: "SPACE"},
	{Modifiers: []string{"ALT", "SHIFT"}, Key: "T"},
	{Modifiers: []string{"CTRL", "ALT"}, Key: "T"},
	{Modifiers: []string{"CTRL"}, Key: "F9"},
}

// installWithFallback is called on a manager that is not running. It tries the
// desired shortcut first, then safe fallbacks. It never overwrites the user's
// saved config.
func installWithFallback(mgr *keyboard.Manager, desired keyboard.Hotkey) (active keyboard.Hotkey, warning string, ok bool) {
	err := mgr.Start(desired)
	if err == nil {
		return desired, "", true
	}
	warnings := []string{fmt.Sprintf("%s tidak dapat didaftarkan: %v", desired.Display(), err)}
	for _, fb := range fallbackHotkeys {
		if fb.Display() == desired.Display() {
			continue
		}
		if fbErr := mgr.Start(fb); fbErr == nil {
			warnings = append(warnings, fmt.Sprintf("Sementara menggunakan %s.", fb.Display()))
			return fb, strings.Join(warnings, " "), true
		}
	}
	warnings = append(warnings, "Tidak ada shortcut global yang dapat didaftarkan. Gunakan tombol mikrofon atau menu tray.")
	return keyboard.Hotkey{}, strings.Join(warnings, " "), false
}

func (a *App) installStartupHotkey() {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	a.hotkeyMgr = a.newHotkeyManager()
	active, warning, ok := installWithFallback(a.hotkeyMgr, a.cfg.Hotkey)
	a.activeHotkey = active
	a.hotkeyWarning = warning
	a.hotkeyRegistered = ok
	if ok {
		logging.Infof("shortcut global aktif: %s (diinginkan: %s)", active.Display(), a.cfg.Hotkey.Display())
		if warning != "" {
			logging.Warnf("%s", warning)
		}
	} else {
		logging.Errorf("tidak ada shortcut global yang dapat didaftarkan: %s", warning)
	}
}

func (a *App) applyHotkeyChange(hk keyboard.Hotkey) error {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	if a.hotkeyMgr == nil {
		a.hotkeyMgr = a.newHotkeyManager()
	}
	if _, current := a.hotkeyMgr.Current(); current {
		if err := a.hotkeyMgr.Update(hk); err != nil {
			return err
		}
	} else {
		if err := a.hotkeyMgr.Start(hk); err != nil {
			return err
		}
	}
	a.activeHotkey = hk
	a.hotkeyRegistered = true
	a.hotkeySuspended = false
	a.hotkeyWarning = ""
	return nil
}

func (a *App) stopHotkeyManager() {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	if a.hotkeyMgr != nil {
		a.hotkeyMgr.Stop()
	}
	a.hotkeyRegistered = false
}

// hotkeyState reads the config first, then hotkeyMu (lock order cfgMu ->
// hotkeyMu, matching SaveConfig).
func (a *App) hotkeyState() HotkeyState {
	return a.hotkeyStateFor(a.currentConfig().Hotkey)
}

func (a *App) hotkeyStateFor(desired keyboard.Hotkey) HotkeyState {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	activeDisplay := ""
	if a.hotkeyRegistered && a.activeHotkey.Key != "" {
		activeDisplay = a.activeHotkey.Display()
	}
	return HotkeyState{
		Desired:        desired,
		Active:         a.activeHotkey,
		ActiveDisplay:  activeDisplay,
		DesiredDisplay: desired.Display(),
		Registered:     a.hotkeyRegistered,
		Suspended:      a.hotkeySuspended,
		Warning:        a.hotkeyWarning,
	}
}

// --- tray & window -----------------------------------------------------------

func (a *App) startIndicator() {
	ind, err := indicator.Start()
	if err != nil {
		logging.Warnf("indikator latar tidak tersedia: %v", err)
		return
	}
	a.indicatorMu.Lock()
	a.indicatorMgr = ind
	a.indicatorMu.Unlock()
	logging.Infof("indikator latar aktif")
}

func (a *App) stopIndicator() {
	a.indicatorMu.Lock()
	ind := a.indicatorMgr
	a.indicatorMgr = nil
	a.indicatorMu.Unlock()
	if ind != nil {
		ind.Stop()
	}
}

func (a *App) startTray() {
	tr, err := tray.Start(tray.Callbacks{
		OnOpen:   func() { a.showWindow() },
		OnToggle: func() { _ = a.svc.Toggle() },
		OnExit:   func() { a.quit() },
		State: func() string {
			return a.svc.State().State
		},
	})
	if err != nil {
		logging.Warnf("ikon tray tidak tersedia: %v", err)
		return
	}
	a.trayMu.Lock()
	a.trayMgr = tr
	a.trayMu.Unlock()
	if l, t, r, b, ok := tr.IconRect(); ok {
		logging.Infof("ikon tray aktif di shell (%d,%d)-(%d,%d)", l, t, r, b)
	} else {
		logging.Warnf("ikon tray aktif, tetapi posisinya belum dilaporkan shell")
	}
}

func (a *App) stopTray() {
	a.trayMu.Lock()
	tr := a.trayMgr
	a.trayMgr = nil
	a.trayMu.Unlock()
	if tr != nil {
		tr.Stop()
	}
}

func (a *App) showWindow() {
	if a.ctx == nil {
		return
	}
	wailsruntime.WindowShow(a.ctx)
	wailsruntime.WindowUnminimise(a.ctx)
}

func (a *App) quit() {
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
}

// --- model loading -------------------------------------------------------------

func (a *App) triggerModelLoad() {
	a.loadMu.Lock()
	if a.loading {
		a.loadMu.Unlock()
		return
	}
	a.loading = true
	a.loadMu.Unlock()
	go func() {
		defer func() {
			a.loadMu.Lock()
			a.loading = false
			a.loadMu.Unlock()
		}()
		a.loadModel()
	}()
}

func (a *App) loadModel() {
	if a.engine.Loaded() {
		a.modelMgr.SetReady()
		a.emit("model:status", a.modelMgr.Status())
		a.svc.SetIdle()
		return
	}
	started := time.Now()
	logging.Infof("menyiapkan model TinyASR di %s", a.modelMgr.Dir())
	a.svc.SetLoading("Menyiapkan model TinyASR...", "Mengunduh dan memeriksa model resmi jika belum tersedia")
	a.emit("model:status", a.modelMgr.Status())

	ctx := a.bgCtx
	if ctx == nil {
		ctx = context.Background()
	}
	err := a.modelMgr.Prepare(ctx, func(st models.Status) {
		a.emit("model:status", st)
	})
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		a.modelMgr.SetError(err.Error())
		a.emit("model:status", a.modelMgr.Status())
		a.svc.SetError("Model TinyASR belum siap", err.Error())
		logging.Errorf("persiapan model gagal: %v", err)
		return
	}

	a.modelMgr.SetLoading()
	a.emit("model:status", a.modelMgr.Status())
	a.svc.SetLoading("Memuat model TinyASR...", "Menyiapkan runtime pengenalan suara")

	if err := a.engine.Load(a.modelMgr.Paths()); err != nil {
		a.modelMgr.SetError(err.Error())
		a.emit("model:status", a.modelMgr.Status())
		a.svc.SetError("Gagal memuat model TinyASR", err.Error())
		logging.Errorf("pemuatan model TinyASR gagal: %v", err)
		return
	}
	a.modelMgr.SetReady()
	a.emit("model:status", a.modelMgr.Status())
	a.svc.SetIdle()
	logging.Infof("model TinyASR siap dalam %d ms", time.Since(started).Milliseconds())
}
