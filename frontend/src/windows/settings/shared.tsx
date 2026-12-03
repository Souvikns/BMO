import type { ReactNode } from "react";

/** The look of a small text or number field in the Settings window. */
export const field =
  "h-8 rounded-md border border-border bg-background px-2 text-sm tabular-nums focus-visible:outline-2 focus-visible:outline-ring";

/** An error from a Go call, as text. */
export function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/** A tab's heading and one-line intro. */
export function Heading({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div>
      <h2 className="font-semibold text-lg">{title}</h2>
      {children && <p className="text-muted-foreground text-sm">{children}</p>}
    </div>
  );
}

/** A labelled row in a settings form, with an optional hint under it. */
export function Row({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <div className="grid grid-cols-[14rem_1fr] items-start gap-4 border-border border-b py-3 last:border-b-0">
      <div className="pt-1.5 text-sm">
        {label}
        {hint && <p className="text-muted-foreground text-xs">{hint}</p>}
      </div>
      <div className="flex min-w-0 flex-wrap items-center gap-2 text-sm">{children}</div>
    </div>
  );
}
