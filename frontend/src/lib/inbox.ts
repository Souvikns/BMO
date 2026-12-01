import type { Row } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Event } from "../../bindings/github.com/Souvikns/BMO/internal/thread/models";

/** Sidebar views, in order, with the names people see (docs/ux-spec.md §5). */
export const VIEWS = [
  { id: "judgment", label: "Needs your judgment" },
  { id: "ready", label: "Ready to approve" },
  { id: "replied", label: "Authors replied" },
  { id: "waiting", label: "Waiting on authors" },
  { id: "done", label: "Done today" },
] as const;

/** Views that appear only when they hold something. */
export const OPTIONAL_VIEWS = [
  { id: "untriaged", label: "Not triaged yet" },
  { id: "snoozed", label: "Snoozed" },
] as const;

/** Returns the sidebar label for a view id. */
export function viewLabel(id: string): string {
  return [...VIEWS, ...OPTIONAL_VIEWS].find((v) => v.id === id)?.label ?? id;
}

/** The list's filter tabs. */
export const FILTERS = [
  { id: "all", label: "All" },
  { id: "issue+pr", label: "Issue + PR" },
  { id: "issue", label: "Issue" },
  { id: "rogue", label: "Rogue PR" },
] as const;

/** A filter tab id. */
export type Filter = (typeof FILTERS)[number]["id"];

/** Returns the rows a filter tab shows. */
export function filterRows(rows: Row[], filter: Filter): Row[] {
  return filter === "all" ? rows : rows.filter((r) => r.filter === filter);
}

/** Returns how many rows each filter tab would show. */
export function filterCounts(rows: Row[]): Record<Filter, number> {
  const counts: Record<Filter, number> = { all: rows.length, "issue+pr": 0, issue: 0, rogue: 0 };
  for (const r of rows) {
    if (r.filter === "issue+pr" || r.filter === "issue" || r.filter === "rogue") counts[r.filter]++;
  }
  return counts;
}

/** Returns the filter after f, wrapping around. */
export function nextFilter(f: Filter): Filter {
  const i = FILTERS.findIndex((x) => x.id === f);
  return FILTERS[(i + 1) % FILTERS.length]?.id ?? "all";
}

/** Formats an age compactly: "5m", "3h", "2d", "4mo". */
export function shortAge(iso: string, now: Date): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t) || t <= 0) return "";
  const mins = Math.max(0, Math.floor((now.getTime() - t) / 60_000));
  if (mins < 60) return `${mins}m`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d`;
  if (days < 365) return `${Math.floor(days / 30)}mo`;
  return `${Math.floor(days / 365)}y`;
}

/** Formats a date like "Nov 28". */
export function shortDate(iso: string): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "";
  return new Date(t).toLocaleDateString("en-US", { month: "short", day: "numeric" });
}

/** Formats a clock time like "12:32". */
export function clockTime(iso: string): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t) || t <= 0) return "";
  return new Date(t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
}

/** A story entry, or a run of bot events folded into one line. */
export type StoryEntry = { kind: "event"; event: Event } | { kind: "bots"; events: Event[] };

/** Folds consecutive bot events into one collapsible entry. */
export function foldBots(events: Event[]): StoryEntry[] {
  const out: StoryEntry[] = [];
  for (const e of events) {
    const last = out[out.length - 1];
    if (e.isBot && e.kind !== "opened") {
      if (last?.kind === "bots") last.events.push(e);
      else out.push({ kind: "bots", events: [e] });
    } else {
      out.push({ kind: "event", event: e });
    }
  }
  return out;
}

/** Says what happened in an event, after the actor's name. */
export function describeEvent(e: Event, isPR: (n: number) => boolean): string {
  const what = isPR(e.number) ? `PR #${e.number}` : "the issue";
  switch (e.kind) {
    case "opened":
      return `opened ${isPR(e.number) ? `PR #${e.number}` : `issue #${e.number}`}`;
    case "commented":
      return isPR(e.number) ? `commented on PR #${e.number}` : "commented";
    case "reviewed":
      return `${reviewWord(e.detail)} PR #${e.number}`;
    case "labeled":
      return `added ${e.detail} to ${what}`;
    case "unlabeled":
      return `removed ${e.detail} from ${what}`;
    case "assigned":
      return `assigned @${e.detail} to ${what}`;
    case "unassigned":
      return `unassigned @${e.detail} from ${what}`;
    case "cross-referenced":
      return e.ref
        ? `mentioned this in ${e.ref.isPR ? "PR" : "issue"} ${e.ref.repo}#${e.ref.number}`
        : "mentioned this";
    case "connected":
      return `linked a PR to ${what}`;
    case "disconnected":
      return `unlinked a PR from ${what}`;
    case "closed":
      return `closed ${what}`;
    case "reopened":
      return `reopened ${what}`;
    case "merged":
      return `merged PR #${e.number}`;
    case "renamed":
      return `renamed ${what} to “${e.detail}”`;
    case "review_requested":
      return `requested review from @${e.detail}`;
    case "ready_for_review":
      return `marked PR #${e.number} ready for review`;
    case "convert_to_draft":
      return `turned PR #${e.number} back into a draft`;
    default:
      return e.kind;
  }
}

function reviewWord(state: string): string {
  switch (state) {
    case "approved":
      return "approved";
    case "changes_requested":
      return "requested changes on";
    default:
      return "reviewed";
  }
}
