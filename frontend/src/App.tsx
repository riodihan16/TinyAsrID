import { useCallback, useEffect, useState } from "react";
import { AlertTriangle, LoaderCircle } from "lucide-react";
import { Header } from "@/components/Header";
import { HistoryPanel } from "@/components/HistoryPanel";
import { Logo } from "@/components/Logo";
import { MicHero } from "@/components/MicHero";
import { ModelBanner } from "@/components/ModelBanner";
import { StatusBar } from "@/components/StatusBar";
import { TranscriptPanel } from "@/components/TranscriptPanel";
import { useTinyType } from "@/hooks/useTinyType";
import { hotkeyParts } from "@/lib/keys";
import { languageLabel, levelFromRms } from "@/lib/utils";
import { SettingsPage } from "@/pages/SettingsPage";
import type { HistoryEntry } from "@/types";

type View = "main" | "settings";

interface Notice {
  tone: "error" | "ok";
  text: string;
}

function Splash({ error }: { error?: string }) {
  return (
    <div className="flex h-screen w-screen flex-col items-center justify-center gap-5 bg-ink-950 text-zinc-300">
      <Logo size="md" className="h-14 w-14 rounded-2xl" />
      {error ? (
        <div className="max-w-md text-center">
          <div className="mx-auto mb-3 flex h-10 w-10 items-center justify-center rounded-full bg-coral/10 text-coral">
            <AlertTriangle className="h-5 w-5" />
          </div>
          <h1 className="text-lg font-bold text-zinc-100">TinyType tidak dapat terhubung ke backend</h1>
          <p className="mt-2 text-sm leading-relaxed text-zinc-400">{error}</p>
          <p className="mt-2 text-xs text-zinc-600">Jalankan aplikasi melalui TinyType.exe, bukan langsung dari browser.</p>
        </div>
      ) : (
        <>
          <div className="flex items-center gap-2.5 text-sm font-medium text-zinc-400">
            <LoaderCircle className="h-4 w-4 animate-spin text-signal" />
            Menyiapkan TinyType…
          </div>
          <p className="text-xs text-zinc-600">Memuat konfigurasi, perangkat audio, dan status model lokal.</p>
        </>
      )}
    </div>
  );
}

