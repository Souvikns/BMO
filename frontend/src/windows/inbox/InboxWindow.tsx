import { Events } from "@wailsio/runtime";
import { RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import { clockTime, nextFilter, shortAge } from "@/lib/inbox";
import * as Inbox from "../../../bindings/github.com/Souvikns/BMO/internal/app/inbox";
import { Sidebar, SidebarRail } from "./Sidebar";
import { move, refresh, setFilter, showView, useData, useNav } from "./store";
import { openOnGitHub, ThreadDetail, tabsFor } from "./ThreadDetail";
import { ThreadList } from "./ThreadList";

// Must match app.EventInboxChanged in Go.
const INBOX_CHANGED = "inbox:changed";

/** The main triage window: sidebar, thread list and thread detail (docs/ux-spec.md §6.3). */
export function InboxWindow() {
  const [sidebar, setSidebar] = useState(true);
  const [help, setHelp] = useState(false);

  useEffect(() => {
    void refresh();
    return Events.On(INBOX_CHANGED, () => void refresh());
  }, []);

  useInboxKeys({
    toggleSidebar: () => setSidebar((s) => !s),
    toggleHelp: () => setHelp((h) => !h),
    closeHelp: () => setHelp(false),
  });

  return (
    <div className="flex h-screen flex-col">
      <Header />
      <div className="flex min-h-0 flex-1">
        {sidebar ? (
          <Sidebar onCollapse={() => setSidebar(false)} />
        ) : (
          <SidebarRail onExpand={() => setSidebar(true)} />
        )}
        <ThreadList />
        <ThreadDetail />
      </div>
      {help && <KeyHelp onClose={() => setHelp(false)} />}
    </div>
  );
}

function Header() {
  const status = useData((s) => s.overview?.status);
  const error = useData((s) => s.error);
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 30_000);
    return () => clearInterval(id);
  }, []);

  let text = "Not synced yet";
  if (status?.syncing) text = status.repo ? `Syncing ${status.repo}…` : "Syncing…";
  else if (status && Date.parse(status.syncedAt) > 0) {
    const ago = shortAge(status.syncedAt, now);
    text = `Synced ${ago === "0m" ? "just now" : `${ago} ago`} · next ${clockTime(status.nextSync)}`;
  }
  const problem = status?.error || error;

  return (
    <header className="flex items-center gap-3 border-border border-b px-4 py-2 text-sm">
      <span className="min-w-0 flex-1 truncate text-destructive" title={problem}>
        {problem && `Sync problem: ${problem}`}
      </span>
      <span className="text-muted-foreground">{text}</span>
      <Button
        variant="ghost"
        size="sm"
        disabled={status?.syncing}
        onClick={() => void Inbox.SyncNow()}
      >
        <RefreshCw /> Sync now <Keycap>⌘R</Keycap>
      </Button>
    </header>
  );
}

interface KeyActions {
  toggleSidebar: () => void;
  toggleHelp: () => void;
  closeHelp: () => void;
}

/** The inbox keyboard map (docs/ux-spec.md §6.3). Read state with getState so the handler never goes stale. */
function useInboxKeys({ toggleSidebar, toggleHelp, closeHelp }: KeyActions) {
  useEffect(() => {
    let pendingG = false;
    function onKey(e: KeyboardEvent) {
      const target = e.target as HTMLElement;
      if (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || e.defaultPrevented) return;

      if (e.metaKey && e.key === "r") {
        e.preventDefault();
        void Inbox.SyncNow();
        return;
      }
      if (e.metaKey && e.key === "\\") {
        e.preventDefault();
        toggleSidebar();
        return;
      }
      if (e.metaKey || e.ctrlKey || e.altKey) return;

      if (pendingG) {
        pendingG = false;
        const view = { i: "ready", r: "replied", w: "waiting" }[e.key];
        if (view) {
          e.preventDefault();
          showView(useNav.getState().repo, view);
        }
        return;
      }

      if (e.key === "g") {
        pendingG = true;
        return;
      }
      const act = keyAction(e.key, { toggleHelp, closeHelp });
      if (act) {
        e.preventDefault();
        act();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [toggleSidebar, toggleHelp, closeHelp]);
}

/** Returns what a plain key does in the inbox, or undefined. */
function keyAction(
  key: string,
  { toggleHelp, closeHelp }: Pick<KeyActions, "toggleHelp" | "closeHelp">,
): (() => void) | undefined {
  const nav = useNav.getState();
  const detail = useData.getState().detail;
  const tabs = tabsFor(detail);
  const at = Math.max(0, tabs.indexOf(nav.tab));
  const tabBy = (d: number) => () =>
    useNav.setState({ tab: tabs[(at + d + tabs.length) % tabs.length] ?? "story" });
  switch (key) {
    case "j":
    case "ArrowDown":
      return () => move(1);
    case "k":
    case "ArrowUp":
      return () => move(-1);
    case "f":
      return () => setFilter(nextFilter(nav.filter));
    case "]":
      return tabBy(1);
    case "[":
      return tabBy(-1);
    case "o":
      return () => openOnGitHub(detail);
    case "?":
      return toggleHelp;
    case "Escape":
      return closeHelp;
  }
  return undefined;
}

const KEYS: [string, string][] = [
  ["j / k", "Next / previous thread"],
  ["f", "Cycle the filter tabs"],
  ["[ / ]", "Previous / next detail tab"],
  ["o", "Open on GitHub"],
  ["g then i / r / w", "Go to Ready / Authors replied / Waiting"],
  ["⌘R", "Sync now"],
  ["⌘\\", "Collapse the sidebar"],
  ["?", "Show or hide this list"],
];

function KeyHelp({ onClose }: { onClose: () => void }) {
  return (
    <div className="fixed inset-0 z-20 flex items-center justify-center bg-foreground/20">
      <div className="w-96 rounded-lg border border-border bg-card p-5 shadow-lg">
        <div className="mb-3 flex items-center justify-between">
          <p className="font-semibold">Keyboard</p>
          <Button variant="ghost" size="sm" onClick={onClose}>
            Close <Keycap>esc</Keycap>
          </Button>
        </div>
        <ul className="flex flex-col gap-1.5 text-sm">
          {KEYS.map(([k, what]) => (
            <li key={k} className="flex justify-between gap-4">
              <span className="text-muted-foreground">{what}</span>
              <span className="font-mono text-xs">{k}</span>
            </li>
          ))}
        </ul>
        <p className="mt-3 text-muted-foreground text-xs">
          Approve, edit, reject and snooze arrive with AI triage.
        </p>
      </div>
    </div>
  );
}
