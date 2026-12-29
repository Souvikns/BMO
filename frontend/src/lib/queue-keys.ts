/** What a key does in the queue (docs/specs/2026-12-29-queue-design.md §3). */
export type QueueAction =
  | { kind: "move"; delta: number }
  | { kind: "tick"; n: number }
  | { kind: "tab"; delta: number }
  | {
      kind:
        | "back"
        | "clearSearch"
        | "approve"
        | "edit"
        | "skip"
        | "dismiss"
        | "open"
        | "hint"
        | "undo"
        | "search"
        | "review"
        | "help";
    };

/** A key press, as the handler sees it. */
export interface KeyPress {
  key: string;
  meta: boolean; // ⌘ or Ctrl: left to the window and the browser
  alt: boolean;
  typing: boolean; // focus is in a text field
}

/** Where the queue is. */
export interface QueueMode {
  search: string;
  help: boolean; // the key overlay is open
  writing: boolean; // a reply is being edited or a hint typed
  review: boolean; // the review of approved changes is open: it has its own keys
}

const letters: Record<string, QueueAction> = {
  j: { kind: "move", delta: 1 },
  k: { kind: "move", delta: -1 },
  ArrowDown: { kind: "move", delta: 1 },
  ArrowUp: { kind: "move", delta: -1 },
  "[": { kind: "tab", delta: -1 },
  "]": { kind: "tab", delta: 1 },
  a: { kind: "approve" },
  e: { kind: "edit" },
  s: { kind: "skip" },
  d: { kind: "dismiss" },
  o: { kind: "open" },
  h: { kind: "hint" },
  u: { kind: "undo" },
  "/": { kind: "search" },
  r: { kind: "review" },
  "?": { kind: "help" },
};

/** Maps a key press to a queue action, or null when the queue leaves it alone. */
export function queueKey(k: KeyPress, m: QueueMode): QueueAction | null {
  if (k.meta || k.alt || m.review) return null;
  if (k.key === "Escape") {
    if (m.help || m.writing) return { kind: "back" };
    if (m.search) return { kind: "clearSearch" };
    return null;
  }
  // Typing a reply, a hint or a search: every other key is text.
  if (k.typing) return null;
  if (/^[1-9]$/.test(k.key)) return { kind: "tick", n: Number(k.key) };
  return letters[k.key] ?? null;
}

/** The keys, for the ? overlay. */
export const KEY_HELP: [string, string][] = [
  ["J / K, ↓ / ↑", "Next / previous"],
  ["[ / ]", "Previous / next tab"],
  ["Esc", "Close · cancel · clear the search"],
  ["1–9", "Tick or untick a suggestion"],
  ["A", "Approve the ticked suggestions"],
  ["E", "Edit the reply (⌘⏎ saves and approves)"],
  ["S", "Skip: move on, it stays"],
  ["D", "Dismiss until the thread changes"],
  ["O", "Open on GitHub"],
  ["H", "Deep look with a hint"],
  ["U", "Take back the last approval"],
  ["R", "Review approved changes, then Send all (⌘⏎)"],
  ["/ · ⌘R · ?", "Search · sync · these keys"],
];
