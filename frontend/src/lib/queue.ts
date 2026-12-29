import type { QueueItem } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";

/** The queue's groups in order, with their headings (docs/specs/2026-12-29-queue-design.md). */
export const GROUPS = [
  { id: "2m", label: "2 min" },
  { id: "15m", label: "15 min" },
  { id: "1h", label: "1 h" },
  { id: "big", label: "Big" },
  { id: "unread", label: "Not read yet" },
] as const;

/** A thread's identity. */
export interface Key {
  repo: string;
  anchor: number;
}

/** A group heading and its items, in queue order. */
export interface Section {
  id: string;
  label: string;
  items: QueueItem[];
}

/** Splits the queue (already in order from Go) into its non-empty groups. */
export function sections(items: QueueItem[]): Section[] {
  return GROUPS.map((g) => ({ ...g, items: items.filter((i) => i.group === g.id) })).filter(
    (s) => s.items.length > 0,
  );
}

/** Narrows the queue to one repo ("" for all) and a search on title or number. */
export function filterQueue(items: QueueItem[], repo: string, search: string): QueueItem[] {
  const q = search.trim().toLowerCase().replace(/^#/, "");
  return items.filter(
    (i) =>
      (!repo || i.repo === repo) &&
      (!q || i.title.toLowerCase().includes(q) || String(i.anchor).startsWith(q)),
  );
}

/** The short name a row shows: "cli#1852" for asyncapi/cli#1852. */
export function shortRef(i: Key): string {
  return `${i.repo.split("/").pop() ?? i.repo}#${i.anchor}`;
}

/** Whether two keys name the same thread. */
export function same(a: Key | null, b: Key | null): boolean {
  return !!a && !!b && a.repo === b.repo && a.anchor === b.anchor;
}

/** The item delta rows away from current, clamped to the ends; the first item when nothing is selected. */
export function step(items: QueueItem[], current: Key | null, delta: number): QueueItem | null {
  if (items.length === 0) return null;
  const at = items.findIndex((i) => same(i, current));
  if (at < 0) return items[0] ?? null;
  return items[Math.min(items.length - 1, Math.max(0, at + delta))] ?? null;
}

/**
 * Where the cursor goes after the queue reloads: it stays on its item, or,
 * when that item left the queue, moves to the one now at its old position.
 */
export function keepCursor(
  items: QueueItem[],
  current: Key | null,
  index: number,
): QueueItem | null {
  if (items.length === 0) return null;
  return items.find((i) => same(i, current)) ?? items[Math.min(index, items.length - 1)] ?? null;
}

/** The focus header: "12 of 87 · 31 quick wins left". */
export function progress(items: QueueItem[], current: Key | null): string {
  const at = items.findIndex((i) => same(i, current));
  const quick = items.filter((i) => i.group === "2m").length;
  const where = at < 0 ? `${items.length} to go` : `${at + 1} of ${items.length}`;
  return `${where} · ${quick} quick ${quick === 1 ? "win" : "wins"} left`;
}
