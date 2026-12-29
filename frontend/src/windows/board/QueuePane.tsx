import { Browser } from "@wailsio/runtime";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { same } from "@/lib/queue";
import type { Detail } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { Label } from "./bits";
import { ThreadTabs } from "./Sheet";
import { approveAndNext, deepLook, dismiss, openSuggestions, skip, useData, useUI } from "./store";

/** The queue's right pane: the selected thread in full, with the actions pinned below it. */
export function QueuePane() {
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
        <p className="truncate text-muted-foreground text-xs">
          {detail.repo} · {kind} #{detail.anchor} · by{" "}
          <span className="font-medium text-foreground">@{detail.author}</span>
          {detail.authorKind === "first-timer" && " · first contribution"}
        </p>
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
      <footer className="border-border border-t bg-card px-6 py-3">
        <RowActions detail={detail} />
      </footer>
    </section>
  );
}

/** Approve · Skip · Dismiss · Open on GitHub, with their keys, and the latest notice. */
function RowActions({ detail }: { detail: Detail }) {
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
