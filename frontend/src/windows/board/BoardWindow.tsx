import { Events } from "@wailsio/runtime";
import { cn } from "cn";
import { RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import { clockTime, shortAge } from "@/lib/format";
import * as Board from "../../../bindings/github.com/Souvikns/BMO/internal/app/board";
import type { Overview } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { BoardView } from "./BoardView";
import { ColumnDialog } from "./ColumnDialog";
import { ContributorsView } from "./ContributorsView";
import { QueueView } from "./QueueView";
import { ReviewOverlay, ReviewPill } from "./Review";
import { RulesDialog } from "./RulesDialog";
import { Sheet } from "./Sheet";
import { refresh, showPage, useData, useUI } from "./store";
import { UpdateDialog } from "./UpdateDialog";

// Must match app.EventBoardChanged in Go.
const BOARD_CHANGED = "board:changed";
// Must match app.EventBoardFocus in Go.
const BOARD_FOCUS = "board:focus";

/**
 * The main window: the triage board and Contributors
 * (docs/specs/2026-12-02-board-design.md). Mouse first: the only shortcut is
 * ⌘R to sync; a new keymap comes later.
 */
export function BoardWindow() {
  const page = useUI((s) => s.page);
  const open = useUI((s) => s.open);
  const dialog = useUI((s) => s.dialog);

  useEffect(() => {
    void refresh();
    return Events.On(BOARD_CHANGED, () => void refresh());
  }, []);

  useEffect(
    () =>
      Events.On(BOARD_FOCUS, (e: { data: { repo: string; column: string } }) =>
        focusBoard(e.data.repo, e.data.column),
      ),
    [],
  );

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.metaKey && e.key === "r") {
        e.preventDefault();
        void Board.SyncNow();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    <div className="flex h-screen flex-col">
      <Header />
      <main className="relative min-h-0 flex-1">
        {page === "queue" && <QueueView />}
        {page === "board" && <BoardView />}
        {page === "contributors" && <ContributorsView />}
        {page === "board" && open && <Sheet />}
      </main>
      {dialog?.kind === "column" && <ColumnDialog id={dialog.id} />}
      {dialog?.kind === "rules" && <RulesDialog repo={dialog.repo} />}
      {page !== "contributors" && <ReviewPill />}
      <ReviewOverlay />
      <UpdateDialog />
    </div>
  );
}

/** Narrows the board to repo ("" for all) and scrolls column into view, as the tray asks. */
function focusBoard(repo: string, column: string): void {
  useUI.setState((s) => ({ page: "board", open: null, filter: { ...s.filter, repo } }));
  void refresh();
  if (!column) return;
  // Wait a frame so the board is rendered before scrolling to the lane.
  requestAnimationFrame(() =>
    document
      .querySelector(`[data-column="${CSS.escape(column)}"]`)
      ?.scrollIntoView({ behavior: "smooth", inline: "start", block: "nearest" }),
  );
}

const PAGE_NAMES = { queue: "Desk", board: "Board", contributors: "Contributors" } as const;

function Header() {
  const page = useUI((s) => s.page);
  const status = useData((s) => s.overview?.status);
  const dryRun = useData((s) => s.overview?.dryRun ?? false);
  const error = useData((s) => s.error);
  const [now, setNow] = useState(() => new Date());
  const [showProblem, setShowProblem] = useState(false);
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 30_000);
    return () => clearInterval(id);
  }, []);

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

  return (
    <div className="border-border border-b">
      <header className="titlebar flex h-11 items-center gap-4 pr-3 pl-20 text-sm">
        <span className="font-semibold">BMO</span>
        <nav className="flex gap-1">
          {(["queue", "board", "contributors"] as const).map((p) => (
            <button
              key={p}
              type="button"
              onClick={() => showPage(p)}
              className={cn(
                "rounded-md px-2.5 py-1",
                page === p ? "bg-primary/10 font-medium text-primary" : "hover:bg-muted",
              )}
            >
              {PAGE_NAMES[p]}
            </button>
          ))}
        </nav>
        <span className="min-w-0 flex-1 truncate text-center text-muted-foreground">
          {triageText(status)}
        </span>
        {problem && (
          <button
            type="button"
            onClick={() => setShowProblem((v) => !v)}
            className="max-w-64 truncate text-destructive hover:underline"
          >
            Problem: {problem}
          </button>
        )}
        {dryRun && (
          <span
            title="Development build: approved actions are logged, not sent to GitHub. Run BMO_SEND=1 task dev to send."
            className="shrink-0 rounded-full border border-attention/40 bg-attention-soft px-2 py-0.5 text-attention text-xs"
          >
            Dry run
          </span>
        )}
        <span className="shrink-0 text-muted-foreground">{text}</span>
        <Button
          variant="ghost"
          size="xs"
          disabled={status?.syncing}
          onClick={() => void Board.SyncNow()}
        >
          <RefreshCw /> Sync now <Keycap>⌘R</Keycap>
        </Button>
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

/** The triage progress: quick pass, deep look, queue, or why triage stopped. */
function triageText(status: Overview["status"] | undefined): string {
  if (!status) return "";
  const parts: string[] = [];
  if (status.quickTotal > 0) parts.push(`BMO is reading ${status.quickDone}/${status.quickTotal}`);
  if (status.triaging) parts.push(`Deep look at ${status.triaging}…`);
  if (status.deepQueued > 0) parts.push(`${status.deepQueued} deep looks queued`);
  if (status.triageNote) parts.push(status.triageNote);
  return parts.join(" · ");
}
