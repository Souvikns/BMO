import { create } from "zustand";
import type { BoardFilter, Sort } from "@/lib/board";
import type { PaneTab } from "@/lib/pane-tabs";
import { filterQueue, keepCursor, same, step } from "@/lib/queue";
import { sendableIDs } from "@/lib/review";
import * as Board from "../../../bindings/github.com/Souvikns/BMO/internal/app/board";
import type {
  Card,
  Contributors,
  Detail,
  Overview,
  ProposalView,
  QueueItem,
  StagedThread,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Column } from "../../../bindings/github.com/Souvikns/BMO/internal/board/models";
import type { Action } from "../../../bindings/github.com/Souvikns/BMO/internal/proposal/models";

/** Card sheet tabs, in order. */
export const TABS = ["triage", "story", "issue", "changes", "people"] as const;
/** A card sheet tab id. */
export type Tab = (typeof TABS)[number];

/** A thread's identity. */
export interface CardKey {
  repo: string;
  anchor: number;
}

/** Where the user is and what narrows the board. */
interface UIState {
  page: "queue" | "board" | "contributors";
  filter: BoardFilter; // the queue shares its repo filter
  search: string; // the queue's search box
  seen: Record<string, boolean>; // queue rows opened this session, by "repo#n"
  cursor: number; // the selected row's position in the queue, to land on when it leaves
  hinting: boolean; // the hint box for a deep look is open
  help: boolean; // the queue's key overlay is open
  review: boolean; // the review of approved changes is open
  lastApproved: { row: string; ids: number[] } | null; // the last approval, for U to take back
  open: CardKey | null; // the card whose sheet is open; in the queue, the selected row
  sort: Sort;
  tab: Tab;
  paneTab: PaneTab; // the queue pane's open tab
  unticked: Record<number, boolean>; // suggestions the user unticked, by proposal id
  editing: number | null; // the suggestion whose text is being edited
  draft: string;
  notice: string; // a short confirmation in the sheet's footer
  dialog: { kind: "column"; id: string } | { kind: "rules"; repo: string } | null;
}

/** UI state. */
export const useUI = create<UIState>(() => ({
  page: "queue",
  search: "",
  seen: {},
  cursor: 0,
  hinting: false,
  help: false,
  review: false,
  lastApproved: null,
  filter: { repo: "", labels: [], view: "", showDone: false },
  sort: "waiting",
  open: null,
  tab: "triage",
  paneTab: "triage",
  unticked: {},
  editing: null,
  draft: "",
  notice: "",
  dialog: null,
}));

/** What Go last returned. */
interface DataState {
  overview: Overview | null;
  cards: Card[];
  queue: QueueItem[];
  detail: Detail | null;
  contributors: Contributors | null;
  staged: StagedThread[]; // approved changes waiting for Send all
  error: string;
}

/** Data loaded from Go; refreshed on every board:changed event. */
export const useData = create<DataState>(() => ({
  overview: null,
  cards: [],
  queue: [],
  detail: null,
  contributors: null,
  staged: [],
  error: "",
}));

// Selectors must return the same value when nothing changed, or Zustand
// re-renders forever: use these instead of a fresh `?? []`.
const NO_COLUMNS: Column[] = [];
const NO_REPOS: string[] = [];

/** The board's columns, in order; stable while the overview is unchanged. */
export const useColumns = () => useData((s) => s.overview?.columns ?? NO_COLUMNS);

/** The watched repos; stable while the overview is unchanged. */
export const useRepos = () => useData((s) => s.overview?.repos ?? NO_REPOS);

/** The message of an error from Go. */
export function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

// A sync emits several events in a row; refreshes that arrive while one is
// running collapse into a single follow-up.
let refreshing = false;
let again = false;

/** Reloads the board (or Contributors), then the open card. */
export async function refresh(): Promise<void> {
  if (refreshing) {
    again = true;
    return;
  }
  refreshing = true;
  try {
    do {
      again = false;
      await load();
    } while (again);
  } finally {
    refreshing = false;
  }
}

async function load(): Promise<void> {
  try {
    const page = useUI.getState().page;
    const staged = Board.Staged();
    if (page === "queue") {
      const [overview, queue] = await Promise.all([Board.Overview(), Board.Queue()]);
      useData.setState({ overview, queue: queue ?? [], error: "" });
      followCursor();
    } else if (page === "contributors") {
      const [overview, contributors] = await Promise.all([Board.Overview(), Board.Contributors()]);
      useData.setState({ overview, contributors, error: "" });
    } else {
      const [overview, cards] = await Promise.all([Board.Overview(), Board.Cards()]);
      useData.setState({ overview, cards: cards ?? [], error: "" });
    }
    useData.setState({ staged: (await staged) ?? [] });
    await loadDetail();
  } catch (err) {
    useData.setState({ error: message(err) });
  }
}

