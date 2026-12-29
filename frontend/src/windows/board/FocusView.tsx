import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { useEffect, useMemo, useRef } from "react";
import { effortLabel } from "@/lib/board";
import { filterQueue, progress, same, sections, shortRef } from "@/lib/queue";
import type { QueueItem } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { Label } from "./bits";
import { RowActions } from "./QueueRow";
import { ThreadTabs } from "./Sheet";
import { select, useData, useUI } from "./store";

/**
 * The queue's focus mode: the list as a narrow rail on the left, the
 * selected thread filling the right (like Mail). Esc goes back to the list.
 */
export function FocusView() {
  const queue = useData((s) => s.queue);
  const repo = useUI((s) => s.filter.repo);
  const search = useUI((s) => s.search);
  const open = useUI((s) => s.open);
  const shown = useMemo(() => filterQueue(queue, repo, search), [queue, repo, search]);
  return (
    <div className="flex h-full">
      <nav className="flex w-80 shrink-0 flex-col border-border border-r bg-muted/30">
        <p className="border-border border-b px-3 py-2 text-muted-foreground text-xs">
          {progress(shown, open)}
        </p>
        <div className="min-h-0 flex-1 overflow-y-auto py-2">
          {sections(shown).map((g) => (
            <section key={g.id} aria-label={g.label} className="mb-2">
              <h2 className="px-3 pb-0.5 font-medium text-[11px] text-muted-foreground uppercase tracking-wide">
                {g.label} <span className="tabular-nums">{g.items.length}</span>
              </h2>
              {g.items.map((i) => (
                <RailRow key={`${i.repo}#${i.anchor}`} item={i} />
              ))}
            </section>
          ))}
        </div>
      </nav>
      <Pane />
    </div>
  );
}

function RailRow({ item }: { item: QueueItem }) {
  const selected = useUI((s) => same(s.open, item));
  const approved = useUI((s) => !!s.approved[`${item.repo}#${item.anchor}`]);
  const ref = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (selected) ref.current?.scrollIntoView({ block: "nearest" });
  }, [selected]);
  return (
    <button
      ref={ref}
      type="button"
      onClick={() => select(item)}
      className={cn(
        "flex w-full flex-col px-3 py-1 text-left text-sm",
        selected ? "bg-primary/10" : "hover:bg-muted",
        approved && "opacity-50",
      )}
    >
      <span className="flex justify-between gap-2 font-mono text-[11px] text-muted-foreground">
        {shortRef(item)}
        <span className="font-sans tabular-nums">
          {approved ? "approved" : item.effort ? effortLabel(item.effort.level) : ""}
        </span>
      </span>
      <span className="truncate">{item.title}</span>
    </button>
  );
}

function Pane() {
  const open = useUI((s) => s.open);
  const detail = useData((s) => s.detail);
  if (!open) {
    return (
      <p className="m-auto text-muted-foreground text-sm">Nothing selected. J picks the first.</p>
    );
  }
  if (!detail || !same(detail, open)) {
    return <p className="m-auto text-muted-foreground text-sm">Loading…</p>;
  }
  const kind = detail.rogue ? "rogue PR" : detail.kind === "pr" ? "PR" : "issue";
  return (
    <section className="flex min-w-0 flex-1 flex-col">
      <header className="flex flex-col gap-1.5 px-6 pt-4 pb-3">
        <div className="flex items-center gap-3 text-muted-foreground text-xs">
          <span className="min-w-0 flex-1 truncate">
            {detail.repo} · {kind} #{detail.anchor} · by{" "}
            <span className="font-medium text-foreground">@{detail.author}</span>
            {detail.authorKind === "first-timer" && " · first contribution"}
          </span>
          <button
            type="button"
            onClick={() => detail.url && void Browser.OpenURL(detail.url)}
            className="text-primary underline-offset-2 hover:underline"
          >
            Open on GitHub
          </button>
        </div>
        <h1 className="font-semibold text-xl leading-snug">{detail.title}</h1>
        {(detail.labels ?? []).length > 0 && (
          <div className="flex flex-wrap gap-1.5 text-xs">
            {(detail.labels ?? []).map((l) => (
              <Label key={l} repo={detail.repo} name={l} className="text-xs" />
            ))}
          </div>
        )}
      </header>
      <ThreadTabs detail={detail} />
      <footer className="border-border border-t px-6 py-3">
        <RowActions detail={detail} />
      </footer>
    </section>
  );
}
