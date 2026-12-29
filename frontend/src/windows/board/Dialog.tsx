import type { ReactNode } from "react";
import { Button } from "@/components/ui/button";

/** A centred dialog over the window. */
export function Dialog({
  title,
  onClose,
  children,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
}) {
  return (
    <div className="fixed inset-0 z-20 flex items-center justify-center bg-foreground/20 p-6">
      <div className="flex max-h-full w-[560px] flex-col gap-4 overflow-y-auto rounded-xl border border-border bg-card p-5 shadow-xl">
        <div className="flex items-center justify-between">
          <p className="font-semibold text-lg">{title}</p>
          <Button variant="ghost" size="sm" onClick={onClose}>
            Close
          </Button>
        </div>
        {children}
      </div>
    </div>
  );
}

/** The input and select styles dialogs share. */
export const field = "h-8 rounded-md border border-border bg-background px-2 text-sm";