async function loadDetail(): Promise<void> {
  const open = useUI.getState().open;
  if (!open) {
    useData.setState({ detail: null });
    return;
  }
  try {
    const detail = await Board.Thread(open.repo, open.anchor);
    const now = useUI.getState().open;
    if (now?.repo === open.repo && now.anchor === open.anchor) useData.setState({ detail });
  } catch (err) {
    useUI.setState({ open: null });
    useData.setState({ detail: null, error: message(err) });
  }
}

/** Switches between the queue, the board and Contributors. */
export function showPage(page: UIState["page"]): void {
  useUI.setState({ page, open: null });
  useData.setState({ detail: null });
  void refresh();
}

/** The queue as shown: narrowed by the repo filter and the search. */
export function shownQueue(): QueueItem[] {
  const { filter, search } = useUI.getState();
  return filterQueue(useData.getState().queue, filter.repo, search);
}

/**
 * Keeps the queue's cursor on its row, or on the row that took its place
 * when it left the queue (approved, dismissed, moved on, filtered out).
 * With nothing selected it opens the first row, so the pane is never empty.
 */
export function followCursor(): void {
  const { open, cursor } = useUI.getState();
  const next = keepCursor(shownQueue(), open, cursor);
  if ((next || open) && !same(next, open)) select(next);
}

/** Selects a queue row (null clears it) and loads its thread. */
export function select(item: CardKey | null): void {
  const shown = shownQueue();
  const cursor = item
    ? Math.max(
        0,
        shown.findIndex((i) => same(i, item)),
      )
    : 0;
  const key = item ? { repo: item.repo, anchor: item.anchor } : null;
  const changed = !same(key, useUI.getState().open);
  useUI.setState({
    open: key,
    cursor,
    ...(key ? { seen: { ...useUI.getState().seen, [`${key.repo}#${key.anchor}`]: true } } : {}),
    ...(changed
      ? {
          tab: "triage" as Tab,
          paneTab: "triage" as PaneTab,
          unticked: {},
          editing: null,
          notice: "",
          hinting: false,
        }
      : {}),
  });
  if (changed) {
    useData.setState({ detail: null });
    void loadDetail();
  }
}

/** Moves the queue's cursor by delta rows. */
export function moveCursor(delta: number): void {
  select(step(shownQueue(), useUI.getState().open, delta));
}

/** Moves on to the next row without deciding anything; the item stays. */
export function skip(): void {
  const { open } = useUI.getState();
  const shown = shownQueue();
  const at = shown.findIndex((i) => same(i, open));
  if (at < shown.length - 1) select(shown[at + 1] ?? null);
  else useUI.setState({ notice: "That was the last one." });
}

/** Opens a card's sheet. */
export function openCard(key: CardKey): void {
  useUI.setState({
    open: key,
    tab: "triage",
    unticked: {},
    editing: null,
    notice: "",
    page: "board",
  });
  useData.setState({ detail: null });
  void refresh();
}

/** Closes the sheet. */
export function closeCard(): void {
  useUI.setState({ open: null, editing: null });
  useData.setState({ detail: null });
}

/** Runs a Go call, shows err or ok in the sheet's notice, then reloads. */
async function act(call: () => Promise<unknown>, ok: string): Promise<void> {
  try {
    await call();
    useUI.setState({ notice: ok });
  } catch (err) {
    useUI.setState({ notice: message(err) });
  }
  await refresh();
}

/** Moves a card to a column ("" lets BMO place it again). Board only. */
export async function moveCard(key: CardKey, column: string): Promise<void> {
  try {
    await Board.MoveCard(key.repo, key.anchor, column);
  } catch (err) {
    useData.setState({ error: message(err) });
  }
  await refresh();
}

/** Hides a card until its thread changes. */
export async function dismiss(key: CardKey): Promise<void> {
  try {
    await Board.Dismiss(key.repo, key.anchor);
    // In the queue the cursor stays put; the reload lands it on the next row.
    if (useUI.getState().page !== "queue") closeCard();
  } catch (err) {
    useData.setState({ error: message(err) });
  }
  await refresh();
}

/** The suggestions in the open sheet that can still be decided: undecided, not notes. */
export function openSuggestions(detail: Detail | null): ProposalView[] {
  const a = detail?.assessment;
  if (!a || a.stale) return [];
  return (a.proposals ?? []).filter((p) => p.action.kind !== "note");
}

/** Approves every ticked, undecided suggestion. GitHub actions wait 10 s. */
export async function approveTicked(): Promise<void> {
  const { unticked } = useUI.getState();
  const ticked = openSuggestions(useData.getState().detail).filter(
    (p) => p.decision === "pending" && !unticked[p.id],
  );
  const github = ticked.some((p) => p.sendable);
  await act(
    async () => {
      for (const p of ticked) await Board.Decide(p.id, "approved", null);
    },
    `Approved ${ticked.length}.${github ? " Nothing is sent until you review it and press Send all." : ""}`,
  );
}

