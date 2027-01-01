/** Asks the board window to show the update dialog; sent by the tray popover. */
export const UPDATE_SHOW = "update:show";

/** What a key press does in the update dialog. */
export type UpdateAction = "install" | "later" | "skip";

/** The update dialog's keymap: ⏎ installs, Esc is Later, ⌘⌫ skips the version. */
export function updateKey(e: { key: string; metaKey: boolean }): UpdateAction | null {
  if (e.key === "Enter" && !e.metaKey) return "install";
  if (e.key === "Escape") return "later";
  if (e.key === "Backspace" && e.metaKey) return "skip";
  return null;
}

/** The download line: "Downloading… 42%", or without a percent when the size is unknown. */
export function progressText(p: { written: number; total: number }): string {
  if (p.total <= 0) return "Downloading…";
  const pct = Math.min(100, Math.floor((p.written / p.total) * 100));
  return `Downloading… ${pct}%`;
}
