import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

interface KeycapProps {
  children: ReactNode;
  className?: string;
  size?: "sm" | "md";
}

/** A single keycap. Add a "+" via <KeycapPlus/> between keys. */
export function Keycap({ children, className, size = "md" }: KeycapProps) {
  return (
    <kbd
      className={cn(
        "inline-flex select-none items-center justify-center rounded-lg border border-white/[0.12] bg-gradient-to-b from-ink-700 to-ink-800 font-mono font-semibold text-zinc-100 shadow-[0_2px_0_0_rgba(0,0,0,0.55),inset_0_1px_0_0_rgba(255,255,255,0.08)]",
        size === "sm" ? "h-6 min-w-6 px-1.5 text-[10px]" : "h-8 min-w-8 px-2.5 text-xs",
        className,
      )}
    >
      {children}
    </kbd>
  );
}

export function KeycapPlus({ className }: { className?: string }) {
  return <span className={cn("px-0.5 text-xs font-medium text-zinc-500", className)}>+</span>;
}

interface KeycapsProps {
  parts: string[];
  size?: "sm" | "md";
  className?: string;
  highlight?: boolean;
}

/** Renders ["Ctrl","Shift","D"] as keycaps joined by plus signs. */
export function Keycaps({ parts, size = "md", className, highlight = false }: KeycapsProps) {
  return (
    <span className={cn("inline-flex flex-wrap items-center gap-1", className)}>
      {parts.map((part, i) => (
        <span key={`${part}-${i}`} className="inline-flex items-center">
          {i > 0 && <KeycapPlus />}
          <Keycap size={size} className={highlight ? "border-signal/40 text-signal" : undefined}>
            {part}
          </Keycap>
        </span>
      ))}
    </span>
  );
}
