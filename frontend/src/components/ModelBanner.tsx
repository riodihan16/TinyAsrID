import { FolderOpen, LoaderCircle, RefreshCw, TriangleAlert } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { formatBytes } from "@/lib/utils";
import type { ModelStatus } from "@/types";

interface ModelBannerProps {
  model: ModelStatus;
  onRetry: () => void;
  onOpenFolder: () => void;
  retrying: boolean;
}

/**
 * First-run / failure panel for the external TinyASR model files.
 * Hidden entirely once the model is loaded.
 */
export function ModelBanner({ model, onRetry, onOpenFolder, retrying }: ModelBannerProps) {
  if (model.state === "ready") return null;

  if (model.state === "error") {
    return (
      <Card className="border-coral/25 bg-coral/[0.045] px-5 py-4" role="alert">
        <div className="flex items-start gap-3">
          <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-coral/10 text-coral">
            <TriangleAlert className="h-4 w-4" />
          </span>
          <div className="min-w-0 flex-1">
            <h3 className="text-[13.5px] font-bold text-zinc-100">Model TinyASR belum siap</h3>
            <p className="mt-1 break-words text-[12.5px] leading-relaxed text-coral/90">{model.error || model.message}</p>
            <p className="mt-1.5 text-[12px] text-zinc-500">
              TinyType membutuhkan <span className="font-mono text-zinc-400">id-ms.tzf</span> dan{" "}
              <span className="font-mono text-zinc-400">silero_vad.onnx</span> di folder model. Folder saat ini:{" "}
              <span className="break-all font-mono text-[11px] text-zinc-400">{model.dir}</span>
            </p>
            <div className="mt-3 flex flex-wrap gap-2">
              <Button size="sm" onClick={onRetry} disabled={retrying}>
                <RefreshCw className={retrying ? "h-3.5 w-3.5 animate-spin" : "h-3.5 w-3.5"} />
                {retrying ? "Mencoba lagi…" : "Coba lagi"}
              </Button>
              <Button size="sm" variant="secondary" onClick={onOpenFolder}>
                <FolderOpen className="h-3.5 w-3.5" />
                Buka folder model
              </Button>
            </div>
          </div>
        </div>
      </Card>
    );
  }

  const downloading = model.state === "downloading";
  const pct = Math.max(0, Math.min(100, Math.round((model.progress || 0) * 100)));
  return (
    <Card className="border-amber/20 bg-amber/[0.035] px-5 py-4" role="status" aria-live="polite">
      <div className="flex items-start gap-3">
        <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-amber/10 text-amber">
          <LoaderCircle className="h-4 w-4 animate-spin" />
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex items-center justify-between gap-3">
            <h3 className="text-[13.5px] font-bold text-zinc-100">
              {downloading ? "Mengunduh model TinyASR" : "Menyiapkan model TinyASR"}
            </h3>
            {downloading && (
              <span className="font-mono text-[11px] tabular-nums text-amber">
                {pct}% · {formatBytes(model.downloadBytes)} / {formatBytes(model.totalBytes)}
              </span>
            )}
          </div>
          <p className="mt-1 text-[12.5px] leading-relaxed text-zinc-400">
            {model.message}
            {downloading && model.currentFile ? (
              <>
                {" "}
                <span className="font-mono text-[11px] text-zinc-500">({model.currentFile})</span>
              </>
            ) : null}
          </p>
          {downloading && (
            <div className="mt-3 h-1.5 w-full overflow-hidden rounded-full bg-white/[0.06]" aria-hidden="true">
              <div
                className="h-full rounded-full bg-gradient-to-r from-amber/70 to-signal transition-[width] duration-200"
                style={{ width: `${pct}%` }}
              />
            </div>
          )}
          {!downloading && (
            <p className="mt-1 text-[12px] text-zinc-500">
              Model dimuat sekali saat aplikasi dimulai, lalu dipakai ulang untuk setiap dikte.
            </p>
          )}
        </div>
      </div>
    </Card>
  );
}