/**
 * Approves the selected queue row's ticked suggestions and moves on. They
 * wait for Send all; the row stays, marked, until they're sent.
 */
export async function approveAndNext(): Promise<void> {
  const { unticked, open } = useUI.getState();
  const detail = useData.getState().detail;
  if (!open || !detail || !same(detail, open)) return;
  if (detail.assessment?.stale) {
    useUI.setState({ notice: "Changed since BMO read it: wait for the new read." });
    return;
  }
  const ticked = openSuggestions(detail).filter((p) => p.decision === "pending" && !unticked[p.id]);
  if (ticked.length === 0) {
    useUI.setState({ notice: "Nothing ticked: S skips, D dismisses." });
    return;
  }
  try {
    for (const p of ticked) await Board.Decide(p.id, "approved", null);
  } catch (err) {
    useUI.setState({ notice: message(err) });
    await refresh();
    return;
  }
  const github = ticked.some((p) => p.sendable);
  const row = `${open.repo}#${open.anchor}`;
  useUI.setState({ lastApproved: { row, ids: ticked.map((p) => p.id) } });
  skip();
  useUI.setState({
    notice: `Approved ${ticked.length}.${github ? " R reviews and sends · U takes it back." : ""}`,
  });
  await refresh();
}

/** Takes back the last queue approval: staged changes go back to pending, sent ones are undone. */
export async function undoLast(): Promise<void> {
  const last = useUI.getState().lastApproved;
  if (!last) {
    useUI.setState({ notice: "Nothing to undo." });
    return;
  }
  useUI.setState({ lastApproved: null });
  await act(async () => {
    for (const id of last.ids) await Board.Decide(id, "pending", null);
  }, "Taken back.");
}

/** Rejects every ticked, undecided suggestion. */
export async function rejectTicked(): Promise<void> {
  const { unticked } = useUI.getState();
  const ticked = openSuggestions(useData.getState().detail).filter(
    (p) => p.decision === "pending" && !unticked[p.id],
  );
  await act(async () => {
    for (const p of ticked) await Board.Decide(p.id, "rejected", null);
  }, `Rejected ${ticked.length}.`);
}

/** Decides one suggestion. Pending takes it back, or undoes it on GitHub once sent. */
export async function decide(
  p: ProposalView,
  decision: "approved" | "rejected" | "edited" | "pending",
  edited?: Action,
): Promise<void> {
  useUI.setState({ editing: null });
  const undo = p.send?.state === "sent" ? "Undone on GitHub." : "Back to undecided.";
  const word = {
    approved: "Approved.",
    rejected: "Rejected.",
    edited: "Saved and approved.",
    pending: undo,
  }[decision];
  await act(() => Board.Decide(p.id, decision, edited ?? null), word);
}

/** Sends every approved change of a thread that hasn't changed, behind the 10 s buffer. */
export async function sendAll(): Promise<void> {
  const ids = sendableIDs(useData.getState().staged);
  if (ids.length === 0) {
    useUI.setState({ notice: "Nothing to send." });
    return;
  }
  const dryRun = useData.getState().overview?.dryRun ?? true;
  try {
    const n = await Board.SendApproved(ids);
    useUI.setState({
      review: false,
      lastApproved: null,
      notice: `Sending ${n} in 10 s${dryRun ? " (dry run: logged, not sent)" : ""}. Undo is in each thread.`,
    });
  } catch (err) {
    useUI.setState({ notice: message(err) });
  }
  await refresh();
}

/** Takes approved changes back to pending suggestions. */
export function unstage(ids: number[]): Promise<void> {
  return act(async () => {
    for (const id of ids) await Board.Decide(id, "pending", null);
  }, "Back on your Desk.");
}

/** Saves an edit to an approved change; it stays approved. */
export function editStaged(id: number, edited: Action): Promise<void> {
  return act(() => Board.Decide(id, "edited", edited), "Saved.");
}

/** Undoes a sent action on GitHub. */
export function undoSend(sendID: number): Promise<void> {
  return act(() => Board.UndoSend(sendID), "Undone on GitHub.");
}

/** Sends a failed action again, after the buffer. */
export function retrySend(sendID: number): Promise<void> {
  return act(() => Board.RetrySend(sendID), "Retrying in 10 s.");
}

/** Asks for a deep look at the open card, with an optional hint for the model. */
export function deepLook(detail: Detail, hint: string): Promise<void> {
  return act(
    () => Board.DeepLook(detail.repo, detail.anchor, hint),
    hint ? "Re-running with your hint." : "Deep look queued.",
  );
}
