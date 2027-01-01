import { useCallback, useEffect, useRef, useState } from "react";
import { api, events, onEvent } from "@/services/bridge";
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

const INITIAL_STATE: StateUpdate = {
  state: "loading",
  message: "Menghubungkan ke TinyType...",
  hint: "Menyiapkan antarmuka",
};
const EMPTY_PREVIEW: Preview = { committed: "", partial: "", text: "", words: 0, chars: 0, final: false };
const INITIAL_HOTKEY: HotkeyState = {
  desired: { modifiers: ["CTRL"], key: "SPACE" },
  active: { modifiers: ["CTRL"], key: "SPACE" },
  activeDisplay: "",
  desiredDisplay: "Ctrl + Space",
  registered: false,
  suspended: false,
  warning: "",
};
const INITIAL_MODEL: ModelStatus = {
  state: "loading",
  message: "Menyiapkan model TinyASR...",
  progress: 0,
  currentFile: "",
  dir: "",
  downloadBytes: 0,
  totalBytes: 0,
  error: "",
};
const INITIAL_STATS: RuntimeStats = {
  cpuPercent: 0,
  memoryMB: 0,
  goroutines: 0,
  modelLoaded: false,
  activeHotkey: "",
  hotkeyRegistered: false,
};

export interface TinyTypeController {
  bootstrap: Bootstrap | null;
  backendError: string;
  config: Config | null;
  state: StateUpdate;
  preview: Preview;
  final: FinalResult | null;
  model: ModelStatus;
  hotkey: HotkeyState;
  devices: Device[];
  deviceError: string;
  history: HistoryEntry[];
  level: Level;
  stats: RuntimeStats;
  dictationActive: boolean;
  toggleDictation: () => Promise<void>;
  saveConfig: (cfg: Config) => Promise<Config>;
  applyHotkey: (hk: Config["hotkey"]) => Promise<void>;
  suspendHotkey: () => Promise<void>;
  resumeHotkey: () => Promise<void>;
  refreshDevices: () => Promise<void>;
  refreshHistory: () => Promise<void>;
  clearHistory: () => Promise<void>;
  copyText: (text: string) => Promise<void>;
  retryModel: () => Promise<void>;
  openModelsFolder: () => Promise<void>;
  openLogFolder: () => Promise<void>;
  hideToTray: () => Promise<void>;
  quitApp: () => Promise<void>;
}

