import { Check, LoaderCircle, Mic, Square, TriangleAlert } from "lucide-react";
import { cn } from "@/lib/utils";
import type { DictationStateName } from "@/types";
import { Waveform } from "@/components/Waveform";
import { Badge } from "@/components/ui/badge";
import { Keycaps } from "@/components/ui/keycap";

interface MicHeroProps {
  state: DictationStateName;
  message: string;
  hint: string;
  hotkeyParts: string[];
  hotkeyRegistered: boolean;
  languageLabel: string;
  level: number;
  rms: number;
  target: string;
  onToggle: () => void;
}

function rmsToDb(rms: number): string {
  if (!Number.isFinite(rms) || rms <= 0) return "−∞ dB";
  const db = 20 * Math.log10(rms);
  if (db < -90) return "−90 dB";
  return `${db > 0 ? "+" : "−"}${Math.abs(db).toFixed(0)} dB`;
}

export function MicHero({
  state,
  message,
  hint,
  hotkeyParts,
  hotkeyRegistered,
  languageLabel,
  level,
  rms,
  target,
  onToggle,
}: MicHeroProps) {
  const listening = state === "listening";
  const loading = state === "loading";
  const processing = state === "processing";
  const success = state === "success";
  const error = state === "error";
  const disabled = loading || processing;

  const buttonLabel = listening ? "Hentikan dikte" : "Mulai dikte";
  const buttonClass = cn(
    "group relative z-10 flex h-[124px] w-[124px] items-center justify-center rounded-full border transition-all duration-300 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-signal focus-visible:ring-offset-4 focus-visible:ring-offset-ink-850",
    listening &&
      "border-signal bg-signal text-ink-950 shadow-glow-strong hover:bg-signal-300 active:scale-95",
    (state === "idle" || success || error) &&
      "border-white/[0.12] bg-ink-800 text-zinc-100 shadow-[inset_0_1px_0_0_rgba(255,255,255,0.06),0_20px_40px_-24px_rgba(0,0,0,0.9)] hover:border-signal/60 hover:bg-ink-750 hover:text-signal active:scale-95",
    (loading || processing) && "cursor-wait border-amber/30 bg-ink-800 text-amber",
    disabled && "opacity-90",
  );

  return (
    <section
      className={cn(
        "relative overflow-hidden rounded-3xl border bg-ink-850/90 shadow-panel transition-colors duration-500",
        listening ? "border-signal/30" : error ? "border-coral/25" : "border-white/[0.07]",
      )}
      aria-label="Panel dikte"
    >
      {/* subtle top-left signal glow */}
      <div
        className={cn(
          "pointer-events-none absolute -left-24 -top-32 h-72 w-72 rounded-full blur-3xl transition-opacity duration-700",
          listening ? "bg-signal/20 opacity-100" : processing ? "bg-amber/10 opacity-100" : "bg-signal/10 opacity-60",
        )}
        aria-hidden="true"
      />
      <div className="relative grid grid-cols-[auto_1fr_auto] items-center gap-6 px-7 py-6">
        {/* Microphone button with state ring */}
        <div className="relative flex h-[156px] w-[156px] items-center justify-center">
          {listening && (
            <>
              <span className="pointer-events-none absolute inset-2 rounded-full border border-signal/60 animate-pulse-ring" aria-hidden="true" />
              <span
                className="pointer-events-none absolute inset-2 rounded-full border border-signal/40 animate-pulse-ring"
                style={{ animationDelay: "1.1s" }}
                aria-hidden="true"
              />
            </>
          )}
          {success && !listening && (
            <span className="pointer-events-none absolute inset-2 rounded-full border border-signal/25" aria-hidden="true" />
          )}
          <button
            type="button"
            className={buttonClass}
            onClick={onToggle}
            disabled={disabled}
            aria-label={buttonLabel}
            title={buttonLabel}
          >
            {listening ? (
              <Square className="h-8 w-8 fill-current" strokeWidth={1.5} />
            ) : loading || processing ? (
              <LoaderCircle className="h-10 w-10 animate-spin" strokeWidth={1.75} />
            ) : success ? (
              <span className="relative">
                <Mic className="h-11 w-11" strokeWidth={1.6} />
                <Check className="absolute -bottom-1 -right-2 h-5 w-5 rounded-full bg-signal p-0.5 text-ink-950" strokeWidth={3} />
              </span>
            ) : error ? (
              <TriangleAlert className="h-10 w-10" strokeWidth={1.7} />
            ) : (
              <Mic className="h-11 w-11 transition-transform duration-300 group-hover:scale-110" strokeWidth={1.6} />
            )}
          </button>
        </div>

        {/* State text */}
        <div className="min-w-0">
          <div className="mb-2 flex flex-wrap items-center gap-2">
            <span className="text-[10px] font-bold uppercase tracking-[0.24em] text-zinc-500">Status</span>
            <Badge variant="outline" className="border-white/[0.08] bg-white/[0.03] tracking-normal">
              {languageLabel}
            </Badge>
            {listening && target && (
              <Badge variant="outline" className="max-w-[220px] truncate border-white/[0.08] bg-white/[0.03] tracking-normal">
                Tujuan: {target}
              </Badge>
            )}
          </div>
          <h2
            className={cn(
              "text-balance text-[27px] font-extrabold leading-tight tracking-[-0.02em] transition-colors duration-300",
              listening && "text-signal",
              error && "text-coral",
              processing && "text-amber",
              (state === "idle" || success || loading) && "text-zinc-50",
            )}
          >
            {message}
          </h2>
          <p className="mt-2 max-w-[430px] text-[13.5px] leading-relaxed text-zinc-400">{hint}</p>
          <div className="mt-4 flex flex-wrap items-center gap-2.5">
            <Keycaps parts={hotkeyParts} size="sm" highlight={listening || state === "idle"} />
            <span className={cn("text-[11px] font-medium", hotkeyRegistered ? "text-zinc-500" : "text-amber")}>
              {hotkeyRegistered ? "shortcut global" : "shortcut tidak aktif"}
            </span>
          </div>
        </div>

        {/* Live waveform */}
        <div className="flex w-[178px] flex-col items-center gap-2">
          <Waveform state={state} level={level} bars={24} className="h-[88px] w-full" />
          <div className="flex w-full items-center justify-between font-mono text-[10px] tabular-nums text-zinc-500">
            <span>LEVEL</span>
            <span className={cn(listening ? "text-signal/90" : "")}>{listening ? rmsToDb(rms) : "—"}</span>
          </div>
        </div>
      </div>
    </section>
  );
}
