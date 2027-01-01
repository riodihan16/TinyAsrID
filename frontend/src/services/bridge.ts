import type {
  Bootstrap,
  Config,
  Device,
  FinalResult,
  HistoryEntry,
  HotkeyState,
  Level,
  ModelStatus,
  Preview,
  RuntimeStats,
  StateUpdate,
} from "@/types";

type AppBridge = Record<string, (...args: unknown[]) => Promise<unknown>>;

interface WailsWindow extends Window {
  go?: { main?: { App?: AppBridge } };
  runtime?: {
    EventsOn: (name: string, callback: (data: unknown) => void) => void;
    EventsOff: (name: string, ...additional: string[]) => void;
  };
}

const w = window as WailsWindow;
const bridge = (): AppBridge | undefined => w.go?.main?.App;
export const isWails = (): boolean => !!bridge();

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const fn = bridge()?.[method];
  if (!fn) {
    throw new Error("Backend TinyType tidak terhubung (jalankan melalui aplikasi TinyType).");
  }
  return (await fn(...args)) as T;
}

function emptyBootstrap(): Bootstrap {
  return {
    appName: "TinyType",
    version: "1.0.0",
    config: {
      hotkey: { modifiers: ["CTRL"], key: "SPACE" },
      microphoneId: "",
      microphoneName: "",
      language: "id",
      startMinimized: false,
      launchAtStartup: false,
      restoreClipboard: true,
      showIndicator: true,
      inputGain: 1,
    },
    snapshot: {
      state: { state: "loading", message: "Menghubungkan ke backend...", hint: "" },
      transcript: { committed: "", partial: "", text: "", words: 0, chars: 0, final: false },
      final: null,
      target: "",
    },
    devices: [],
    deviceError: "",
    model: {
      state: "loading",
      message: "Menghubungkan ke backend...",
      progress: 0,
      currentFile: "",
      dir: "",
      downloadBytes: 0,
      totalBytes: 0,
      error: "",
    },
    modelDir: "",
    hotkey: {
      desired: { modifiers: ["CTRL"], key: "SPACE" },
      active: { modifiers: ["CTRL"], key: "SPACE" },
      activeDisplay: "Ctrl + Space",
      desiredDisplay: "Ctrl + Space",
      registered: false,
      suspended: false,
      warning: "",
    },
    languages: [
      { code: "id", label: "Bahasa Indonesia" },
      { code: "ms", label: "Bahasa Melayu" },
    ],
    supportedKeys: [],
    supportedModifiers: ["CTRL", "ALT", "SHIFT", "WIN"],
    logPath: "",
    dataDir: "",
    tinyasrVersion: 10,
    history: [],
    models: [],
  };
}

export const api = {
  getBootstrapState: async (): Promise<Bootstrap> => {
    if (!isWails()) return emptyBootstrap();
    return call<Bootstrap>("GetBootstrapState");
  },
  startDictation: (): Promise<void> => call<void>("StartDictation"),
  stopDictation: (): Promise<void> => call<void>("StopDictation"),
  toggleDictation: (): Promise<void> => call<void>("ToggleDictation"),
  getDevices: (): Promise<Device[]> => call<Device[]>("GetDevices"),
  saveConfig: (cfg: Config): Promise<Config> => call<Config>("SaveConfig", cfg),
  restoreDefaultHotkey: (): Promise<Config> => call<Config>("RestoreDefaultHotkey"),
  suspendHotkey: (): Promise<void> => call<void>("SuspendHotkey"),
  resumeHotkey: (): Promise<void> => call<void>("ResumeHotkey"),
  getHotkeyState: (): Promise<HotkeyState> => call<HotkeyState>("GetHotkeyState"),
  getHistory: (): Promise<HistoryEntry[]> => call<HistoryEntry[]>("GetHistory"),
  clearHistory: (): Promise<void> => call<void>("ClearHistory"),
  copyText: (text: string): Promise<void> => call<void>("CopyText", text),
  retryLoadModel: (): Promise<void> => call<void>("RetryLoadModel"),
  getRuntimeStats: (): Promise<RuntimeStats> => call<RuntimeStats>("GetRuntimeStats"),
  hideToTray: (): Promise<void> => call<void>("HideToTray"),
  showWindow: (): Promise<void> => call<void>("ShowWindow"),
  quitApp: (): Promise<void> => call<void>("QuitApp"),
  openLogFolder: (): Promise<void> => call<void>("OpenLogFolder"),
  openModelsFolder: (): Promise<void> => call<void>("OpenModelsFolder"),
};

export const events = {
  state: "dictation:state",
  preview: "dictation:preview",
  final: "dictation:final",
  level: "dictation:level",
  model: "model:status",
  hotkey: "hotkey:state",
  history: "history:changed",
} as const;

export function onEvent<T>(name: string, handler: (data: T) => void): () => void {
  if (!w.runtime) return () => {};
  w.runtime.EventsOn(name, (data) => handler(data as T));
  return () => {
    w.runtime?.EventsOff(name);
  };
}

export type {
  StateUpdate,
  Preview,
  FinalResult,
  Level,
  ModelStatus,
  HotkeyState,
};
