import { cn } from "cn";
import {
  Check,
  ChevronDown,
  ChevronRight,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
} from "lucide-react";
import { Keycap } from "@/components/Keycap";
import { OPTIONAL_VIEWS, VIEWS } from "@/lib/inbox";
import * as Inbox from "../../../bindings/github.com/Souvikns/BMO/internal/app/inbox";
import type { RepoOverview } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { showView, useData, useNav } from "./store";

// Views that count towards a repo's number: things that need the user.
const NEEDS_YOU = ["untriaged", "judgment", "ready", "replied"];

function needsYou(views: RepoOverview["views"]): number {
  return NEEDS_YOU.reduce((n, v) => n + (views?.[v] ?? 0), 0);
}

/** The collapsed sidebar: a slim rail with buttons to reopen it and add repos. */
export function SidebarRail({ onExpand }: { onExpand: () => void }) {
  return (
    <nav className="flex w-11 shrink-0 flex-col items-center gap-1 border-border border-r bg-muted/40 py-2">
      <button
        type="button"
        onClick={onExpand}
        title="Show sidebar (⌘\)"
        aria-label="Show sidebar"
        className="rounded-md p-2 text-muted-foreground hover:bg-muted hover:text-foreground"
      >
        <PanelLeftOpen className="size-4" />
      </button>
      <span className="flex-1" />
      <button
        type="button"
        onClick={() => void Inbox.OpenWatchedRepos()}
        title="Add repo"
        aria-label="Add repo"
        className="rounded-md p-2 text-muted-foreground hover:bg-muted hover:text-foreground"
      >
        <Plus className="size-4" />
      </button>
    </nav>
  );
}

/** The repo tree: All repos, then each watched repo, each expanding to its views. */
export function Sidebar({ onCollapse }: { onCollapse: () => void }) {
  const overview = useData((s) => s.overview);
  const repos = overview?.repos ?? [];
  const all: RepoOverview = { repo: "", views: {}, rogue: 0 };
  for (const r of repos) {
    for (const [v, n] of Object.entries(r.views ?? {})) {
      if (all.views) all.views[v] = (all.views[v] ?? 0) + (n ?? 0);
    }
  }

  return (
    <nav className="flex w-60 shrink-0 flex-col border-border border-r bg-muted/40">
      <div className="min-h-0 flex-1 overflow-y-auto px-2 py-3">
        <div className="flex items-center justify-between pb-1.5 pl-2">
          <p className="font-medium text-muted-foreground text-xs uppercase tracking-wide">Repos</p>
          <button
            type="button"
            onClick={onCollapse}
            title="Hide sidebar (⌘\)"
            aria-label="Hide sidebar"
            className="flex items-center gap-1 rounded-md p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            <PanelLeftClose className="size-4" />
            <Keycap>⌘\</Keycap>
          </button>
        </div>
        <RepoEntry overview={all} label="All repos" />
        {repos.map((r) => (
          <RepoEntry key={r.repo} overview={r} label={r.repo} />
        ))}
        {repos.length === 0 && (
          <p className="px-2 py-2 text-muted-foreground text-sm">No repos watched yet.</p>
        )}
      </div>
      <button
        type="button"
        onClick={() => void Inbox.OpenWatchedRepos()}
        className="flex items-center gap-1.5 border-border border-t px-4 py-3 text-left text-muted-foreground text-sm hover:text-foreground"
      >
        <Plus className="size-4" /> Add repo
      </button>
    </nav>
  );
}

function RepoEntry({ overview, label }: { overview: RepoOverview; label: string }) {
  const repo = overview.repo;
  const open = useNav((s) => s.expanded[repo] ?? repo === "");
  const navRepo = useNav((s) => s.repo);
  const navView = useNav((s) => s.view);
  const count = needsYou(overview.views);
  const views = [
    ...OPTIONAL_VIEWS.filter((v) => v.id === "untriaged" && (overview.views?.[v.id] ?? 0) > 0),
    ...VIEWS,
    ...OPTIONAL_VIEWS.filter((v) => v.id === "snoozed" && (overview.views?.[v.id] ?? 0) > 0),
  ];
  const Chevron = open ? ChevronDown : ChevronRight;

  return (
    <div className="mb-1">
      <button
        type="button"
        onClick={() => useNav.setState((s) => ({ expanded: { ...s.expanded, [repo]: !open } }))}
        className="flex w-full items-center gap-1 rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted"
        aria-expanded={open}
      >
        <Chevron className="size-3.5 shrink-0 text-muted-foreground" />
        <span className={cn("min-w-0 flex-1 truncate", open && "font-medium")}>
          {repo ? (
            <>
              <span className="text-muted-foreground">{repo.split("/")[0]}/</span>
              {repo.split("/")[1]}
            </>
          ) : (
            label
          )}
        </span>
        {count > 0 ? (
          <span className="text-muted-foreground text-xs tabular-nums">{count}</span>
        ) : (
          <Check className="size-3.5 text-muted-foreground" aria-label="all caught up" />
        )}
      </button>
      {open && (
        <ul className="mt-0.5 mb-1">
          {views.map((v) => {
            const n = overview.views?.[v.id] ?? 0;
            const active = navRepo === repo && navView === v.id;
            return (
              <li key={v.id}>
                <button
                  type="button"
                  onClick={() => showView(repo, v.id)}
                  aria-current={active ? "page" : undefined}
                  className={cn(
                    "flex w-full items-center rounded-md py-1 pr-2 pl-7 text-left text-sm hover:bg-muted",
                    active ? "bg-primary/10 font-medium text-primary" : "text-foreground/80",
                    n === 0 && !active && "text-muted-foreground",
                  )}
                >
                  <span className="flex-1 truncate">{v.label}</span>
                  <span className="text-xs tabular-nums">{n}</span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
