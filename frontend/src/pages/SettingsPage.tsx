import { useEffect, useMemo, useState, type ReactNode } from "react";
import {
  Activity,
  ArrowLeft,
  Check,
  CircleAlert,
  ClipboardCheck,
  FileText,
  FolderOpen,
  Languages,
  Mic,
  RefreshCw,
  Rocket,
  Save,
  ShieldCheck,
  SlidersHorizontal,
  Volume2,
} from "lucide-react";
import { ShortcutRecorder } from "@/components/ShortcutRecorder";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Switch } from "@/components/ui/switch";
import { DEFAULT_HOTKEY } from "@/lib/keys";
import { cn, formatBytes } from "@/lib/utils";
import type { Config, Device, Hotkey, HotkeyState, ModelStatus, SupportedLanguage } from "@/types";

interface SettingsPageProps {
  config: Config;
  devices: Device[];
  deviceError: string;
  languages: SupportedLanguage[];
  hotkeyState: HotkeyState;
  model: ModelStatus;
  modelDir: string;
  logPath: string;
  dataDir: string;
  version: string;
  tinyasrVersion: number;
  dictationActive: boolean;
  onSaveConfig: (cfg: Config) => Promise<void>;
  onApplyHotkey: (hk: Hotkey) => Promise<void>;
  onSuspendHotkey: () => Promise<void>;
  onResumeHotkey: () => Promise<void>;
  onRefreshDevices: () => Promise<void>;
  onOpenModelsFolder: () => Promise<void>;
  onOpenLogFolder: () => Promise<void>;
  onBack: () => void;
}

function SwitchRow({
  title,
  description,
  checked,
  onCheckedChange,
  icon,
  disabled,
}: {
  title: string;
  description: string;
  checked: boolean;
  onCheckedChange: (v: boolean) => void;
  icon: ReactNode;
  disabled?: boolean;
}) {
  return (
    <label
      className={cn(
        "flex cursor-pointer items-start justify-between gap-5 rounded-2xl border border-white/[0.05] bg-ink-900/60 px-4 py-3.5 transition-colors hover:border-white/[0.09]",
        disabled && "cursor-not-allowed opacity-50",
      )}
    >
      <span className="flex min-w-0 items-start gap-3">
        <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-white/[0.04] text-zinc-400">
          {icon}
        </span>
        <span className="min-w-0">
          <span className="block text-[13.5px] font-bold text-zinc-100">{title}</span>
          <span className="mt-0.5 block text-[12px] leading-relaxed text-zinc-500">{description}</span>
        </span>
      </span>
      <Switch checked={checked} onCheckedChange={onCheckedChange} disabled={disabled} aria-label={title} />
    </label>
  );
}

function SectionHeading({
  icon,
  title,
  description,
}: {
  icon: ReactNode;
  title: string;
  description: string;
}) {
  return (
    <div className="flex items-start gap-3">
      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-white/[0.06] bg-white/[0.03] text-signal">
        {icon}
      </span>
      <div>
        <h2 className="text-[15px] font-extrabold tracking-tight text-zinc-50">{title}</h2>
        <p className="mt-1 text-[12.5px] leading-relaxed text-zinc-400">{description}</p>
      </div>
    </div>
  );
}

