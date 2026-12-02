import { Events } from "@wailsio/runtime";
import { RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import { clockTime, nextFilter, shortAge } from "@/lib/inbox";
import { editableText } from "@/lib/proposals";
import { inFlight } from "@/lib/sends";
import * as Inbox from "../../../bindings/github.com/Souvikns/BMO/internal/app/inbox";
import type {
  Detail,
  Overview,
  ProposalView,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { Sidebar, SidebarRail } from "./Sidebar";
import {
  decide,
  deepLook,
  focused,
  focusedIndex,
  move,
  moveAction,
  proposals,
  refresh,
  retrySend,
  setFilter,
  showView,
  useData,
  useNav,
} from "./store";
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
  const dryRun = useData((s) => s.overview?.dryRun ?? false);
  const error = useData((s) => s.error);
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 30_000);
    return () => clearInterval(id);
  }, []);

  const [showProblem, setShowProblem] = useState(false);

  let text = "Not synced yet";
  if (status?.syncing) {
    const what = status.repo
      ? `${status.repo}${status.syncItem > 0 ? `#${status.syncItem}` : ""}`
      : "";
    text = what ? `Syncing ${what}` : "Syncing…";
    if (status.syncTotal > 0) text += ` (${status.syncDone}/${status.syncTotal})`;
  } else if (status && Date.parse(status.syncedAt) > 0) {
    const ago = shortAge(status.syncedAt, now);
    text = `Synced ${ago === "0m" ? "just now" : `${ago} ago`}`;
    if (Date.parse(status.nextSync) > 0) text += ` · next ${clockTime(status.nextSync)}`;
  }
  const problem = status?.error || error;
  const triage = triageText(status);

  return (
    <div className="border-border border-b">
      <header className="titlebar grid h-9 grid-cols-[1fr_auto_1fr] items-center gap-3 pr-3 pl-20 text-sm">
        {problem ? (
          <button
            type="button"
            onClick={() => setShowProblem((v) => !v)}
            className="min-w-0 truncate text-left text-destructive hover:underline"
          >
            Sync problem: {problem}
          </button>
        ) : (
          <span />
        )}
        <span className="whitespace-nowrap text-muted-foreground">{triage}</span>
        <div className="flex min-w-0 items-center justify-end gap-3">
          {dryRun && (
            <span
              title="Development build: approved actions are logged, not sent to GitHub. Run BMO_SEND=1 task dev to send."
              className="shrink-0 rounded-full border border-attention/40 bg-attention-soft px-2 py-0.5 text-attention text-xs"
            >
              Dry run
            </span>
          )}
          <span className="truncate text-muted-foreground">{text}</span>
          <Button
            variant="ghost"
            size="xs"
            disabled={status?.syncing}
            onClick={() => void Inbox.SyncNow()}
          >
            <RefreshCw /> Sync now <Keycap>⌘R</Keycap>
          </Button>
        </div>
      </header>
      {problem && showProblem && (
        <div className="flex items-start justify-between gap-3 border-destructive/30 border-t bg-destructive/5 px-4 py-2 text-destructive text-xs">
          <p className="select-text whitespace-pre-wrap break-words font-mono">{problem}</p>
          <Button variant="ghost" size="xs" onClick={() => setShowProblem(false)}>
            Hide
          </Button>
        </div>
      )}
    </div>
  );
}

/** The triage progress for the header: quick pass, deep look, queue, or why triage stopped. */
function triageText(status: Overview["status"] | undefined): string {
  if (!status) return "";
  const parts: string[] = [];
  if (status.quickTotal > 0) parts.push(`Quick ${status.quickDone}/${status.quickTotal}`);
  if (status.triaging) parts.push(`Deep look at ${status.triaging}…`);
  if (status.deepQueued > 0) parts.push(`Deep ${status.deepQueued} queued`);
  if (status.triageNote) parts.push(status.triageNote);
  return parts.join(" · ");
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
    case "a":
      return focusedIs(
        (p) => decidable(p) && (p.decision === "pending" || p.decision === "rejected"),
      )
        ? () => void decide("approved")
        : undefined;
    case "x":
      return focusedIs((p) => decidable(p) && p.decision !== "rejected")
        ? () => void decide("rejected")
        : undefined;
    case "d":
      return detail ? () => void deepLook(detail) : undefined;
    case "u":
      return focusedIs(
        (p) =>
          p.decision !== "pending" && p.send?.state !== "sending" && p.send?.state !== "undoing",
      )
        ? () => void decide("pending")
        : undefined;
    case "r": {
      const send = focused()?.send;
      return send?.state === "failed" ? () => void retrySend(send.id) : undefined;
    }
    case "e":
      return focusedIs(decidable) ? editFocused(detail) : undefined;
    case "J":
      return () => moveAction(1);
    case "K":
      return () => moveAction(-1);
    case "?":
      return toggleHelp;
    case "Escape":
      return closeHelp;
  }
  return undefined;
}

/** Reports whether a proposal is focused and passes ok. */
function focusedIs(ok: (p: ProposalView) => boolean): boolean {
  const p = focused();
  return p !== undefined && ok(p);
}

/** Whether a proposal can still be decided: its action isn't queued, sending or sent. */
function decidable(p: ProposalView): boolean {
  return !inFlight(p.send) && p.send?.state !== "queued";
}

/** Starts editing the focused proposal's text, when it has any. */
function editFocused(detail: Detail | null): (() => void) | undefined {
  const p = proposals(detail)[focusedIndex(detail, useNav.getState().action)];
  const text = p && editableText(p.edited ?? p.action);
  if (!text) return undefined;
  return () => useNav.setState({ editing: true, draft: text.value });
}

const KEYS: [string, string][] = [
  ["j / k", "Next / previous thread"],
  ["f", "Cycle the filter tabs"],
  ["[ / ]", "Previous / next detail tab"],
  ["o", "Open on GitHub"],
  ["⇧J / ⇧K", "Next / previous proposed action"],
  ["a / e / x", "Approve / edit / reject the focused action"],
  ["u", "Undo: take back inside 10 s, or undo on GitHub"],
  ["r", "Retry a failed send"],
  ["d", "Ask for a deep look (code, diffs, duplicates)"],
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
          Approved labels, comments and closes go to GitHub after 10 seconds. Notes never do.
        </p>
      </div>
    </div>
  );
}
