import { create } from "zustand";
import { type Filter, filterRows } from "@/lib/inbox";
import * as Inbox from "../../../bindings/github.com/Souvikns/BMO/internal/app/inbox";
import type {
  Detail,
  Overview,
  ProposalView,
  Row,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Action } from "../../../bindings/github.com/Souvikns/BMO/internal/proposal/models";

/** Detail tabs, in order. */
export const TABS = ["story", "issue", "changes", "people"] as const;
/** A detail tab id. */
export type Tab = (typeof TABS)[number];

/** A thread's identity. */
export interface ThreadKey {
  repo: string;
  anchor: number;
}

/** Where the user is: the sidebar selection, filter tab, selected thread and detail tab. */
interface NavState {
  repo: string; // "" = all repos
  view: string;
  filter: Filter;
  selected: ThreadKey | null;
  tab: Tab;
  expanded: Record<string, boolean>; // repos open in the sidebar
  action: number; // the focused proposal; -1 = the first one still pending
  editing: boolean; // the focused proposal's text is being edited
  draft: string; // the text being edited
  notice: string; // a short confirmation under the proposals
}

/** Navigation state. Changing the view or filter clears the selection. */
export const useNav = create<NavState>(() => ({
  repo: "",
  view: "untriaged",
  filter: "all",
  selected: null,
  tab: "story",
  expanded: {},
  action: -1,
  editing: false,
  draft: "",
  notice: "",
}));

/** What Go last returned. */
interface DataState {
  overview: Overview | null;
  rows: Row[];
  detail: Detail | null;
  error: string;
}

/** Data loaded from Go; refreshed on every inbox:changed event. */
export const useData = create<DataState>(() => ({
  overview: null,
  rows: [],
  detail: null,
  error: "",
}));

function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

// A sync emits several events in a row; refreshes that arrive while one is
// running collapse into a single follow-up.
let refreshing = false;
let again = false;

/** Reloads the overview and the current list, then the selected thread. */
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
  const { repo, view } = useNav.getState();
  try {
    const [overview, rows] = await Promise.all([Inbox.Overview(), Inbox.Threads(repo, view)]);
    useData.setState({ overview, rows: rows ?? [], error: "" });
    keepSelectionVisible();
    await loadDetail();
  } catch (err) {
    useData.setState({ error: message(err) });
  }
}

/** The rows the list shows under the current filter tab. */
export function visibleRows(): Row[] {
  return filterRows(useData.getState().rows, useNav.getState().filter);
}

/** Selects the first visible row when nothing visible is selected. */
function keepSelectionVisible(): void {
  const rows = visibleRows();
  const sel = useNav.getState().selected;
  if (sel && rows.some((r) => r.repo === sel.repo && r.anchor === sel.anchor)) return;
  const first = rows[0];
  useNav.setState({ selected: first ? { repo: first.repo, anchor: first.anchor } : null });
}

async function loadDetail(): Promise<void> {
  const sel = useNav.getState().selected;
  if (!sel) {
    useData.setState({ detail: null });
    return;
  }
  try {
    const detail = await Inbox.Thread(sel.repo, sel.anchor);
    const now = useNav.getState().selected;
    if (now?.repo === sel.repo && now.anchor === sel.anchor) useData.setState({ detail });
  } catch (err) {
    useData.setState({ detail: null, error: message(err) });
  }
}

/** Shows a view (for one repo, or all with repo ""). */
export function showView(repo: string, view: string): void {
  useNav.setState({ repo, view, selected: null });
  void refresh();
}

/** Switches the filter tab. */
export function setFilter(filter: Filter): void {
  useNav.setState({ filter });
  keepSelectionVisible();
  void loadDetail();
}

/** Selects a thread and loads its detail. */
export function select(key: ThreadKey): void {
  const prev = useNav.getState().selected;
  if (prev?.repo === key.repo && prev.anchor === key.anchor) return;
  useNav.setState({ selected: key, action: -1, editing: false, notice: "" });
  useData.setState({ detail: null });
  void loadDetail();
}

