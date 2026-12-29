import type { Detail } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { bugLines } from "./flow";

/** The queue pane's tabs, in order (docs/specs/2026-12-30-thread-flow-design.md §5). */
export const PANE_TABS = ["triage", "checks", "conversation", "activity"] as const;
/** A queue pane tab id. */
export type PaneTab = (typeof PANE_TABS)[number];

/** The tabs a thread has: Checks only once BMO wrote bug checks or PR reviews. */
export function paneTabsFor(d: Pick<Detail, "assessment">): PaneTab[] {
  return PANE_TABS.filter((t) => t !== "checks" || hasChecks(d));
}

function hasChecks(d: Pick<Detail, "assessment">): boolean {
  const a = d.assessment;
  if (a?.outcome !== "ok") return false;
  return a.bug != null || (a.prReviews ?? []).length > 0;
}

/** Whether the Checks tab needs a look: a bug check came back no. */
export function checksFlagged(d: Pick<Detail, "assessment">): boolean {
  const a = d.assessment;
  if (!a?.bug || a.outcome !== "ok") return false;
  return bugLines(a.bug, a).some((l) => l.state === "no");
}

/** The tab delta steps away from current, stopping at the ends. */
export function stepTab(tabs: PaneTab[], current: PaneTab, delta: number): PaneTab {
  const at = Math.max(0, tabs.indexOf(current));
  const next = Math.min(tabs.length - 1, Math.max(0, at + delta));
  return tabs[next] ?? current;
}