export default function App() {
  const t = useTinyType();
  const [view, setView] = useState<View>("main");
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [clearing, setClearing] = useState(false);
  const [retrying, setRetrying] = useState(false);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), 4200);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const showError = useCallback((err: unknown) => {
    setNotice({ tone: "error", text: err instanceof Error ? err.message : String(err) });
  }, []);

  const copyWithFeedback = useCallback(
    async (text: string, key: string) => {
      try {
        await t.copyText(text);
        setCopiedKey(key);
        window.setTimeout(() => setCopiedKey((k) => (k === key ? null : k)), 1800);
      } catch (err) {
        showError(err);
      }
    },
    [t, showError],
  );

  const handleClearHistory = useCallback(async () => {
    if (!window.confirm("Hapus semua riwayat transkripsi? Tindakan ini tidak dapat dibatalkan.")) return;
    setClearing(true);
    try {
      await t.clearHistory();
    } catch (err) {
      showError(err);
    } finally {
      setClearing(false);
    }
  }, [t, showError]);

  const handleRetryModel = useCallback(async () => {
    setRetrying(true);
    try {
      await t.retryModel();
    } catch (err) {
      showError(err);
    } finally {
      window.setTimeout(() => setRetrying(false), 600);
    }
  }, [t, showError]);

  if (t.backendError) return <Splash error={t.backendError} />;
  if (!t.bootstrap || !t.config) return <Splash />;

  const cfg = t.config;
  const activeParts =
    t.hotkey.registered && t.hotkey.active.key ? hotkeyParts(t.hotkey.active) : hotkeyParts(t.hotkey.desired);
  const shortcutName = t.hotkey.registered && t.hotkey.activeDisplay ? t.hotkey.activeDisplay : t.hotkey.desiredDisplay;

  let heroHint = t.state.hint;
  if (t.state.state === "idle") {
    heroHint = t.hotkey.registered
      ? `Tekan ${shortcutName} untuk mulai`
      : "Shortcut global tidak aktif — gunakan tombol mikrofon atau menu tray";
  } else if (t.state.state === "listening") {
    heroHint = t.hotkey.registered ? `Tekan ${shortcutName} untuk selesai` : "Klik tombol berhenti untuk menyelesaikan";
  }

  const micName =
    cfg.microphoneId === ""
      ? "Mikrofon default sistem"
      : cfg.microphoneName || t.devices.find((d) => d.id === cfg.microphoneId)?.name || "Mikrofon terpilih";

  const inSettings = view === "settings";

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-ink-950 text-zinc-100">
      <Header
        version={t.bootstrap.version}
        model={t.model}
        settingsOpen={inSettings}
        onToggleSettings={() => setView((v) => (v === "settings" ? "main" : "settings"))}
        onHideToTray={() => void t.hideToTray().catch(showError)}
      />

      <main className="min-h-0 flex-1 overflow-y-auto">
        {inSettings ? (
          <SettingsPage
            config={cfg}
            devices={t.devices}
            deviceError={t.deviceError}
            languages={t.bootstrap.languages}
            hotkeyState={t.hotkey}
            model={t.model}
            modelDir={t.bootstrap.modelDir}
            logPath={t.bootstrap.logPath}
            dataDir={t.bootstrap.dataDir}
            version={t.bootstrap.version}
            tinyasrVersion={t.bootstrap.tinyasrVersion}
            dictationActive={t.dictationActive}
            onSaveConfig={async (next) => {
              await t.saveConfig(next);
            }}
            onApplyHotkey={async (hk) => {
              await t.applyHotkey(hk);
            }}
            onSuspendHotkey={t.suspendHotkey}
            onResumeHotkey={t.resumeHotkey}
            onRefreshDevices={t.refreshDevices}
            onOpenModelsFolder={async () => {
              try {
                await t.openModelsFolder();
              } catch (err) {
                showError(err);
              }
            }}
            onOpenLogFolder={async () => {
              try {
                await t.openLogFolder();
              } catch (err) {
                showError(err);
              }
            }}
            onBack={() => setView("main")}
          />
        ) : (
          <div className="mx-auto w-full max-w-[1040px] space-y-4 px-6 pb-7 pt-6 animate-fade-up">
            <MicHero
              state={t.state.state}
              message={t.state.message}
              hint={heroHint}
              hotkeyParts={activeParts}
              hotkeyRegistered={t.hotkey.registered}
              languageLabel={languageLabel(cfg.language)}
              level={levelFromRms(t.level.rms)}
              rms={t.level.rms}
              target={t.state.target ?? ""}
              onToggle={() => void t.toggleDictation()}
            />

            <ModelBanner
              model={t.model}
              onRetry={handleRetryModel}
              onOpenFolder={() =>
                void t.openModelsFolder().catch((err) => showError(err))
              }
              retrying={retrying}
            />

            <TranscriptPanel
              preview={t.preview}
              state={t.state.state}
              final={t.final}
              onCopy={() => void copyWithFeedback(t.preview.text, "preview")}
              copied={copiedKey === "preview"}
            />

            <HistoryPanel
              entries={t.history}
              copiedId={copiedKey}
              onCopy={(entry: HistoryEntry) => void copyWithFeedback(entry.text, entry.id)}
              onClear={() => void handleClearHistory()}
              busy={clearing}
            />
          </div>
        )}
      </main>

      <StatusBar
        micName={micName}
        model={t.model}
        hotkeyDisplayParts={activeParts}
        hotkeyRegistered={t.hotkey.registered}
        stats={t.stats}
      />

      {notice && (
        <div
          role={notice.tone === "error" ? "alert" : "status"}
          className={`fixed bottom-14 right-6 z-50 max-w-md animate-fade-up rounded-xl border px-4 py-3 text-[12.5px] font-medium shadow-panel ${
            notice.tone === "error"
              ? "border-coral/30 bg-[#1d1113] text-coral"
              : "border-signal/30 bg-[#111a0b] text-signal"
          }`}
        >
          {notice.text}
        </div>
      )}
    </div>
  );
}
