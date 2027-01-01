import { Check, Copy, CornerDownLeft, Info, TriangleAlert } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { cn, formatDuration, languageLabel } from "@/lib/utils";
import type { DictationStateName, FinalResult, Preview } from "@/types";

interface TranscriptPanelProps {
  preview: Preview;
  state: DictationStateName;
  final: FinalResult | null;
  onCopy: () => void;
  copied: boolean;
}

export function TranscriptPanel({ preview, state, final, onCopy, copied }: TranscriptPanelProps) {
  const loading = state === "loading";
  const listening = state === "listening";
  const hasText = preview.text.trim().length > 0;
  const finalView = preview.final;

  if (finalView && !hasText) {
    return (
      <Card className="px-5 py-4" aria-label="Transkrip">
        <div className="flex items-center gap-2 text-sm font-semibold text-zinc-200">
          <Info className="h-4 w-4 text-zinc-400" />
          Tidak ada ucapan terdeteksi.
        </div>
        <p className="mt-1.5 text-[13px] leading-relaxed text-zinc-500">
          Tidak ada teks yang ditempelkan. Coba bicara lebih dekat ke mikrofon dan pastikan perangkat yang dipilih aktif.
        </p>
      </Card>
    );
  }

  return (
    <Card
      className={cn(
        "flex min-h-[196px] flex-col overflow-hidden transition-colors duration-300",
        finalView && final && !final.injected && final.error ? "border-coral/25" : "",
      )}
      aria-label="Transkrip"
    >
      <div className="flex items-center justify-between gap-3 px-5 pt-4">
        <div className="flex items-center gap-2.5">
          <h3 className="text-[13px] font-bold tracking-tight text-zinc-200">Transkrip</h3>
          {loading ? (
            <Badge variant="outline">Menunggu model</Badge>
          ) : finalView ? (
            <Badge variant={final && !final.injected ? "coral" : "signal"}>
              <Check className="h-3 w-3" strokeWidth={3} />
              Final
            </Badge>
          ) : listening ? (
            <Badge variant="amber">
              <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-amber" />
              Sementara
            </Badge>
          ) : (
            <Badge variant="outline">Belum ada teks</Badge>
          )}
        </div>
        <div className="flex items-center gap-3">
          <span className="font-mono text-[11px] tabular-nums text-zinc-500">
            {preview.words} kata · {preview.chars} karakter
          </span>
          <Button
            variant="ghost"
            size="sm"
            onClick={onCopy}
            disabled={!hasText}
            aria-label="Salin transkrip"
            className="h-7 gap-1.5 px-2 text-[11px] text-zinc-400 hover:text-zinc-100"
          >
            {copied ? <Check className="h-3.5 w-3.5 text-signal" /> : <Copy className="h-3.5 w-3.5" />}
            {copied ? "Tersalin" : "Salin"}
          </Button>
        </div>
      </div>

      <div className="mx-5 mt-3 h-px bg-white/[0.05]" aria-hidden="true" />

      <div className="flex flex-1 flex-col px-5 py-4">
        {loading ? (
          <div className="flex flex-1 items-center gap-3 text-sm text-zinc-500">
            <span className="h-2 w-2 animate-pulse rounded-full bg-amber" />
            Model TinyASR sedang dimuat…
          </div>
        ) : !hasText ? (
          <div className="flex flex-1 flex-col justify-center">
            <p className="text-[15px] font-medium text-zinc-500">
              Transkrip akan muncul di sini saat Anda mulai berbicara…
            </p>
            <p className="mt-1.5 text-[12.5px] text-zinc-600">
              Hanya teks final yang ditempelkan ke aplikasi tujuan. Teks sementara tidak pernah diketik.
            </p>
          </div>
        ) : finalView ? (
          <p className="select-text whitespace-pre-wrap break-words text-[18px] font-medium leading-[1.65] tracking-[-0.005em] text-zinc-50">
            {preview.text}
          </p>
        ) : (
          <p className="select-text whitespace-pre-wrap break-words text-[18px] font-medium leading-[1.65] tracking-[-0.005em]">
            {preview.committed && <span className="text-zinc-50">{preview.committed}</span>}
            {preview.committed && preview.partial && !preview.committed.endsWith("\n") && " "}
            {preview.partial && (
              <span className="italic text-signal-300/80 underline decoration-signal/25 decoration-dotted underline-offset-4">
                {preview.partial}
              </span>
            )}
          </p>
        )}
      </div>

      {final && finalView && (
        <div
          className={cn(
            "flex items-center gap-2 border-t px-5 py-2.5 text-[12px]",
            final.injected
              ? "border-white/[0.05] bg-white/[0.015] text-zinc-500"
              : "border-coral/15 bg-coral/[0.05] text-coral/90",
          )}
        >
          {final.injected ? (
            <>
              <CornerDownLeft className="h-3.5 w-3.5 shrink-0 text-signal" />
              <span className="truncate">
                Ditempelkan ke {final.target || "aplikasi tujuan"} · {languageLabel(final.language)} · {formatDuration(final.durationMs)}
                {final.restoredClipboard ? " · clipboard dipulihkan" : ""}
              </span>
            </>
          ) : (
            <>
              <TriangleAlert className="h-3.5 w-3.5 shrink-0" />
              <span className="min-w-0 flex-1">
                Tidak ditempelkan{final.error ? `: ${final.error}` : "."}
                {final.copiedToClipboard ? " Teks sudah disalin ke clipboard." : ""}
              </span>
            </>
          )}
        </div>
      )}
    </Card>
  );
}
