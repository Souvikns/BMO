import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { type ReactNode, useState } from "react";
import { Button } from "@/components/ui/button";
import { effortLabel } from "@/lib/board";
import { checksFlagged, type PaneTab, paneTabsFor } from "@/lib/pane-tabs";
import { same } from "@/lib/queue";
import type { Detail } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { Label } from "./bits";
import { BugChecks, PRReviews, Standing } from "./FlowBlocks";
import { ChangesTab, IssueTab } from "./ItemTabs";
import { PeopleTab } from "./PeopleTab";
import { StoryTab } from "./StoryTab";
import { approveAndNext, deepLook, dismiss, openSuggestions, skip, useData, useUI } from "./store";
import { AlreadyDid, ModelFooter, Suggestions } from "./TriageTab";

/** The queue's right pane: the selected thread in full, with the actions pinned below it. */
export function QueuePane() {
  const open = useUI((s) => s.open);
  const detail = useData((s) => s.detail);
  const paneTab = useUI((s) => s.paneTab);
  if (!open) {
    return (
      <p className="m-auto text-muted-foreground text-sm">Nothing selected. J picks the first.</p>
    );
  }
  if (!detail || !same(detail, open)) {
    return <p className="m-auto text-muted-foreground text-sm">Loading…</p>;
  }
  const tabs = paneTabsFor(detail);
  const current = tabs.includes(paneTab) ? paneTab : "triage";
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
      <PaneTabs detail={detail} tabs={tabs} current={current} />
      <div className="min-h-0 flex-1 overflow-y-auto">
        <PaneBody key={current} detail={detail} tab={current} />
      </div>
      <footer className="border-border border-t bg-card px-6 py-3">
        <RowActions detail={detail} />
      </footer>
    </section>
  );
}

const TAB_LABELS: Record<PaneTab, string> = {
  triage: "Triage",
  checks: "Checks",
  conversation: "Conversation",
  activity: "Activity",
};

/** The pane's tab strip; [ and ] step through it. */
function PaneTabs({
  detail,
  tabs,
  current,
}: {
  detail: Detail;
  tabs: PaneTab[];
  current: PaneTab;
}) {
  const flagged = checksFlagged(detail);
  return (
    <div className="flex gap-5 border-border border-b px-6 text-sm" role="tablist">
      {tabs.map((t) => (
        <button
          key={t}
          type="button"
          role="tab"
          aria-selected={current === t}
          onClick={() => useUI.setState({ paneTab: t })}
          className={cn(
            "-mb-px flex items-center gap-1.5 border-b-2 pb-2 font-medium",
            current === t
              ? "border-primary text-foreground"
              : "border-transparent text-muted-foreground hover:text-foreground",
          )}
        >
          {TAB_LABELS[t]}
          {t === "checks" && flagged && (
            <span className="size-1.5 rounded-full bg-attention" title="A check came back no" />
          )}
        </button>
      ))}
    </div>
  );
}

/** The open tab's contents (docs/specs/2026-12-30-thread-flow-design.md §5). */
function PaneBody({ detail, tab }: { detail: Detail; tab: PaneTab }) {
  const a = detail.assessment;
  return (
    <div className="flex max-w-3xl flex-col gap-6 px-6 py-5 text-sm">
      {tab === "triage" && <TriageBody detail={detail} />}
      {tab === "checks" && a && (
        <>
          <BugChecks a={a} detail={detail} />
          <PRReviews a={a} detail={detail} />
        </>
      )}
      {tab === "conversation" &&
        (detail.issue ? <IssueTab detail={detail} /> : <StoryTab detail={detail} />)}
      {tab === "activity" && <ActivityBody detail={detail} />}
    </div>
  );
}

/** What BMO read and what it suggests: everything needed to approve or skip. */
function TriageBody({ detail }: { detail: Detail }) {
  const a = detail.assessment;
  return (
    <>
      {!a ? (
        <p className="text-muted-foreground">BMO is reading this thread.</p>
      ) : a.outcome !== "ok" ? (
        <p className="text-attention">
          {a.outcome === "tool_use"
            ? "The model tried to use a tool; nothing it said is shown."
            : "AI couldn't read this. Triage it yourself, or try a deep look (H)."}
        </p>
      ) : (
        <>
          {a.stale && (
            <p className="text-attention">Changed since BMO read it; reading it again.</p>
          )}
          <section className="flex flex-col gap-1.5">
            <p className="leading-relaxed">{a.summary}</p>
            <p className="text-muted-foreground text-xs">
              {a.pass === "quick"
                ? a.deepQueued
                  ? "Quick read · deep look running…"
                  : "Quick read of the thread"
                : "Deep look at the code and diffs"}
              {a.effort && ` · ~${effortLabel(a.effort.level)} for you`}
              {a.needsDecision && " · needs a yes/no or a design"}
            </p>
          </section>
          <Standing a={a} />
          <p>
            <span className="text-muted-foreground">Next step: </span>
            {a.nextStep}
          </p>
        </>
      )}
      <Suggestions detail={detail} />
      <AlreadyDid sends={detail.sends ?? []} />
    </>
  );
}

/** Reference material: the timeline, the diffs, the people and what the model saw. */
function ActivityBody({ detail }: { detail: Detail }) {
  const a = detail.assessment;
  return (
    <>
      {detail.issue && (
        <Block title="Timeline">
          <StoryTab detail={detail} />
        </Block>
      )}
      {(detail.prDetails ?? []).length > 0 && (
        <Block title="PR changes">
          <ChangesTab detail={detail} />
        </Block>
      )}
      <Block title="People">
        <PeopleTab detail={detail} />
      </Block>
      {a && <ModelFooter a={a} />}
    </>
  );
}

function Block({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-3">
      <h2 className="font-medium text-muted-foreground text-xs uppercase tracking-wide">{title}</h2>
      {children}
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
