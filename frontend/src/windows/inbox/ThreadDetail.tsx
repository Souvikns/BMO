import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { Keycap } from "@/components/Keycap";
import type { Detail } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { Chip } from "./bits";
import { ChangesTab, IssueTab } from "./ItemTabs";
import { PeopleTab } from "./PeopleTab";
import { StoryTab } from "./StoryTab";
import { type Tab, useData, useNav } from "./store";

const TAB_LABELS: Record<Tab, string> = {
  story: "Story",
  issue: "Issue",
  changes: "PR changes",
  people: "People",
};

/** The tabs a thread has: no Issue tab for a PR-only thread. */
export function tabsFor(d: Detail | null): Tab[] {
  if (!d) return ["story"];
  const tabs: Tab[] = ["story"];
  if (d.issue) tabs.push("issue");
  if ((d.prDetails ?? []).length > 0) tabs.push("changes");
  tabs.push("people");
  return tabs;
}

/** Opens the thread's lead item on GitHub. */
export function openOnGitHub(d: Detail | null): void {
  if (d?.url) void Browser.OpenURL(d.url);
}

/** The right pane: header chips, tabs, and the selected tab. */
export function ThreadDetail() {
  const detail = useData((s) => s.detail);
  const selected = useNav((s) => s.selected);
  const tab = useNav((s) => s.tab);

  if (!selected) {
    return (
      <section className="flex flex-1 items-center justify-center text-muted-foreground text-sm">
        Nothing selected
      </section>
    );
  }
  if (!detail) {
    return (
      <section className="flex flex-1 items-center justify-center text-muted-foreground text-sm">
        Loading…
      </section>
    );
  }
  const tabs = tabsFor(detail);
  const current = tabs.includes(tab) ? tab : "story";

  return (
    <section className="flex min-w-0 flex-1 flex-col">
      <header className="flex flex-col gap-2 border-border border-b px-6 pt-4">
        <h1 className="font-semibold text-xl leading-snug">{detail.title}</h1>
        <Members detail={detail} />
        <div className="-mb-px flex gap-5 text-sm" role="tablist">
          {tabs.map((t) => (
            <button
              key={t}
              type="button"
              role="tab"
              aria-selected={current === t}
              onClick={() => useNav.setState({ tab: t })}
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
      </header>

      <div className="flex min-h-0 flex-1">
        <div className="min-w-0 flex-1 overflow-y-auto px-6 py-5">
          {current === "story" && <StoryTab detail={detail} />}
          {current === "issue" && <IssueTab detail={detail} />}
          {current === "changes" && <ChangesTab detail={detail} />}
          {current === "people" && <PeopleTab detail={detail} />}
        </div>
        <aside className="w-72 shrink-0 overflow-y-auto border-border border-l px-4 py-5">
          <p className="mb-2 font-semibold text-sm">Proposals</p>
          <div className="rounded-lg border border-border border-dashed p-4 text-muted-foreground text-sm">
            No proposals yet. BMO drafts them once AI triage is turned on.
          </div>
        </aside>
      </div>

      <footer className="flex items-center justify-end border-border border-t px-6 py-3 text-muted-foreground text-xs">
        Nothing reaches GitHub without your approval · BMO never merges
      </footer>
    </section>
  );
}

function Members({ detail }: { detail: Detail }) {
  const issue = detail.issue;
  const prs = detail.prDetails ?? [];
  return (
    <div className="flex flex-wrap items-center gap-1.5 text-sm">
      {detail.rogue && <Chip attention>Rogue PR</Chip>}
      {issue && (
        <Chip>
          Issue #{issue.number} · {issue.state}
          {(issue.labels ?? []).slice(0, 2).map((l) => ` · ${l}`)}
        </Chip>
      )}
      {issue && prs.length > 0 && <span className="text-muted-foreground">→</span>}
      {prs.map((p) => (
        <Chip key={p.number}>
          PR #{p.number} · {p.draft ? "draft" : "open"} · {p.ci ? `CI ${p.ci}` : "no checks"}
        </Chip>
      ))}
      {detail.rogue && <span className="text-muted-foreground">→ no linked issue</span>}
      {(detail.elsewhere ?? []).map((r) => (
        <span key={`${r.repo}#${r.number}`} className="text-muted-foreground">
          → {r.repo}#{r.number}
        </span>
      ))}
      <span className="text-muted-foreground">·</span>
      <button
        type="button"
        onClick={() => openOnGitHub(detail)}
        className="text-primary underline-offset-2 hover:underline"
      >
        Open on GitHub
      </button>
      <Keycap>o</Keycap>
    </div>
  );
}
