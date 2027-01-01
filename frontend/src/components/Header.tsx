import { Minus, Settings2, X } from "lucide-react";
import { Logo } from "@/components/Logo";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import type { ModelStatus } from "@/types";

interface HeaderProps {
  version: string;
  model: ModelStatus;
  settingsOpen: boolean;
  onToggleSettings: () => void;
  onHideToTray: () => void;
}

function OfflineBadge({ model }: { model: ModelStatus }) {
  const ready = model.state === "ready";
  const failed = model.state === "error";
  return (
    <div
      className={cn(
        "inline-flex items-center gap-2 rounded-full border px-3 py-1.5 text-[11px] font-semibold tracking-wide",
        failed
          ? "border-coral/25 bg-coral/10 text-coral"
          : ready
            ? "border-signal/20 bg-signal/[0.07] text-signal"
            : "border-amber/20 bg-amber/[0.07] text-amber",
      )}
      title={model.message}
    >
      <span className="relative flex h-1.5 w-1.5" aria-hidden="true">
        {!ready && !failed && (
          <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-amber opacity-70" />
        )}
        <span
          className={cn(
            "relative inline-flex h-1.5 w-1.5 rounded-full",
            failed ? "bg-coral" : ready ? "bg-signal" : "bg-amber",
          )}
        />
      </span>
      {failed ? "Model belum siap" : ready ? "100% offline · TinyASR" : "Menyiapkan model…"}
    </div>
  );
}

export function Header({ version, model, settingsOpen, onToggleSettings, onHideToTray }: HeaderProps) {
  return (
    <header className="flex h-16 shrink-0 items-center justify-between border-b border-white/[0.06] bg-ink-950/90 px-6 backdrop-blur-xl">
      <div className="flex items-center gap-3">
        <Logo />
        <div className="leading-tight">
          <div className="flex items-baseline gap-2">
            <span className="text-[17px] font-extrabold tracking-[-0.02em] text-zinc-50">TinyType</span>
            <span className="font-mono text-[10px] font-medium text-zinc-500">v{version}</span>
          </div>
          <div className="text-[11px] font-medium text-zinc-500">Voice Keyboard untuk Windows</div>
        </div>
      </div>

      <div className="flex items-center gap-3">
        <OfflineBadge model={model} />
        {!settingsOpen && (
          <Button variant="ghost" size="icon" onClick={onHideToTray} aria-label="Sembunyikan ke tray" title="Sembunyikan ke tray">
            <Minus className="h-4 w-4" />
          </Button>
        )}
        <Button
          variant={settingsOpen ? "secondary" : "ghost"}
          size="icon"
          onClick={onToggleSettings}
          aria-label={settingsOpen ? "Tutup pengaturan" : "Buka pengaturan"}
          title={settingsOpen ? "Tutup pengaturan" : "Pengaturan"}
        >
          {settingsOpen ? <X className="h-4 w-4" /> : <Settings2 className="h-4 w-4" />}
        </Button>
      </div>
    </header>
  );
}