/** Moves the selection by delta rows in the visible list. */
export function move(delta: number): void {
  const rows = visibleRows();
  const sel = useNav.getState().selected;
  const i = rows.findIndex((r) => r.repo === sel?.repo && r.anchor === sel.anchor);
  const next = rows[Math.min(rows.length - 1, Math.max(0, i + delta))];
  if (next) select({ repo: next.repo, anchor: next.anchor });
}

/** The proposals the maintainer can decide on: all of them, unless the assessment is stale. */
export function proposals(detail: Detail | null): ProposalView[] {
  if (!detail?.assessment || detail.assessment.stale) return [];
  return detail.assessment.proposals ?? [];
}

/** The index of the focused proposal: the chosen one, or the first still pending. */
export function focusedIndex(detail: Detail | null, action: number): number {
  const ps = proposals(detail);
  if (ps.length === 0) return -1;
  if (action >= 0) return Math.min(action, ps.length - 1);
  return Math.max(
    0,
    ps.findIndex((p) => p.decision === "pending"),
  );
}

/** The focused proposal, or undefined. */
export function focused(): ProposalView | undefined {
  const detail = useData.getState().detail;
  return proposals(detail)[focusedIndex(detail, useNav.getState().action)];
}

/** Moves the focus among the proposals by delta. */
export function moveAction(delta: number): void {
  const detail = useData.getState().detail;
  const n = proposals(detail).length;
  if (n === 0) return;
  const at = focusedIndex(detail, useNav.getState().action);
  useNav.setState({ action: Math.min(n - 1, Math.max(0, at + delta)), editing: false });
}

/**
 * Records a decision on the focused proposal, then reloads. Approving an
 * action BMO sends starts the 10-second buffer; pending takes it back, or
 * undoes it on GitHub once it's sent.
 */
export async function decide(
  decision: "approved" | "rejected" | "edited" | "pending",
  edited?: Action,
): Promise<void> {
  const detail = useData.getState().detail;
  const at = focusedIndex(detail, useNav.getState().action);
  const p = proposals(detail)[at];
  if (!p) return;
  try {
    await Inbox.Decide(p.id, decision, edited ?? null);
    useNav.setState({
      editing: false,
      // Undo keeps the focus on the card; a decision moves on to the next pending one.
      action: decision === "pending" ? at : -1,
      notice: decisionNotice(p, decision, useData.getState().overview?.dryRun ?? true),
    });
    await refresh();
  } catch (err) {
    useNav.setState({ notice: message(err) });
  }
}

function decisionNotice(p: ProposalView, decision: string, dryRun: boolean): string {
  if (decision === "pending")
    return p.send?.state === "sent" ? "Undone on GitHub." : "Back to pending.";
  if (decision === "rejected") return "Rejected.";
  if (!p.sendable)
    return p.action.kind === "note"
      ? "Noted."
      : "Approved. BMO doesn't send this kind of action yet.";
  return dryRun
    ? "Sending in 10 s (dry run: logged, not sent). Press u to take it back."
    : "Sending in 10 s. Press u to take it back.";
}

/** Undoes a sent action on GitHub. */
export async function undoSend(sendID: number): Promise<void> {
  try {
    await Inbox.UndoSend(sendID);
    useNav.setState({ notice: "Undone on GitHub." });
    await refresh();
  } catch (err) {
    useNav.setState({ notice: message(err) });
  }
}

/** Sends a failed action again, after the buffer. */
export async function retrySend(sendID: number): Promise<void> {
  try {
    await Inbox.RetrySend(sendID);
    useNav.setState({ notice: "Retrying in 10 s." });
    await refresh();
  } catch (err) {
    useNav.setState({ notice: message(err) });
  }
}

/** Asks Go for a deep look at the thread, ahead of the queue. */
export async function deepLook(detail: Detail): Promise<void> {
  try {
    await Inbox.DeepLook(detail.repo, detail.anchor);
    useNav.setState({ notice: "Deep look queued." });
    await refresh();
  } catch (err) {
    useData.setState({ error: message(err) });
  }
}
