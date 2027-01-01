import { useMemo } from "react";
import { cn } from "@/lib/utils";
import type { DictationStateName } from "@/types";

interface WaveformProps {
  state: DictationStateName;
  /** Normalized input level in [0, 1]. */
  level: number;
  bars?: number;
  className?: string;
}

/**
 * Waveform driven by the real microphone RMS.
 * Listening: bars use the measured input level as their amplitude envelope and
 * animate at varied speeds. Other states show a quiet, flat baseline.
 */
export function Waveform({ state, level, bars = 28, className }: WaveformProps) {
  const weights = useMemo(
    () =>
      Array.from({ length: bars }, (_, i) => {
        const center = 1 - Math.abs(i - (bars - 1) / 2) / ((bars - 1) / 2);
        const texture = 0.55 + 0.45 * Math.abs(Math.sin((i + 1) * 1.37));
        return Math.max(0.18, center * texture);
      }),
    [bars],
  );

  const listening = state === "listening";
  const processing = state === "processing";
  const envelope = listening ? Math.min(1, 0.16 + level * 0.95) : 0.1;

  return (
    <div
      className={cn("flex h-20 items-center justify-center gap-[5px]", className)}
      aria-hidden="true"
      data-state={state}
      data-level={level.toFixed(3)}
    >
      {weights.map((weight, i) => {
        const base = listening ? Math.max(0.12, envelope * weight) : weight * 0.16;
        const height = Math.round(8 + base * 72);
        return (
          <span
            key={i}
            className={cn(
              "w-[4px] rounded-full transition-[height,background-color,opacity] duration-100 ease-out",
              listening
                ? "bg-gradient-to-t from-signal-600 via-signal to-signal-300 opacity-95"
                : processing
                  ? "bg-amber/60"
                  : "bg-zinc-600/70",
              listening && "animate-wave",
            )}
            style={{
              height: `${height}%`,
              animationDelay: `${(i % 7) * 0.085}s`,
              animationDuration: `${0.9 + (i % 5) * 0.13}s`,
              transformOrigin: "center",
            }}
          />
        );
      })}
    </div>
  );
}
