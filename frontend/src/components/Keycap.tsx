import { cn } from "cn";
import type * as React from "react";

/** A keyboard key chip, shown next to actions so shortcuts are learned through use. */
export function Keycap({ className, ...props }: React.ComponentProps<"kbd">) {
  return (
    <kbd
      className={cn(
        "inline-flex h-5 min-w-5 items-center justify-center rounded border border-border bg-card px-1 font-mono text-[11px] text-muted-foreground",
        className,
      )}
      {...props}
    />
  );
}
