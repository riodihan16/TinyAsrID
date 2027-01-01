import { useEffect, useRef, useState } from "react";
import { Keyboard, PencilLine, RotateCcw, ShieldAlert, Sparkles } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Keycaps } from "@/components/ui/keycap";
import {
  DEFAULT_HOTKEY,
  hotkeyDisplay,
  hotkeyParts,
  isModifierEvent,
  keyFromEvent,
  modifiersFromEvent,
  normalizeHotkey,
  sameHotkey,
} from "@/lib/keys";
import { cn } from "@/lib/utils";
import type { Hotkey } from "@/types";

interface ShortcutRecorderProps {
  saved: Hotkey;
  active: Hotkey;
  activeDisplay: string;
  registered: boolean;
  suspended: boolean;
  warning: string;
  onSave: (hk: Hotkey) => Promise<void>;
  onRestoreDefault: () => Promise<void>;
  onSuspend: () => Promise<void>;
  onResume: () => Promise<void>;
}

const MODIFIER_CHIPS: { id: string; label: string }[] = [
  { id: "CTRL", label: "Ctrl" },
  { id: "ALT", label: "Alt" },
  { id: "SHIFT", label: "Shift" },
  { id: "WIN", label: "Win" },
];

export function ShortcutRecorder({
  saved,
  active,
  activeDisplay,
  registered,
  suspended,
  warning,
  onSave,
  onRestoreDefault,
  onSuspend,
  onResume,
}: ShortcutRecorderProps) {
  const [recording, setRecording] = useState(false);
  const [captured, setCaptured] = useState<Hotkey | null>(null);
  const [held, setHeld] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [restoring, setRestoring] = useState(false);

  const recordingRef = useRef(false);
  recordingRef.current = recording;
  const resumeRef = useRef(onResume);
  resumeRef.current = onResume;

  // If settings closes while recording, always re-register the old shortcut.
  useEffect(() => {
    return () => {
      if (recordingRef.current) {
        void resumeRef.current();
      }
    };
  }, []);

  useEffect(() => {
    if (!recording) return;

    const handleKeyDown = (e: KeyboardEvent) => {
      e.preventDefault();
      e.stopPropagation();
      const mods = modifiersFromEvent(e);
      setHeld(mods);
      if (isModifierEvent(e)) return;

      const key = keyFromEvent(e);
      if (!key) {
        setError("Tombol ini tidak didukung. Gunakan A–Z, 0–9, F1–F24, Space, Tab, Insert, Home, End, Page Up/Down, atau tombol panah.");
        setCaptured(null);
        return;
      }
      if (mods.length === 0) {
        if (key === "ESCAPE") {
          setRecording(false);
          setCaptured(null);
          setHeld([]);
          setError("");
          void resumeRef.current();
          return;
        }
        setError("Tambahkan minimal satu modifier: Ctrl, Alt, Shift, atau Win.");
        setCaptured(null);
        return;
      }
      const combo = normalizeHotkey(mods, key);
      if (combo.key === "ESCAPE" && combo.modifiers.length === 0) return;
      setError("");
      setCaptured(combo);
    };

    const handleKeyUp = (e: KeyboardEvent) => {
      e.preventDefault();
      e.stopPropagation();
      setHeld(modifiersFromEvent(e));
    };

    window.addEventListener("keydown", handleKeyDown, true);
    window.addEventListener("keyup", handleKeyUp, true);
    return () => {
      window.removeEventListener("keydown", handleKeyDown, true);
      window.removeEventListener("keyup", handleKeyUp, true);
    };
  }, [recording]);

  const startRecording = async () => {
    setError("");
    setCaptured(null);
    setHeld([]);
    try {
      await onSuspend();
      setRecording(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const cancelRecording = async () => {
    setSaving(true);
    try {
      await onResume();
      setRecording(false);
      setCaptured(null);
      setHeld([]);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const saveShortcut = async () => {
    if (!captured) return;
    setSaving(true);
    setError("");
    try {
      await onSave(captured);
      setRecording(false);
      setCaptured(null);
      setHeld([]);
    } catch (err) {
      // Keep the recorder open so the user can pick another combination or cancel.
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const restoreDefault = async () => {
    setRestoring(true);
    setError("");
    try {
      await onRestoreDefault();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setRestoring(false);
    }
  };

  const activeParts = registered ? hotkeyParts(active) : [];
  const previewParts = captured ? hotkeyParts(captured) : [];
  const isDefault = sameHotkey(saved, DEFAULT_HOTKEY);
  const busy = saving || restoring;

  return (
    <Card className="overflow-hidden" aria-label="Pengaturan shortcut global">
      <div className="flex items-start gap-3 px-5 pt-5">
        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-white/[0.06] bg-white/[0.03] text-signal">
          <Keyboard className="h-4 w-4" />
        </span>
        <div className="min-w-0 flex-1">
          <h2 className="text-[15px] font-extrabold tracking-tight text-zinc-50">Shortcut Global</h2>
          <p className="mt-1 text-[12.5px] leading-relaxed text-zinc-400">
            Tekan sekali untuk mulai mendengar, tekan lagi untuk berhenti dan menempelkan hasil. Berlaku di seluruh
            aplikasi Windows, termasuk saat TinyType ada di tray.
          </p>
        </div>
      </div>

      <div className="px-5 pb-5 pt-4">
        {warning && !recording && (
          <div className="mb-4 flex items-start gap-2.5 rounded-xl border border-amber/25 bg-amber/[0.06] px-3.5 py-3 text-[12.5px] leading-relaxed text-amber">
            <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" />
            <span className="min-w-0 break-words">{warning}</span>
          </div>
        )}

        {!recording ? (
          <>
            <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-white/[0.06] bg-ink-900/70 px-4 py-4">
              <div>
                <div className="text-[10px] font-bold uppercase tracking-[0.2em] text-zinc-500">Shortcut aktif</div>
                <div className="mt-2 flex items-center gap-3">
                  {registered && activeParts.length > 0 ? (
                    <Keycaps parts={activeParts} highlight size="md" />
                  ) : (
                    <span className="text-sm font-semibold text-amber">Tidak ada shortcut global yang aktif</span>
                  )}
                </div>
                {registered && activeDisplay && activeDisplay !== hotkeyDisplay(saved) && (
                  <p className="mt-2 text-[12px] text-amber">
                    Diinginkan: <span className="font-semibold">{hotkeyDisplay(saved)}</span> · sementara memakai{" "}
                    <span className="font-semibold">{activeDisplay}</span>
                  </p>
                )}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Button variant="default" size="sm" onClick={startRecording} disabled={busy || suspended}>
                  <PencilLine className="h-3.5 w-3.5" />
                  Ubah Shortcut
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={restoreDefault}
                  disabled={busy || suspended || isDefault}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                  Kembalikan Default
                </Button>
              </div>
            </div>
            {error && (
              <p role="alert" className="mt-3 flex items-start gap-2 text-[12.5px] leading-relaxed text-coral">
                <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                <span className="min-w-0 break-words">{error}</span>
              </p>
            )}
          </>
        ) : (
          <div className="animate-fade-up rounded-2xl border border-signal/25 bg-signal/[0.035] p-4">
            <div className="flex items-center gap-2.5">
              <span className="relative flex h-2 w-2" aria-hidden="true">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-signal opacity-70" />
                <span className="relative inline-flex h-2 w-2 rounded-full bg-signal" />
              </span>
              <p className="text-[13.5px] font-bold text-zinc-50">Tekan kombinasi tombol yang diinginkan...</p>
            </div>

            <div className="mt-4 flex flex-wrap items-center gap-2.5">
              <div className="flex items-center gap-1.5">
                {MODIFIER_CHIPS.map((chip) => {
                  const on = held.includes(chip.id);
                  return (
                    <span
                      key={chip.id}
                      className={cn(
                        "inline-flex h-7 items-center rounded-lg border px-2.5 font-mono text-[11px] font-semibold transition-all duration-100",
                        on
                          ? "border-signal/60 bg-signal/15 text-signal shadow-[0_0_20px_-8px_rgba(200,247,81,0.8)]"
                          : "border-white/[0.07] bg-white/[0.02] text-zinc-500",
                      )}
                    >
                      {chip.label}
                    </span>
                  );
                })}
              </div>
              <span className="text-xs text-zinc-600">+</span>
              {captured ? (
                <Keycaps parts={previewParts} highlight size="md" />
              ) : (
                <span className="font-mono text-[12px] text-zinc-500">menunggu tombol…</span>
              )}
            </div>

            <p className="mt-3 text-[12px] leading-relaxed text-zinc-500">
              Wajib memakai minimal satu modifier. Tombol yang didukung: A–Z, 0–9, F1–F24, Space, Tab, Enter, Esc,
              Backspace, Insert, Delete, Home, End, Page Up/Down, dan tombol panah. Shortcut akan diuji ke Windows
              sebelum disimpan.
            </p>

            {error && (
              <div
                role="alert"
                className="mt-3 flex items-start gap-2.5 rounded-xl border border-coral/25 bg-coral/[0.07] px-3.5 py-3 text-[12.5px] leading-relaxed text-coral"
              >
                <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" />
                <span className="min-w-0 break-words">{error}</span>
              </div>
            )}

            <div className="mt-4 flex flex-wrap items-center gap-2">
              <Button size="sm" onClick={saveShortcut} disabled={!captured || saving}>
                <Sparkles className="h-3.5 w-3.5" />
                {saving ? "Menyimpan…" : "Simpan Shortcut"}
              </Button>
              <Button variant="ghost" size="sm" onClick={cancelRecording} disabled={saving}>
                Batal
              </Button>
              <span className="ml-auto text-[11px] text-zinc-600">
                Tekan <span className="font-mono text-zinc-400">Esc</span> tanpa modifier untuk membatalkan.
              </span>
            </div>
          </div>
        )}
      </div>
    </Card>
  );
}
