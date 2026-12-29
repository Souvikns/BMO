import { useMemo } from "react";
import { Button } from "@/components/ui/button";
import { filterQueue, sections } from "@/lib/queue";
import { QueueRow } from "./QueueRow";
import { showPage, useData, useRepos, useUI } from "./store";

/**
 * The queue (docs/specs/2026-12-29-queue-design.md): every thread that needs
 * you, quickest first, one line each. A row opens in place.
 */
export function QueueView() {
  const queue = useData((s) => s.queue);
  const repo = useUI((s) => s.filter.repo);
  const search = useUI((s) => s.search);
  const shown = useMemo(() => filterQueue(queue, repo, search), [queue, repo, search]);
  const groups = useMemo(() => sections(shown), [shown]);

  return (
    <div className="flex h-full flex-col">
      <QueueToolbar count={shown.length} />
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto flex max-w-4xl flex-col gap-5 px-6 py-5">
          {queue.length === 0 ? (
            <Empty />
          ) : shown.length === 0 ? (
            <p className="py-10 text-center text-muted-foreground text-sm">
              Nothing matches. Clear the search or the repo filter.
            </p>
          ) : (
            groups.map((g) => (
              <section key={g.id} aria-label={g.label}>
                <h2 className="mb-1 flex gap-2 px-3 font-medium text-muted-foreground text-xs uppercase tracking-wide">
                  {g.label}
                  <span className="tabular-nums">{g.items.length}</span>
                </h2>
                <ul className="flex flex-col">
                  {g.items.map((i) => (
                    <QueueRow key={`${i.repo}#${i.anchor}`} item={i} />
                  ))}
                </ul>
              </section>
            ))
          )}
        </div>
      </div>
    </div>
  );
}

/** The repo filter and the search box. */
export function QueueToolbar({ count }: { count: number }) {
  const repos = useRepos();
  const repo = useUI((s) => s.filter.repo);
  const search = useUI((s) => s.search);
  return (
    <div className="flex items-center gap-2 border-border border-b px-4 py-2 text-sm">
      <select
        aria-label="Repo"
        className="h-8 rounded-md border border-border bg-card px-2"
        value={repo}
        onChange={(e) => useUI.setState((s) => ({ filter: { ...s.filter, repo: e.target.value } }))}
      >
        <option value="">All repos</option>
        {repos.map((r) => (
          <option key={r} value={r}>
            {r}
          </option>
        ))}
      </select>
      <input
        id="queue-search"
        type="search"
        value={search}
        onChange={(e) => useUI.setState({ search: e.target.value })}
        placeholder="Search title or #number   /"
        className="h-8 w-72 rounded-md border border-border bg-card px-2"
      />
      <span className="flex-1" />
      <span className="text-muted-foreground tabular-nums">{count} need you</span>
    </div>
  );
}

function Empty() {
  return (
    <div className="flex flex-col items-center gap-3 py-16 text-center">
      <p className="font-semibold text-lg">All caught up</p>
      <p className="text-muted-foreground text-sm">
        Nothing needs you right now. Waiting and in-progress threads are on the board.
      </p>
      <Button variant="outline" size="sm" onClick={() => showPage("board")}>
        Open the board
      </Button>
    </div>
  );
}
