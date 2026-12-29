import { useMemo } from "react";
import { Button } from "@/components/ui/button";
import { filterQueue, sections } from "@/lib/queue";
import { KEY_HELP } from "@/lib/queue-keys";
import { QueuePane } from "./QueuePane";
import { QueueRail } from "./QueueRail";
import { followCursor, showPage, useData, useRepos, useUI } from "./store";
import { useQueueKeys } from "./useQueueKeys";

/**
 * The queue (docs/specs/2026-12-29-queue-design.md): every thread that needs
 * you, quickest first, in a mail-style split: the list on the left, the
 * selected thread on the right.
 */
export function QueueView() {
  const queue = useData((s) => s.queue);
  const repo = useUI((s) => s.filter.repo);
  const search = useUI((s) => s.search);
  const shown = useMemo(() => filterQueue(queue, repo, search), [queue, repo, search]);
  const groups = useMemo(() => sections(shown), [shown]);
  useQueueKeys();

  return (
    <div className="relative flex h-full flex-col">
      <QueueToolbar count={shown.length} />
      <KeyHelp />
      <div className="flex min-h-0 flex-1">
        {queue.length === 0 ? (
          <Empty />
        ) : shown.length === 0 ? (
          <p className="m-auto text-muted-foreground text-sm">
            Nothing matches. Clear the search or the repo filter.
          </p>
        ) : (
          <>
            <QueueRail shown={shown} groups={groups} />
            <QueuePane />
          </>
        )}
      </div>
    </div>
  );
}

/** The ? overlay listing the queue's keys. */
function KeyHelp() {
  const help = useUI((s) => s.help);
  if (!help) return null;
  return (
    <div className="absolute top-14 right-4 z-20 w-80 rounded-lg border border-border bg-popover p-4 text-sm shadow-lg">
      <p className="mb-2 font-semibold">
        Keys <span className="font-normal text-muted-foreground">· ? or Esc closes</span>
      </p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
        {KEY_HELP.map(([k, what]) => (
          <div key={k} className="contents">
            <dt className="font-mono text-muted-foreground text-xs leading-5">{k}</dt>
            <dd>{what}</dd>
          </div>
        ))}
      </dl>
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
        onChange={(e) => {
          useUI.setState((s) => ({ filter: { ...s.filter, repo: e.target.value } }));
          followCursor();
        }}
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
        onChange={(e) => {
          useUI.setState({ search: e.target.value });
          followCursor();
        }}
        placeholder="Search title or #number   /"
        className="h-8 w-72 rounded-md border border-border bg-card px-2"
      />
      <span className="flex-1" />
      <span className="text-muted-foreground tabular-nums">{count} need you</span>
      <button
        type="button"
        onClick={() => useUI.setState((s) => ({ help: !s.help }))}
        className="rounded-md px-2 py-1 text-muted-foreground hover:bg-muted"
      >
        Keys ?
      </button>
    </div>
  );
}

function Empty() {
  return (
    <div className="m-auto flex flex-col items-center gap-3 text-center">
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
