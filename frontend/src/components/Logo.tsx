import { cn } from "@/lib/utils";

interface LogoProps {
  size?: "sm" | "md";
  className?: string;
}

/** TinyType mark: a signal-green tile with a microphone + sound bars. */
export function Logo({ size = "md", className }: LogoProps) {
  const dim = size === "md" ? "h-10 w-10" : "h-8 w-8";
  return (
    <div
      className={cn(
        "relative flex shrink-0 items-center justify-center overflow-hidden rounded-[13px] bg-signal text-ink-950 shadow-[0_8px_24px_-10px_rgba(200,247,81,0.65)]",
        dim,
        className,
      )}
      aria-hidden="true"
    >
      <svg viewBox="0 0 32 32" fill="none" className="h-[62%] w-[62%]">
        <rect x="12.2" y="4.5" width="7.6" height="13" rx="3.8" fill="currentColor" />
        <path
          d="M8.3 14.2a7.7 7.7 0 0 0 15.4 0"
          stroke="currentColor"
          strokeWidth="2.4"
          strokeLinecap="round"
        />
        <path d="M16 22.2v4.2" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" />
        <path d="M11.4 26.6h9.2" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" />
        <path d="M4.2 11.5v6M27.8 11.5v6" stroke="currentColor" strokeWidth="2" strokeLinecap="round" opacity="0.65" />
      </svg>
    </div>
  );
}
