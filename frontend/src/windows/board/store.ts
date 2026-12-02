import { create } from "zustand";
import type { BoardFilter, Sort } from "@/lib/board";
import * as Board from "../../../bindings/github.com/Souvikns/BMO/internal/app/board";
import type {
  Card,
  Contributors,
  Detail,
  Overview,
  ProposalView,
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
  page: "board" | "contributors";
  filter: BoardFilter;
  sort: Sort;
  open: CardKey | null; // the card whose sheet is open
  tab: Tab;
  unticked: Record<number, boolean>; // suggestions the user unticked, by proposal id
  editing: number | null; // the suggestion whose text is being edited
  draft: string;
  notice: string; // a short confirmation in the sheet's footer
  dialog: { kind: "column"; id: string } | { kind: "rules"; repo: string } | null;
}

/** UI state. */
export const useUI = create<UIState>(() => ({
  page: "board",
  filter: { repo: "", labels: [], view: "", showDone: false },
  sort: "waiting",
  open: null,
  tab: "triage",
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
  detail: Detail | null;
  contributors: Contributors | null;
  error: string;
}

/** Data loaded from Go; refreshed on every board:changed event. */
export const useData = create<DataState>(() => ({
  overview: null,
  cards: [],
  detail: null,
  contributors: null,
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
    if (useUI.getState().page === "contributors") {
      const [overview, contributors] = await Promise.all([Board.Overview(), Board.Contributors()]);
      useData.setState({ overview, contributors, error: "" });
    } else {
      const [overview, cards] = await Promise.all([Board.Overview(), Board.Cards()]);
      useData.setState({ overview, cards: cards ?? [], error: "" });
    }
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

/** Switches between the board and Contributors. */
export function showPage(page: UIState["page"]): void {
  useUI.setState({ page });
  void refresh();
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
    closeCard();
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
  const dryRun = useData.getState().overview?.dryRun ?? true;
  const github = ticked.some((p) => p.sendable);
  await act(
    async () => {
      for (const p of ticked) await Board.Decide(p.id, "approved", null);
    },
    `Approved ${ticked.length}.${github ? ` GitHub actions go in 10 s${dryRun ? " (dry run: logged, not sent)" : ""}; Undo takes them back.` : ""}`,
  );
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
