import { create } from "zustand";
import { type Filter, filterRows } from "@/lib/inbox";
import * as Inbox from "../../../bindings/github.com/Souvikns/BMO/internal/app/inbox";
import type {
  Detail,
  Overview,
  Row,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";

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
}

/** Navigation state. Changing the view or filter clears the selection. */
export const useNav = create<NavState>(() => ({
  repo: "",
  view: "untriaged",
  filter: "all",
  selected: null,
  tab: "story",
  expanded: {},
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
  useNav.setState({ selected: key });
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