export function useTinyType(): TinyTypeController {
  const [bootstrap, setBootstrap] = useState<Bootstrap | null>(null);
  const [backendError, setBackendError] = useState("");
  const [config, setConfig] = useState<Config | null>(null);
  const [state, setState] = useState<StateUpdate>(INITIAL_STATE);
  const [preview, setPreview] = useState<Preview>(EMPTY_PREVIEW);
  const [final, setFinal] = useState<FinalResult | null>(null);
  const [model, setModel] = useState<ModelStatus>(INITIAL_MODEL);
  const [hotkey, setHotkey] = useState<HotkeyState>(INITIAL_HOTKEY);
  const [devices, setDevices] = useState<Device[]>([]);
  const [deviceError, setDeviceError] = useState("");
  const [history, setHistory] = useState<HistoryEntry[]>([]);
  const [level, setLevel] = useState<Level>({ rms: 0, peak: 0 });
  const [stats, setStats] = useState<RuntimeStats>(INITIAL_STATS);

  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const refreshHistory = useCallback(async () => {
    try {
      const entries = await api.getHistory();
      if (mounted.current) setHistory(entries);
    } catch {
      // History is non-critical; keep the existing list.
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    const offs: Array<() => void> = [];

    offs.push(
      onEvent<StateUpdate>(events.state, (next) => {
        if (cancelled) return;
        setState(next);
        if (next.state !== "listening") {
          setLevel({ rms: 0, peak: 0 });
        }
      }),
    );
    offs.push(
      onEvent<Preview>(events.preview, (next) => {
        if (!cancelled) setPreview(next);
      }),
    );
    offs.push(
      onEvent<FinalResult>(events.final, (next) => {
        if (!cancelled) setFinal(next);
      }),
    );
    offs.push(
      onEvent<Level>(events.level, (next) => {
        if (!cancelled) setLevel(next);
      }),
    );
    offs.push(
      onEvent<ModelStatus>(events.model, (next) => {
        if (!cancelled) setModel(next);
      }),
    );
    offs.push(
      onEvent<HotkeyState>(events.hotkey, (next) => {
        if (!cancelled) setHotkey(next);
      }),
    );
    offs.push(
      onEvent<null>(events.history, () => {
        if (!cancelled) void refreshHistory();
      }),
    );

    (async () => {
      try {
        const b = await api.getBootstrapState();
        if (cancelled) return;
        setBootstrap(b);
        setConfig(b.config);
        setState(b.snapshot.state);
        setPreview(b.snapshot.transcript);
        setFinal(b.snapshot.final);
        setModel(b.model);
        setHotkey(b.hotkey);
        setDevices(b.devices);
        setDeviceError(b.deviceError);
        setHistory(b.history);
      } catch (err) {
        if (!cancelled) setBackendError(err instanceof Error ? err.message : String(err));
      }
    })();

    const statsTimer = window.setInterval(() => {
      api
        .getRuntimeStats()
        .then((s) => {
          if (!cancelled) setStats(s);
        })
        .catch(() => {
          // Backend not ready; the next tick retries.
        });
    }, 1500);
    api
      .getRuntimeStats()
      .then((s) => {
        if (!cancelled) setStats(s);
      })
      .catch(() => {});

    return () => {
      cancelled = true;
      offs.forEach((off) => off());
      window.clearInterval(statsTimer);
    };
  }, [refreshHistory]);

  const toggleDictation = useCallback(async () => {
    try {
      if (state.state === "listening") {
        await api.stopDictation();
      } else {
        await api.toggleDictation();
      }
    } catch (err) {
      setState({
        state: "error",
        message: "Gagal memulai dikte",
        hint: err instanceof Error ? err.message : String(err),
      });
    }
  }, [state.state]);

  const saveConfig = useCallback(async (cfg: Config): Promise<Config> => {
    const saved = await api.saveConfig(cfg);
    if (mounted.current) setConfig(saved);
    return saved;
  }, []);

  const applyHotkey = useCallback(
    async (hk: Config["hotkey"]) => {
      if (!config) throw new Error("Konfigurasi belum dimuat.");
      const saved = await api.saveConfig({ ...config, hotkey: hk });
      if (mounted.current) setConfig(saved);
      try {
        const hs = await api.getHotkeyState();
        if (mounted.current) setHotkey(hs);
      } catch {
        // The hotkey:state event will update this as well.
      }
    },
    [config],
  );

  const suspendHotkey = useCallback(async () => {
    await api.suspendHotkey();
  }, []);

  const resumeHotkey = useCallback(async () => {
    await api.resumeHotkey();
    try {
      const hs = await api.getHotkeyState();
      if (mounted.current) setHotkey(hs);
    } catch {
      // ignore
    }
  }, []);

  const refreshDevices = useCallback(async () => {
    try {
      const list = await api.getDevices();
      if (!mounted.current) return;
      setDevices(list);
      setDeviceError("");
    } catch (err) {
      if (mounted.current) setDeviceError(err instanceof Error ? err.message : String(err));
    }
  }, []);

  const clearHistory = useCallback(async () => {
    await api.clearHistory();
    if (mounted.current) setHistory([]);
  }, []);

  const copyText = useCallback(async (text: string) => {
    await api.copyText(text);
  }, []);

  const retryModel = useCallback(async () => {
    await api.retryLoadModel();
  }, []);

  const openModelsFolder = useCallback(async () => {
    await api.openModelsFolder();
  }, []);
  const openLogFolder = useCallback(async () => {
    await api.openLogFolder();
  }, []);
  const hideToTray = useCallback(async () => {
    await api.hideToTray();
  }, []);
  const quitApp = useCallback(async () => {
    await api.quitApp();
  }, []);

  return {
    bootstrap,
    backendError,
    config,
    state,
    preview,
    final,
    model,
    hotkey,
    devices,
    deviceError,
    history,
    level,
    stats,
    dictationActive: state.state === "listening" || state.state === "processing",
    toggleDictation,
    saveConfig,
    applyHotkey,
    suspendHotkey,
    resumeHotkey,
    refreshDevices,
    refreshHistory,
    clearHistory,
    copyText,
    retryModel,
    openModelsFolder,
    openLogFolder,
    hideToTray,
    quitApp,
  };
}
