import { cn } from "cn";
import { useEffect, useRef } from "react";
import { effortLabel } from "@/lib/board";
import { shortAge } from "@/lib/format";
import { progress, type Section, same, shortRef } from "@/lib/queue";
import type { QueueItem } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { select, useUI } from "./store";

/** The queue's left column: progress, then each group's threads, two lines each, like a mail list. */
export function QueueRail({ shown, groups }: { shown: QueueItem[]; groups: Section[] }) {
  const open = useUI((s) => s.open);
  return (
    <nav className="flex w-[340px] shrink-0 flex-col border-border border-r bg-muted/30">
      <p className="border-border border-b px-4 py-2 text-muted-foreground text-xs">
        {progress(shown, open)}
      </p>
      <div className="min-h-0 flex-1 overflow-y-auto pb-2">
        {groups.map((g) => (
          <section key={g.id} aria-label={g.label}>
            <h2 className="sticky top-0 z-10 bg-muted/90 px-4 pt-3 pb-1 font-medium text-[11px] text-muted-foreground uppercase tracking-wide backdrop-blur">
              {g.label} <span className="tabular-nums">{g.items.length}</span>
            </h2>
            <ul>
              {g.items.map((i) => (
                <RailRow key={`${i.repo}#${i.anchor}`} item={i} />
              ))}
            </ul>
          </section>
        ))}
      </div>
    </nav>
  );
}

function RailRow({ item }: { item: QueueItem }) {
  const row = `${item.repo}#${item.anchor}`;
  const selected = useUI((s) => same(s.open, item));
  const approved = useUI((s) => !!s.approved[row]);
  const seen = useUI((s) => !!s.seen[row]);
  const ref = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (selected) ref.current?.scrollIntoView({ block: "nearest" });
  }, [selected]);
  const changed = item.reading === "reading" && item.group !== "unread";
  const meta = [
    shortRef(item),
    item.effort ? effortLabel(item.effort.level) : "",
    shortAge(item.createdAt, new Date()),
  ].filter(Boolean);
  return (
    <li ref={ref} className="px-2">
      <button
        type="button"
        onClick={() => select(item)}
        aria-current={selected || undefined}
        className={cn(
          "flex w-full flex-col gap-0.5 rounded-md border-l-2 px-3 py-2 text-left",
          selected ? "border-primary bg-primary/10" : "border-transparent hover:bg-muted",
          approved && "opacity-50",
        )}
      >
        <span className={cn("line-clamp-1 text-sm", !seen && !approved && "font-semibold")}>
          {item.title}
        </span>
        <span className="flex gap-2 text-muted-foreground text-xs">
          <span className="min-w-0 flex-1 truncate tabular-nums">{meta.join(" · ")}</span>
          {approved ? (
            <span className="shrink-0">Approved · U undoes</span>
          ) : changed ? (
            <span className="shrink-0 text-attention">Changed, re-reading</span>
          ) : null}
        </span>
      </button>
    </li>
  );
}
