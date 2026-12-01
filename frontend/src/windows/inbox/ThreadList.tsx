import { cn } from "cn";
import { useEffect, useMemo, useRef } from "react";
import { Keycap } from "@/components/Keycap";
import { FILTERS, filterCounts, filterRows, shortAge, viewLabel } from "@/lib/inbox";
import type { PRLine, Row } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { CI } from "./bits";
import { select, setFilter, useData, useNav } from "./store";

/** The middle pane: the view's threads, filter tabs and key hints. */
export function ThreadList() {
  const rows = useData((s) => s.rows);
  const repo = useNav((s) => s.repo);
  const view = useNav((s) => s.view);
  const filter = useNav((s) => s.filter);
  const selected = useNav((s) => s.selected);
  const counts = useMemo(() => filterCounts(rows), [rows]);
  const shown = useMemo(() => filterRows(rows, filter), [rows, filter]);
  const listRef = useRef<HTMLUListElement>(null);
  const now = new Date();

  useEffect(() => {
    if (!selected) return;
    listRef.current
      ?.querySelector(`[data-key="${selected.repo}#${selected.anchor}"]`)
      ?.scrollIntoView({ block: "nearest" });
  }, [selected]);

  return (
    <section className="flex w-[26rem] shrink-0 flex-col border-border border-r">
      <header className="flex flex-col gap-2 border-border border-b px-4 pt-3 pb-2.5">
        <p className="truncate">
          <span className="font-semibold">{viewLabel(view)}</span>
          <span className="ml-2 text-muted-foreground text-sm">
            {repo || "all repos"} · {rows.length} {rows.length === 1 ? "thread" : "threads"} ·
            oldest first
          </span>
        </p>
        <div className="flex items-center gap-2">
          <div
            className="flex overflow-hidden rounded-md border border-border text-sm"
            role="tablist"
          >
            {FILTERS.map((f) => (
              <button
                key={f.id}
                type="button"
                role="tab"
                aria-selected={filter === f.id}
                onClick={() => setFilter(f.id)}
                className={cn(
                  "border-border border-r px-2.5 py-1 last:border-r-0",
                  filter === f.id ? "bg-primary text-primary-foreground" : "hover:bg-muted",
                  filter !== f.id && f.id === "rogue" && "text-attention",
                )}
              >
                {f.label}
                {f.id !== "all" && counts[f.id] > 0 && (
                  <span className="ml-1 text-xs tabular-nums opacity-70">{counts[f.id]}</span>
                )}
              </button>
            ))}
          </div>
          <Keycap>f</Keycap>
        </div>
      </header>

      {shown.length === 0 ? (
        <EmptyList view={view} filtered={rows.length > 0} />
      ) : (
        <ul ref={listRef} className="min-h-0 flex-1 overflow-y-auto">
          {shown.map((r) => (
            <ThreadRow
              key={`${r.repo}#${r.anchor}`}
              row={r}
              now={now}
              selected={selected?.repo === r.repo && selected.anchor === r.anchor}
            />
          ))}
        </ul>
      )}

      <footer className="flex flex-wrap items-center gap-x-3 gap-y-1 border-border border-t px-4 py-2.5 text-muted-foreground text-xs">
        <span>
          <Keycap>j</Keycap> <Keycap>k</Keycap> move
        </span>
        <span>
          <Keycap>o</Keycap> open on GitHub
        </span>
        <span>
          <Keycap>[</Keycap> <Keycap>]</Keycap> tabs
        </span>
        <span>
          <Keycap>?</Keycap> all keys
        </span>
      </footer>
    </section>
  );
}

function EmptyList({ view, filtered }: { view: string; filtered: boolean }) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-1 p-6 text-center text-sm">
      <p className="font-medium">{filtered ? "Nothing under this tab" : "All caught up"}</p>
      <p className="text-muted-foreground">
        {filtered
          ? "Press f to switch tabs."
          : view === "untriaged"
            ? "Every open thread has been looked at."
            : "Nothing here yet. Threads land here as BMO assesses them."}
      </p>
    </div>
  );
}

function ThreadRow({ row, selected, now }: { row: Row; selected: boolean; now: Date }) {
  const prs = row.prs ?? [];
  const elsewhere = row.elsewhere ?? [];
  return (
    <li
      data-key={`${row.repo}#${row.anchor}`}
      className={cn(
        "border-border border-b border-l-[3px]",
        selected ? "border-l-primary bg-primary/5" : "border-l-transparent",
        row.rogue && !selected && "border-l-attention bg-attention-soft",
        row.rogue && selected && "border-l-attention",
      )}
    >
      <button
        type="button"
        onClick={() => select({ repo: row.repo, anchor: row.anchor })}
        className="flex w-full flex-col gap-1 px-4 py-3 text-left"
      >
        <span className="truncate text-muted-foreground text-xs">
          {row.repo} · {row.kind === "pr" ? "PR" : "issue"} #{row.anchor} · @{row.author} ·{" "}
          {shortAge(row.createdAt, now)}
          {row.comments > 0 && ` · ${row.comments} ${row.comments === 1 ? "comment" : "comments"}`}
          {row.firstContribution && " · first contribution"}
        </span>
        <span className="line-clamp-2 font-medium text-sm">{row.title}</span>
        {prs.map((p) => (
          <PRRowLine key={p.number} pr={p} />
        ))}
        <Flags
          row={row}
          prs={prs.length}
          elsewhere={elsewhere.map((r) => `${r.repo}#${r.number}`)}
          now={now}
        />
      </button>
    </li>
  );
}

function PRRowLine({ pr }: { pr: PRLine }) {
  return (
    <span className="flex items-center gap-1.5 text-muted-foreground text-xs">
      <span aria-hidden>↳</span>
      <span className="rounded border border-border bg-card px-1.5 py-px text-foreground">
        PR #{pr.number}
      </span>
      <span className="truncate">
        @{pr.author} · {pr.draft ? "draft" : "open"}
      </span>
      <CI state={pr.ci} />
      {(pr.additions > 0 || pr.deletions > 0) && (
        <span className="tabular-nums">
          +{pr.additions} −{pr.deletions}
        </span>
      )}
    </span>
  );
}

function Flags({
  row,
  prs,
  elsewhere,
  now,
}: {
  row: Row;
  prs: number;
  elsewhere: string[];
  now: Date;
}) {
  const flags: { text: string; attention?: boolean }[] = [];
  if (row.rogue) flags.push({ text: "Rogue PR · no linked issue", attention: true });
  if (prs > 1) flags.push({ text: `${prs} competing PRs`, attention: true });
  if (row.waiting) {
    flags.push({
      text: `@${row.waiting.who} waiting on a maintainer · ${shortAge(row.waiting.since, now)}`,
      attention: true,
    });
  }
  for (const e of elsewhere) flags.push({ text: `linked to ${e}` });
  for (const l of row.labels ?? []) flags.push({ text: l });
  if (flags.length === 0) return null;
  return (
    <span className="flex flex-wrap gap-1.5">
      {flags.map((f) => (
        <span
          key={f.text}
          className={cn(
            "rounded-full border px-2 py-px text-xs",
            f.attention
              ? "border-attention/40 bg-attention-soft text-attention"
              : "border-border text-muted-foreground",
          )}
        >
          {f.text}
        </span>
      ))}
    </span>
  );
}
