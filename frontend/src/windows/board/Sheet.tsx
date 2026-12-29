import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { X } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { shortAge } from "@/lib/format";
import type { Detail } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { Label } from "./bits";
import { ChangesTab, IssueTab } from "./ItemTabs";
import { PeopleTab } from "./PeopleTab";
import { StoryTab } from "./StoryTab";
import {
  approveTicked,
  closeCard,
  deepLook,
  dismiss,
  moveCard,
  openSuggestions,
  rejectTicked,
  type Tab,
  useColumns,
  useData,
  useUI,
} from "./store";
import { TriageTab } from "./TriageTab";

const TAB_LABELS: Record<Tab, string> = {
  triage: "Triage",
  story: "Story",
  issue: "Issue",
  changes: "PR changes",
  people: "People",
};

/** The tabs a card has: no Issue tab for a PR-only thread, no PR tab without PRs. */
export function tabsFor(d: Detail | null): Tab[] {
  const tabs: Tab[] = ["triage", "story"];
  if (d?.issue) tabs.push("issue");
  if ((d?.prDetails ?? []).length > 0) tabs.push("changes");
  tabs.push("people");
  return tabs;
}

/** An opened card, sliding over the board (wireframe "Issue opened from the board"). */
export function Sheet() {
  const detail = useData((s) => s.detail);
  return (
    <div className="absolute inset-0 z-10 flex">
      <button
        type="button"
        aria-label="Close"
        className="flex-1 bg-foreground/10"
        onClick={closeCard}
      />
      <section className="flex w-[min(1100px,72%)] min-w-[720px] flex-col border-border border-l bg-background shadow-xl">
        {!detail ? (
          <p className="m-auto text-muted-foreground text-sm">Loading…</p>
        ) : (
          <>
            <SheetHeader detail={detail} />
            <ThreadTabs detail={detail} />
            <SheetFooter detail={detail} />
          </>
        )}
      </section>
    </div>
  );
}

/** A thread's tab strip and the open tab, shared by the sheet and the queue's focus mode. */
export function ThreadTabs({ detail }: { detail: Detail }) {
  const tab = useUI((s) => s.tab);
  const tabs = tabsFor(detail);
  const current = tabs.includes(tab) ? tab : "triage";
  return (
    <>
      <div className="-mb-px flex gap-5 border-border border-b px-6 text-sm" role="tablist">
        {tabs.map((t) => (
          <button
            key={t}
            type="button"
            role="tab"
            aria-selected={current === t}
            onClick={() => useUI.setState({ tab: t })}
            className={cn(
              "border-b-2 pb-2",
              current === t
                ? "border-primary font-medium text-foreground"
                : "border-transparent text-muted-foreground hover:text-foreground",
            )}
          >
            {TAB_LABELS[t]}
          </button>
        ))}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {current === "triage" && <TriageTab detail={detail} />}
        <div className="px-6 py-5">
          {current === "story" && <StoryTab detail={detail} />}
          {current === "issue" && <IssueTab detail={detail} />}
          {current === "changes" && <ChangesTab detail={detail} />}
          {current === "people" && <PeopleTab detail={detail} />}
        </div>
      </div>
    </>
  );
}

