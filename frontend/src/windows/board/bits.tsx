import { cn } from "cn";
import { colorOf, labelStyle } from "@/lib/labels";
import { useData } from "./store";

/** A PR's CI state with a dot: green passing, red failing, yellow running. */
export function CI({ state }: { state: string }) {
  if (!state) return <span>no checks</span>;
  const tone =
    state === "passing"
      ? "text-passing"
      : state === "failing"
        ? "font-medium text-destructive"
        : state === "pending"
          ? "text-pending"
          : "";
  return (
    <span className={cn("inline-flex items-center gap-1", tone)}>
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      CI {state === "pending" ? "running" : state}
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

/** A label chip in its GitHub colour; neutral until BMO has seen the colour. */
export function Label({
  repo,
  name,
  className,
}: {
  repo: string;
  name: string;
  className?: string;
}) {
  const hex = useData((s) => colorOf(s.overview?.labelColors, repo, name));
  const style = labelStyle(hex);
  return (
    <span
      style={style ?? undefined}
      className={cn(
        "inline-flex items-center rounded-full border px-2 py-px text-[11px] font-medium",
        !style && "border-border bg-card text-foreground",
        className,
      )}
    >
      {name}
    </span>
  );
}
