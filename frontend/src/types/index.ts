export type DictationStateName =
  | "loading"
  | "idle"
  | "listening"
  | "processing"
  | "success"
  | "error";

export interface Hotkey {
  modifiers: string[];
  key: string;
}

export interface Config {
  hotkey: Hotkey;
  microphoneId: string;
  microphoneName: string;
  language: string;
  startMinimized: boolean;
  launchAtStartup: boolean;
  restoreClipboard: boolean;
  showIndicator: boolean;
  inputGain: number;
}

export interface HotkeyState {
  desired: Hotkey;
  active: Hotkey;
  activeDisplay: string;
  desiredDisplay: string;
  registered: boolean;
  suspended: boolean;
  warning: string;
}

export interface StateUpdate {
  state: DictationStateName;
  message: string;
  hint: string;
  target?: string;
}

export interface Preview {
  committed: string;
  partial: string;
  text: string;
  words: number;
  chars: number;
  final: boolean;
}

export interface FinalResult {
  id: string;
  text: string;
  createdAt: string;
  durationMs: number;
  language: string;
  injected: boolean;
  copiedToClipboard: boolean;
  restoredClipboard: boolean;
  target: string;
  error: string;
}

export interface Snapshot {
  state: StateUpdate;
  transcript: Preview;
  final: FinalResult | null;
  target: string;
}

export interface Device {
  id: string;
  name: string;
  isDefault: boolean;
}

export interface ModelStatus {
  state: "missing" | "downloading" | "loading" | "ready" | "error";
  message: string;
  progress: number;
  currentFile: string;
  dir: string;
  downloadBytes: number;
  totalBytes: number;
  error: string;
}

export interface SupportedLanguage {
  code: string;
  label: string;
}

export interface HistoryEntry {
  id: string;
  text: string;
  createdAt: string;
  durationMs: number;
  language: string;
  injected: boolean;
  copiedToClipboard: boolean;
  target: string;
}

export interface ModelFile {
  name: string;
  gzName: string;
  url: string;
  label: string;
  rawSize: number;
  gzSize: number;
}

export interface Bootstrap {
  appName: string;
  version: string;
  config: Config;
  snapshot: Snapshot;
  devices: Device[];
  deviceError: string;
  model: ModelStatus;
  modelDir: string;
  hotkey: HotkeyState;
  languages: SupportedLanguage[];
  supportedKeys: string[];
  supportedModifiers: string[];
  logPath: string;
  dataDir: string;
  tinyasrVersion: number;
  history: HistoryEntry[];
  models: ModelFile[];
}

export interface Level {
  rms: number;
  peak: number;
}

export interface RuntimeStats {
  cpuPercent: number;
  memoryMB: number;
  goroutines: number;
  modelLoaded: boolean;
  activeHotkey: string;
  hotkeyRegistered: boolean;
}