function SheetHeader({ detail }: { detail: Detail }) {
  const columns = useColumns();
  const kind = detail.rogue ? "rogue PR" : detail.kind === "pr" ? "PR" : "issue";
  const key = { repo: detail.repo, anchor: detail.anchor };
  return (
    <header className="flex flex-col gap-2 px-6 pt-4 pb-3">
      <div className="flex items-center gap-3 text-muted-foreground text-xs">
        <span className="min-w-0 flex-1 truncate">
          {detail.repo} · {kind} #{detail.anchor} · opened {shortAge(detail.createdAt, new Date())}{" "}
          ago by <span className="font-medium text-foreground">@{detail.author}</span>
          {detail.authorKind === "first-timer" && " · first contribution"}
        </span>
        <button
          type="button"
          onClick={() => detail.url && void Browser.OpenURL(detail.url)}
          className="text-primary underline-offset-2 hover:underline"
        >
          Open on GitHub
        </button>
        <Button size="icon-xs" variant="ghost" aria-label="Close" onClick={closeCard}>
          <X />
        </Button>
      </div>
      <h1 className="font-semibold text-xl leading-snug">{detail.title}</h1>
      <div className="flex flex-wrap items-center gap-1.5 text-xs">
        {(detail.labels ?? []).map((l) => (
          <Label key={l} repo={detail.repo} name={l} className="text-xs" />
        ))}
        {(detail.prDetails ?? []).map((p) => (
          <span key={p.number} className="rounded-full border border-border bg-card px-2 py-0.5">
            PR #{p.number} · {p.draft ? "draft" : p.state}
          </span>
        ))}
        <span className="flex-1" />
        <span className="text-muted-foreground">Column</span>
        <select
          aria-label="Column"
          className="h-7 rounded-md border border-border bg-card px-2 text-sm"
          value={detail.moved ? detail.column : ""}
          onChange={(e) => void moveCard(key, e.target.value)}
        >
          <option value="">
            Where BMO puts it
            {detail.moved ? "" : `: ${columns.find((c) => c.id === detail.column)?.name ?? ""}`}
          </option>
          {columns.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
      </div>
      <p className="text-muted-foreground text-xs">In this column because {detail.why}.</p>
    </header>
  );
}

function SheetFooter({ detail }: { detail: Detail }) {
  const notice = useUI((s) => s.notice);
  const unticked = useUI((s) => s.unticked);
  const dryRun = useData((s) => s.overview?.dryRun ?? true);
  const [hinting, setHinting] = useState(false);
  const [hint, setHint] = useState("");
  const pending = openSuggestions(detail).filter((p) => p.decision === "pending");
  const ticked = pending.filter((p) => !unticked[p.id]).length;
  const queued = detail.assessment?.deepQueued;
  return (
    <footer className="flex flex-col gap-2 border-border border-t px-6 py-3">
      {hinting && (
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            void deepLook(detail, hint.trim());
            setHinting(false);
            setHint("");
          }}
        >
          <input
            // biome-ignore lint/a11y/noAutofocus: the user just asked to type a hint
            autoFocus
            value={hint}
            onChange={(e) => setHint(e.target.value)}
            placeholder="Tell BMO what it missed, e.g. “this is a known Windows path issue”"
            className="h-8 flex-1 rounded-md border border-border bg-card px-2 text-sm"
          />
          <Button size="sm" type="submit" disabled={!hint.trim()}>
            Re-run
          </Button>
          <Button size="sm" variant="ghost" type="button" onClick={() => setHinting(false)}>
            Cancel
          </Button>
        </form>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" disabled={ticked === 0} onClick={() => void approveTicked()}>
          Approve {ticked} of {pending.length}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={ticked === 0}
          onClick={() => void rejectTicked()}
        >
          Reject ticked
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={queued}
          onClick={() => void deepLook(detail, "")}
        >
          {queued ? "Deep look queued…" : "Deep look"}
        </Button>
        <Button size="sm" variant="outline" disabled={queued} onClick={() => setHinting(true)}>
          Re-run with a hint
        </Button>
        <Button
          size="sm"
          variant="ghost"
          title="Hide this card until the thread changes"
          onClick={() => void dismiss({ repo: detail.repo, anchor: detail.anchor })}
        >
          Dismiss
        </Button>
        <span className="min-w-0 flex-1 truncate text-right text-muted-foreground text-xs">
          {notice ||
            `GitHub actions wait 10 s and can be undone${dryRun ? " · dry run: nothing is sent" : ""} · BMO never merges`}
        </span>
      </div>
    </footer>
  );
}
