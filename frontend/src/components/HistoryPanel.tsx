import { Check, Clipboard, Copy, History, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { cn, formatTime } from "@/lib/utils";
import type { HistoryEntry } from "@/types";

interface HistoryPanelProps {
  entries: HistoryEntry[];
  copiedId: string | null;
  onCopy: (entry: HistoryEntry) => void;
  onClear: () => void;
  busy: boolean;
}

export function HistoryPanel({ entries, copiedId, onCopy, onClear, busy }: HistoryPanelProps) {
  return (
    <Card className="overflow-hidden" aria-label="Riwayat transkripsi">
      <div className="flex items-center justify-between px-5 pt-4">
        <div className="flex items-center gap-2.5">
          <History className="h-3.5 w-3.5 text-zinc-500" />
          <h3 className="text-[13px] font-bold tracking-tight text-zinc-200">Riwayat</h3>
          <span className="rounded-full bg-white/[0.05] px-2 py-0.5 font-mono text-[10px] text-zinc-500">
            {entries.length}
          </span>
        </div>
        {entries.length > 0 && (
          <Button
            variant="ghost"
            size="sm"
            className="h-7 gap-1.5 px-2 text-[11px] text-zinc-500 hover:text-coral"
            onClick={onClear}
            disabled={busy}
          >
            <Trash2 className="h-3.5 w-3.5" />
            Hapus riwayat
          </Button>
        )}
      </div>

      {entries.length === 0 ? (
        <div className="px-5 pb-5 pt-3 text-[12.5px] leading-relaxed text-zinc-600">
          Belum ada riwayat. Transkripsi final yang selesai akan tersimpan di sini (maksimal 50 entri, lokal di perangkat ini).
        </div>
      ) : (
        <div className="mt-3 max-h-[184px] overflow-y-auto px-2 pb-2">
          {entries.map((entry, index) => (
            <div
              key={entry.id || `${entry.createdAt}-${index}`}
              className={cn(
                "group flex items-start gap-3 rounded-xl px-3 py-2.5 transition-colors hover:bg-white/[0.035]",
                index > 0 && "border-t border-white/[0.035]",
              )}
            >
              <div className="min-w-0 flex-1">
                <p className="line-clamp-2 select-text text-[13px] leading-relaxed text-zinc-300">{entry.text}</p>
                <div className="mt-1.5 flex flex-wrap items-center gap-2 text-[10.5px] text-zinc-600">
                  <span>{formatTime(entry.createdAt)}</span>
                  <span aria-hidden="true">·</span>
                  {entry.injected ? (
                    <Badge variant="signal" className="px-2 py-0 text-[9.5px]">
                      <Check className="h-2.5 w-2.5" strokeWidth={3} />
                      Ditempel
                    </Badge>
                  ) : entry.copiedToClipboard ? (
                    <Badge variant="amber" className="px-2 py-0 text-[9.5px]">
                      <Clipboard className="h-2.5 w-2.5" />
                      Clipboard
                    </Badge>
                  ) : (
                    <Badge variant="outline" className="px-2 py-0 text-[9.5px]">
                      Tidak ditempel
                    </Badge>
                  )}
                  {entry.injected && entry.target && (
                    <span className="max-w-[260px] truncate" title={entry.target}>
                      {entry.target}
                    </span>
                  )}
                </div>
              </div>
              <Button
                variant="ghost"
                size="icon-sm"
                className="mt-0.5 shrink-0 text-zinc-500 opacity-70 transition-opacity hover:text-zinc-100 group-hover:opacity-100"
                onClick={() => onCopy(entry)}
                aria-label="Salin transkripsi dari riwayat"
                title="Salin teks"
              >
                {copiedId === entry.id ? (
                  <Check className="h-3.5 w-3.5 text-signal" />
                ) : (
                  <Copy className="h-3.5 w-3.5" />
                )}
              </Button>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}
