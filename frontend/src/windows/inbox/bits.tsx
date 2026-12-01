import { cn } from "cn";

/** A PR's CI state in words, coloured only when it matters. */
export function CI({ state }: { state: string }) {
  if (!state) return <span>no checks</span>;
  return (
    <span
      className={cn(
        state === "passing" && "text-passing",
        state === "failing" && "font-medium text-destructive",
      )}
    >
      CI {state}
    </span>
  );
}

/** A small rounded chip naming an issue or PR, used in headers. */
export function Chip({ children, attention }: { children: React.ReactNode; attention?: boolean }) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs",
        attention
          ? "border-attention/40 bg-attention-soft text-attention"
          : "border-border bg-card text-foreground",
      )}
    >
      {children}
    </span>
  );
}