export function SettingsPage({
  config,
  devices,
  deviceError,
  languages,
  hotkeyState,
  model,
  modelDir,
  logPath,
  dataDir,
  version,
  tinyasrVersion,
  dictationActive,
  onSaveConfig,
  onApplyHotkey,
  onSuspendHotkey,
  onResumeHotkey,
  onRefreshDevices,
  onOpenModelsFolder,
  onOpenLogFolder,
  onBack,
}: SettingsPageProps) {
  const [draft, setDraft] = useState<Config>(config);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [saveOk, setSaveOk] = useState("");
  const [refreshing, setRefreshing] = useState(false);

  // Hotkey changes are persisted immediately through ShortcutRecorder; keep
  // the draft's hotkey in sync without touching other unsaved controls.
  useEffect(() => {
    setDraft((d) => ({ ...d, hotkey: config.hotkey }));
  }, [config.hotkey]);

  const dirty = useMemo(() => {
    return (
      draft.microphoneId !== config.microphoneId ||
      draft.language !== config.language ||
      draft.startMinimized !== config.startMinimized ||
      draft.launchAtStartup !== config.launchAtStartup ||
      draft.restoreClipboard !== config.restoreClipboard ||
      draft.showIndicator !== config.showIndicator ||
      Math.abs(draft.inputGain - config.inputGain) > 0.0001
    );
  }, [draft, config]);

  const selectedMicKnown = draft.microphoneId === "" || devices.some((d) => d.id === draft.microphoneId);

  const save = async () => {
    setSaving(true);
    setSaveError("");
    setSaveOk("");
    try {
      await onSaveConfig({ ...draft, microphoneName: devices.find((d) => d.id === draft.microphoneId)?.name ?? draft.microphoneName });
      setSaveOk("Pengaturan berhasil disimpan.");
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const refreshDevices = async () => {
    setRefreshing(true);
    try {
      await onRefreshDevices();
    } finally {
      setRefreshing(false);
    }
  };

  const set = <K extends keyof Config>(key: K, value: Config[K]) => {
    setDraft((d) => ({ ...d, [key]: value }));
    setSaveOk("");
  };

  return (
    <div className="mx-auto w-full max-w-[960px] px-6 pb-10 pt-5 animate-fade-up">
      <div className="mb-5 flex items-center justify-between gap-4">
        <div>
          <button
            type="button"
            onClick={onBack}
            className="mb-2 inline-flex items-center gap-1.5 text-[12px] font-semibold text-zinc-500 transition-colors hover:text-zinc-200"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            Kembali ke dikte
          </button>
          <h1 className="text-[24px] font-extrabold tracking-[-0.025em] text-zinc-50">Pengaturan</h1>
          <p className="mt-1 text-[13px] text-zinc-500">
            Semua pengaturan disimpan lokal di perangkat ini. Tidak ada data yang dikirim ke server.
          </p>
        </div>
      </div>

      <div className="space-y-4">
        <ShortcutRecorder
          saved={config.hotkey}
          active={hotkeyState.active}
          activeDisplay={hotkeyState.activeDisplay}
          registered={hotkeyState.registered}
          suspended={hotkeyState.suspended}
          warning={hotkeyState.warning}
          onSave={onApplyHotkey}
          onRestoreDefault={() => onApplyHotkey(DEFAULT_HOTKEY)}
          onSuspend={onSuspendHotkey}
          onResume={onResumeHotkey}
        />

        <Card className="overflow-hidden">
          <div className="px-5 pt-5">
            <SectionHeading
              icon={<Mic className="h-4 w-4" />}
              title="Mikrofon & Level Masukan"
              description="Pilih perangkat masukan dan atur penguatan suara. Audio selalu dikonversi menjadi mono 16 kHz float32 sebelum dikirim ke TinyASR."
            />
          </div>
          <div className="space-y-4 px-5 pb-5 pt-4">
            <div className="flex flex-wrap items-end gap-3">
              <div className="min-w-0 flex-1 space-y-2">
                <label htmlFor="mic-select" className="block text-[11px] font-bold uppercase tracking-[0.16em] text-zinc-500">
                  Perangkat masukan
                </label>
                <select
                  id="mic-select"
                  value={draft.microphoneId}
                  onChange={(e) => {
                    const id = e.target.value;
                    const dev = devices.find((d) => d.id === id);
                    setDraft((d) => ({ ...d, microphoneId: id, microphoneName: dev?.name ?? "" }));
                    setSaveOk("");
                  }}
                  className="h-10 w-full appearance-none rounded-xl border border-white/[0.09] bg-ink-900 px-3.5 text-[13px] font-medium text-zinc-100 outline-none transition-colors focus:border-signal/50 focus:ring-2 focus:ring-signal/20"
                >
                  <option value="">Default sistem (mengikuti Windows)</option>
                  {!selectedMicKnown && (
                    <option value={draft.microphoneId}>{draft.microphoneName || draft.microphoneId} (tidak terhubung)</option>
                  )}
                  {devices.map((dev) => (
                    <option key={dev.id} value={dev.id}>
                      {dev.name}
                      {dev.isDefault ? " — default Windows" : ""}
                    </option>
                  ))}
                </select>
              </div>
              <Button variant="secondary" size="default" onClick={refreshDevices} disabled={refreshing}>
                <RefreshCw className={cn("h-3.5 w-3.5", refreshing && "animate-spin")} />
                Segarkan daftar
              </Button>
            </div>
            {deviceError ? (
              <p className="flex items-start gap-2 text-[12px] leading-relaxed text-coral">
                <CircleAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                {deviceError}
              </p>
            ) : (
              <p className="text-[12px] text-zinc-500">
                {devices.length > 0
                  ? `${devices.length} perangkat masukan terdeteksi. Pilihan mikrofon dipakai saat dikte berikutnya dimulai.`
                  : "Tidak ada perangkat masukan yang terdeteksi. Mikrofon default Windows akan dicoba saat dikte dimulai."}
              </p>
            )}

            <div className="rounded-2xl border border-white/[0.05] bg-ink-900/60 px-4 py-4">
              <div className="flex items-center justify-between gap-4">
                <label htmlFor="gain-range" className="flex items-center gap-2 text-[13.5px] font-bold text-zinc-100">
                  <Volume2 className="h-4 w-4 text-zinc-400" />
                  Gain masukan mikrofon
                </label>
                <span className="rounded-lg border border-signal/20 bg-signal/[0.07] px-2.5 py-1 font-mono text-[12px] font-semibold tabular-nums text-signal">
                  {draft.inputGain.toFixed(2)}×
                </span>
              </div>
              <input
                id="gain-range"
                type="range"
                min={0.25}
                max={3}
                step={0.05}
                value={draft.inputGain}
                onChange={(e) => set("inputGain", Number(e.target.value))}
                className="tinytype-range mt-4 w-full"
                aria-valuetext={`${draft.inputGain.toFixed(2)} kali`}
              />
              <div className="mt-2 flex items-center justify-between font-mono text-[10.5px] text-zinc-600">
                <span>0,25×</span>
                <button
                  type="button"
                  onClick={() => set("inputGain", 1)}
                  className="rounded px-1.5 py-0.5 text-zinc-400 transition-colors hover:bg-white/[0.05] hover:text-zinc-100"
                >
                  Reset 1,00×
                </button>
                <span>3,00×</span>
              </div>
              <p className="mt-2.5 text-[12px] leading-relaxed text-zinc-500">
                Nilai 1,00× tidak mengubah volume. Sampel dikalikan gain lalu dibatasi ke rentang [-1, 1] sebelum dikirim
                ke TinyASR. Gain diterapkan saat dikte berikutnya dimulai.
              </p>
            </div>
          </div>
        </Card>

        <Card className="overflow-hidden">
          <div className="px-5 pt-5">
            <SectionHeading
              icon={<Languages className="h-4 w-4" />}
              title="Bahasa Pengenalan"
              description="TinyASR selalu mengenali satu bahasa per dikte. Model id-ms.tzf berisi Bahasa Indonesia dan Bahasa Melayu."
            />
          </div>
          <div className="grid grid-cols-2 gap-3 px-5 pb-5 pt-4">
            {languages.map((lang) => {
              const selected = draft.language === lang.code;
              return (
                <button
                  key={lang.code}
                  type="button"
                  onClick={() => set("language", lang.code)}
                  aria-pressed={selected}
                  className={cn(
                    "flex items-center justify-between gap-3 rounded-2xl border px-4 py-3.5 text-left transition-all duration-200",
                    selected
                      ? "border-signal/45 bg-signal/[0.07] shadow-[0_0_35px_-22px_rgba(200,247,81,0.9)]"
                      : "border-white/[0.06] bg-ink-900/60 hover:border-white/[0.12] hover:bg-ink-800",
                  )}
                >
                  <span>
                    <span className={cn("block text-[13.5px] font-bold", selected ? "text-zinc-50" : "text-zinc-300")}>
                      {lang.label}
                    </span>
                    <span className="mt-0.5 block font-mono text-[10.5px] uppercase tracking-wider text-zinc-500">
                      {lang.code}
                    </span>
                  </span>
                  <span
                    className={cn(
                      "flex h-5 w-5 items-center justify-center rounded-full border transition-colors",
                      selected ? "border-signal bg-signal text-ink-950" : "border-white/10 text-transparent",
                    )}
                  >
                    <Check className="h-3 w-3" strokeWidth={3} />
                  </span>
                </button>
              );
            })}
          </div>
        </Card>

        <Card className="overflow-hidden">
          <div className="px-5 pt-5">
            <SectionHeading
              icon={<SlidersHorizontal className="h-4 w-4" />}
              title="Perilaku Aplikasi"
              description="Pengaturan jendela, startup, dan clipboard."
            />
          </div>
          <div className="space-y-2.5 px-5 pb-5 pt-4">
            <SwitchRow
              icon={<Rocket className="h-4 w-4" />}
              title="Mulai diminimalkan ke tray"
              description="Saat TinyType dibuka, jendela utama disembunyikan dan ikon tray tetap aktif. Shortcut global langsung berfungsi."
              checked={draft.startMinimized}
              onCheckedChange={(v) => set("startMinimized", v)}
            />
            <SwitchRow
              icon={<ShieldCheck className="h-4 w-4" />}
              title="Jalankan otomatis saat Windows menyala"
              description="Menambahkan TinyType ke startup pengguna Windows (HKCU\Software\Microsoft\Windows\CurrentVersion\Run). Tidak memerlukan hak administrator."
              checked={draft.launchAtStartup}
              onCheckedChange={(v) => set("launchAtStartup", v)}
            />
            <SwitchRow
              icon={<ClipboardCheck className="h-4 w-4" />}
              title="Pulihkan clipboard setelah menempel"
              description="Isi clipboard teks sebelumnya dikembalikan sekitar 220 ms setelah Ctrl+V dikirim, hanya jika clipboard tidak diubah aplikasi lain. Format non-teks tidak dapat dipulihkan."
              checked={draft.restoreClipboard}
              onCheckedChange={(v) => set("restoreClipboard", v)}
            />
            <SwitchRow
              icon={<Activity className="h-4 w-4" />}
              title="Tampilkan indikator mengambang saat aktif"
              description="Saat shortcut global ditekan, pil kecil selalu di atas jendela lain menampilkan status mendengarkan, memproses, selesai, atau gagal. Indikator tidak mengambil fokus dan tidak menghalangi klik. Jika dimatikan, ikon dan tooltip tray tetap mengikuti status."
              checked={draft.showIndicator}
              onCheckedChange={(v) => set("showIndicator", v)}
            />
          </div>
        </Card>

        <Card className="overflow-hidden">
          <div className="px-5 pt-5">
            <SectionHeading
              icon={<FileText className="h-4 w-4" />}
              title="Informasi & Lokasi File"
              description="TinyType tidak mengirim telemetri. Log tidak pernah berisi audio mentah atau isi transkrip."
            />
          </div>
          <div className="space-y-3 px-5 pb-5 pt-4">
            <dl className="grid grid-cols-[132px_1fr] gap-x-4 gap-y-2.5 text-[12px]">
              <dt className="text-zinc-500">Versi TinyType</dt>
              <dd className="font-mono text-zinc-300">{version}</dd>
              <dt className="text-zinc-500">API TinyASR</dt>
              <dd className="font-mono text-zinc-300">versi {tinyasrVersion} (native C API, Rust static library)</dd>
              <dt className="text-zinc-500">Status model</dt>
              <dd className="flex flex-wrap items-center gap-2 text-zinc-300">
                <span className={cn("font-semibold", model.state === "ready" ? "text-signal" : model.state === "error" ? "text-coral" : "text-amber")}>
                  {model.message}
                </span>
                {model.totalBytes > 0 && (
                  <span className="font-mono text-[11px] text-zinc-500">({formatBytes(model.totalBytes)} terunduh)</span>
                )}
              </dd>
              <dt className="text-zinc-500">Folder model</dt>
              <dd className="min-w-0 break-all font-mono text-[11px] text-zinc-400">{modelDir || model.dir || "—"}</dd>
              <dt className="text-zinc-500">Folder data</dt>
              <dd className="min-w-0 break-all font-mono text-[11px] text-zinc-400">{dataDir || "—"}</dd>
              <dt className="text-zinc-500">File log</dt>
              <dd className="min-w-0 break-all font-mono text-[11px] text-zinc-400">{logPath || "—"}</dd>
            </dl>
            <div className="flex flex-wrap gap-2 pt-1">
              <Button variant="secondary" size="sm" onClick={() => void onOpenModelsFolder()}>
                <FolderOpen className="h-3.5 w-3.5" />
                Buka folder model
              </Button>
              <Button variant="secondary" size="sm" onClick={() => void onOpenLogFolder()}>
                <FolderOpen className="h-3.5 w-3.5" />
                Buka folder log
              </Button>
            </div>
          </div>
        </Card>
      </div>

      <div className="sticky bottom-0 z-10 -mx-6 mt-5 border-t border-white/[0.07] bg-ink-950/95 px-6 py-4 backdrop-blur-xl">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0 text-[12.5px]">
            {saveError ? (
              <p role="alert" className="flex items-start gap-2 text-coral">
                <CircleAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                <span className="min-w-0 break-words">{saveError}</span>
              </p>
            ) : saveOk ? (
              <p className="flex items-center gap-2 text-signal">
                <Check className="h-3.5 w-3.5" />
                {saveOk}
              </p>
            ) : dictationActive ? (
              <p className="text-amber">Hentikan dikte terlebih dahulu untuk mengubah pengaturan.</p>
            ) : dirty ? (
              <p className="text-amber">Ada perubahan yang belum disimpan.</p>
            ) : (
              <p className="text-zinc-600">Perubahan shortcut langsung diterapkan saat disimpan dari panel Shortcut Global.</p>
            )}
          </div>
          <div className="flex items-center gap-2">
            <Button variant="ghost" onClick={onBack} disabled={saving}>
              Kembali
            </Button>
            <Button onClick={save} disabled={!dirty || saving || dictationActive}>
              <Save className="h-4 w-4" />
              {saving ? "Menyimpan…" : "Simpan Perubahan"}
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}
