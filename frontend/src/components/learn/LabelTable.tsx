import { useRef } from "react";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import type { Label } from "../../../bindings/github.com/Souvikns/BMO/internal/profile/models";

interface LabelTableProps {
  labels: Label[];
  onChange: (labels: Label[]) => void;
}

/**
 * The repo's labels: whether the AI may propose each one, and a one-line
 * meaning the model reads. Keyboard: ↑↓ or j k move, space toggles, tab edits.
 */
export function LabelTable({ labels, onChange }: LabelTableProps) {
  const ref = useRef<HTMLFieldSetElement>(null);

  function update(i: number, change: Partial<Label>) {
    onChange(labels.map((l, j) => (j === i ? { ...l, ...change } : l)));
  }

  function moveFocus(e: React.KeyboardEvent) {
    if ((e.target as HTMLElement).tagName === "INPUT") return;
    const down = e.key === "ArrowDown" || e.key === "j";
    const up = e.key === "ArrowUp" || e.key === "k";
    if (!down && !up) return;
    const boxes = [...(ref.current?.querySelectorAll<HTMLElement>('[role="checkbox"]') ?? [])];
    const i = boxes.indexOf(document.activeElement as HTMLElement);
    const next = boxes[down ? i + 1 : Math.max(0, i - 1)];
    if (!next) return;
    e.preventDefault();
    next.focus();
    next.scrollIntoView({ block: "nearest" });
  }

  return (
    <fieldset
      ref={ref}
      onKeyDown={moveFocus}
      className="min-h-0 flex-1 overflow-y-auto rounded-lg border border-border bg-card"
    >
      <legend className="sr-only">Labels</legend>
      <div className="sticky top-0 z-10 grid grid-cols-[4.5rem_12rem_1fr_3.5rem] gap-3 border-border border-b bg-muted px-3 py-1.5 font-medium text-muted-foreground text-xs">
        <span>AI may use</span>
        <span>Label</span>
        <span>Meaning (the AI reads this)</span>
        <span className="text-right">Used</span>
      </div>
      {labels.length === 0 && (
        <p className="p-6 text-center text-muted-foreground text-sm">This repo has no labels.</p>
      )}
      <ul>
        {labels.map((l, i) => (
          <li
            key={l.name}
            className="grid grid-cols-[4.5rem_12rem_1fr_3.5rem] items-center gap-3 border-border border-b px-3 py-1.5 last:border-b-0 has-focus-visible:bg-muted/60"
          >
            <Checkbox
              checked={l.aiMayUse}
              onCheckedChange={(v) => update(i, { aiMayUse: v === true })}
              aria-label={`AI may use ${l.name}`}
              className="ml-1"
            />
            <span className="flex min-w-0 items-center gap-2 text-sm">
              <span
                className="size-2.5 shrink-0 rounded-full"
                // Label colours are the repo's data, not part of BMO's palette.
                style={{ backgroundColor: `#${l.color || "999999"}` }}
              />
              <span className={l.aiMayUse ? "truncate" : "truncate text-muted-foreground"}>
                {l.name}
              </span>
            </span>
            <Input
              value={l.meaning}
              onChange={(e) => update(i, { meaning: e.target.value })}
              placeholder={l.aiMayUse ? "Add a one-line meaning" : ""}
              maxLength={200}
              aria-label={`Meaning of ${l.name}`}
              className="h-7 text-sm"
            />
            <span className="text-right text-muted-foreground text-xs tabular-nums">
              {l.uses > 0 ? `${l.uses}×` : "—"}
            </span>
          </li>
        ))}
      </ul>
    </fieldset>
  );
}
