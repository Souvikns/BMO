import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { effortLabel } from "@/lib/board";
import { same, shortRef } from "@/lib/queue";
import type {
  Detail,
  QueueItem,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import {
  approveAndNext,
  deepLook,
  dismiss,
  openSuggestions,
  select,
  skip,
  useData,
  useUI,
} from "./store";
import { Suggestions } from "./TriageTab";

/** One queue row: repo#number, title, effort. Selected and expanded, it shows BMO's read and suggestions. */
export function QueueRow({ item }: { item: QueueItem }) {
  const selected = useUI((s) => same(s.open, item));
  const expanded = useUI((s) => s.expanded && same(s.open, item));
  const approved = useUI((s) => !!s.approved[`${item.repo}#${item.anchor}`]);
  const ref = useRef<HTMLLIElement>(null);

  useEffect(() => {
    if (selected) ref.current?.scrollIntoView({ block: "nearest" });
  }, [selected]);

  return (
    <li
      ref={ref}
      className={cn(
        "rounded-md",
        selected && "bg-primary/5 ring-1 ring-primary/30",
        expanded && "bg-card shadow-sm",
      )}
    >
      <button
        type="button"
        onClick={() => select(item, !expanded)}
        className={cn(
          "flex w-full items-center gap-3 rounded-md px-3 py-1.5 text-left text-sm",
          !selected && "hover:bg-muted",
          approved && "opacity-50",
        )}
      >
        <span className="w-24 shrink-0 truncate font-mono text-muted-foreground text-xs">
          {shortRef(item)}
        </span>
        <span className="min-w-0 flex-1 truncate">{item.title}</span>
        {approved ? (
          <span className="shrink-0 text-muted-foreground text-xs">Approved · U undoes</span>
        ) : item.reading === "reading" && item.group !== "unread" ? (
          <span className="shrink-0 text-attention text-xs">Changed, re-reading</span>
        ) : null}
        <span className="w-14 shrink-0 text-right text-muted-foreground text-xs tabular-nums">
          {item.effort ? effortLabel(item.effort.level) : ""}
        </span>
      </button>
      {expanded && <Expanded item={item} />}
    </li>
  );
}

function Expanded({ item }: { item: QueueItem }) {
  const detail = useData((s) => s.detail);
  if (!detail || !same(detail, item)) {
    return <p className="px-3 pb-3 text-muted-foreground text-sm">Loading…</p>;
  }
  return (
    <div className="flex flex-col gap-3 px-3 pt-1 pb-3 text-sm">
      <Read detail={detail} />
      <Suggestions detail={detail} />
      <RowActions detail={detail} />
    </div>
  );
}

/** BMO's one line and effort reason, or why there's nothing to show yet. */
export function Read({ detail }: { detail: Detail }) {
  const a = detail.assessment;
  if (!a) return <p className="text-muted-foreground">BMO hasn't read this thread yet.</p>;
  if (a.outcome !== "ok") {
    return (
      <p className="text-attention">
        {a.outcome === "tool_use"
          ? "The model tried to use a tool; nothing it said is shown."
          : "AI couldn't read this. Triage it yourself, or try a deep look."}
      </p>
    );
  }
  return (
    <div className="flex flex-col gap-0.5">
      {a.stale && <p className="text-attention">Changed since BMO read it; reading it again.</p>}
      <p>{a.note || a.summary}</p>
      {a.effort?.why && (
        <p className="text-muted-foreground text-xs">
          {effortLabel(a.effort.level)}: {a.effort.why}
        </p>
      )}
    </div>
  );
}

/** Approve · Skip · Dismiss · Open on GitHub, with their keys, and the latest notice. */
export function RowActions({ detail }: { detail: Detail }) {
  const unticked = useUI((s) => s.unticked);
  const notice = useUI((s) => s.notice);
  const hinting = useUI((s) => s.hinting);
  const pending = openSuggestions(detail).filter((p) => p.decision === "pending");
  const ticked = pending.filter((p) => !unticked[p.id]).length;
  return (
    <div className="flex flex-col gap-2">
      {hinting && <HintForm detail={detail} />}
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" disabled={ticked === 0} onClick={() => void approveAndNext()}>
          Approve {ticked > 0 && `${ticked} of ${pending.length}`} <Kbd>A</Kbd>
        </Button>
        <Button size="sm" variant="outline" onClick={skip}>
          Skip <Kbd>S</Kbd>
        </Button>
        <Button
          size="sm"
          variant="ghost"
          title="Hide until the thread changes"
          onClick={() => void dismiss({ repo: detail.repo, anchor: detail.anchor })}
        >
          Dismiss <Kbd>D</Kbd>
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => detail.url && void Browser.OpenURL(detail.url)}
        >
          Open on GitHub <Kbd>O</Kbd>
        </Button>
        <span className="min-w-0 flex-1 truncate text-right text-muted-foreground text-xs">
          {notice}
        </span>
      </div>
    </div>
  );
}

/** Tell BMO what it missed and re-run a deep look (H). */
function HintForm({ detail }: { detail: Detail }) {
  const [hint, setHint] = useState("");
  return (
    <form
      className="flex gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        void deepLook(detail, hint.trim());
        useUI.setState({ hinting: false });
      }}
    >
      <input
        // biome-ignore lint/a11y/noAutofocus: the user just pressed H to type a hint
        autoFocus
        value={hint}
        onChange={(e) => setHint(e.target.value)}
        placeholder="Tell BMO what it missed, then ⏎ · Esc cancels"
        className="h-8 flex-1 rounded-md border border-border bg-card px-2 text-sm"
      />
      <Button size="sm" type="submit" disabled={!hint.trim()}>
        Re-run
      </Button>
    </form>
  );
}

function Kbd({ children }: { children: string }) {
  return <span className="ml-1 text-[10px] opacity-60">{children}</span>;
}
