import { Cpu, HardDrive, Keyboard, Mic, Radio } from "lucide-react";
import { Keycaps } from "@/components/ui/keycap";
import { cn, formatBytes } from "@/lib/utils";
import type { ModelStatus, RuntimeStats } from "@/types";

interface StatusBarProps {
  micName: string;
  model: ModelStatus;
  hotkeyDisplayParts: string[];
  hotkeyRegistered: boolean;
  stats: RuntimeStats;
}

export function StatusBar({ micName, model, hotkeyDisplayParts, hotkeyRegistered, stats }: StatusBarProps) {
  const modelReady = model.state === "ready";
  return (
    <footer className="flex h-10 shrink-0 items-center justify-between gap-4 border-t border-white/[0.06] bg-ink-950/95 px-6 font-mono text-[10.5px] text-zinc-500">
      <div className="flex min-w-0 items-center gap-4">
        <span className="flex min-w-0 items-center gap-1.5" title="Mikrofon terpilih">
          <Mic className="h-3 w-3 shrink-0 text-zinc-500" />
          <span className="truncate text-zinc-400">{micName || "Mikrofon default sistem"}</span>
        </span>
        <span className="h-3 w-px bg-white/10" aria-hidden="true" />
        <span className="flex shrink-0 items-center gap-1.5" title={model.message}>
          <span
            className={cn(
              "h-1.5 w-1.5 rounded-full",
              modelReady ? "bg-signal" : model.state === "error" ? "bg-coral" : "animate-pulse bg-amber",
            )}
            aria-hidden="true"
          />
          <span className={cn(modelReady ? "text-zinc-400" : model.state === "error" ? "text-coral" : "text-amber")}>
            {modelReady ? "Model TinyASR siap" : model.state === "error" ? "Model belum siap" : "Menyiapkan model"}
            {modelReady && model.totalBytes > 0 ? ` · ${formatBytes(model.totalBytes)}` : ""}
          </span>
        </span>
      </div>

      <div className="flex shrink-0 items-center gap-4">
        <span className="flex items-center gap-1.5" title="Shortcut global">
          <Keyboard className="h-3 w-3" />
          {hotkeyRegistered ? (
            <Keycaps parts={hotkeyDisplayParts} size="sm" />
          ) : (
            <span className="text-amber">Shortcut tidak aktif</span>
          )}
        </span>
        <span className="h-3 w-px bg-white/10" aria-hidden="true" />
        <span className="flex items-center gap-1.5 tabular-nums" title="Penggunaan CPU proses TinyType (diukur dari GetSystemTimes)">
          <Cpu className="h-3 w-3" />
          {stats.cpuPercent > 0 ? `${stats.cpuPercent.toFixed(0)}%` : "CPU —"}
        </span>
        <span className="flex items-center gap-1.5 tabular-nums" title="Working set proses TinyType">
          <HardDrive className="h-3 w-3" />
          {stats.memoryMB > 0 ? `${stats.memoryMB.toFixed(0)} MB` : "—"}
        </span>
        <span className="flex items-center gap-1.5 text-signal/80" title="Semua pemrosesan terjadi di perangkat ini">
          <Radio className="h-3 w-3" />
          Lokal
        </span>
      </div>
    </footer>
  );
}
