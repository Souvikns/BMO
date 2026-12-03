import type { Card } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Condition } from "../../bindings/github.com/Souvikns/BMO/internal/board/models";

/** Effort levels, quickest first, with the words a card shows. */
export const EFFORTS = [
  { id: "2m", label: "2 min" },
  { id: "15m", label: "15 min" },
  { id: "1h", label: "1 h" },
  { id: "big", label: "Big" },
] as const;

/** The words for an effort level. */
export function effortLabel(level: string): string {
  return EFFORTS.find((e) => e.id === level)?.label ?? level;
}

/** The board's sorts. */
export const SORTS = [
  { id: "quickest", label: "Quickest first" },
  { id: "waiting", label: "Waiting longest" },
  { id: "newest", label: "Newest" },
  { id: "activity", label: "Last activity" },
] as const;

/** A sort id. */
export type Sort = (typeof SORTS)[number]["id"];

/** The saved views, as Go names them (internal/board/views.go). */
export const VIEWS = [
  { id: "reviewable", label: "Reviewable, untouched" },
  { id: "approved", label: "Approved, not merged" },
  { id: "first-timers", label: "First-time contributors" },
  { id: "bots", label: "Bot PRs" },
  { id: "docs", label: "Docs only" },
] as const;

/** When the card started waiting: on you, on its author, or since it was opened. */
export function waitedSince(c: Card): string {
  return c.waiting?.since || c.waitingSince || c.createdAt;
}

const rank = (c: Card) => {
  const i = EFFORTS.findIndex((e) => e.id === c.effort?.level);
  return i < 0 ? EFFORTS.length : i;
};
const time = (iso: string) => Date.parse(iso) || 0;

/** Returns the cards in sort order, leaving the input alone. */
export function sortCards(cards: Card[], sort: Sort): Card[] {
  const out = [...cards];
  switch (sort) {
    case "quickest":
      return out.sort((a, b) => rank(a) - rank(b) || time(a.createdAt) - time(b.createdAt));
    case "waiting":
      return out.sort((a, b) => time(waitedSince(a)) - time(waitedSince(b)));
    case "newest":
      return out.sort((a, b) => time(b.createdAt) - time(a.createdAt));
    case "activity":
      return out.sort((a, b) => time(b.lastActivity) - time(a.lastActivity));
  }
  return out;
}

/** What narrows the board. */
export interface BoardFilter {
  repo: string; // "" = all repos
  labels: string[]; // match any
  view: string; // a saved view, "" = none
  showDone: boolean;
}

/** Returns the cards the filter lets through. */
export function filterCards(cards: Card[], f: BoardFilter): Card[] {
  const wanted = f.labels.map((l) => l.toLowerCase());
  return cards.filter(
    (c) =>
      (f.showDone || c.column !== "done") &&
      (!f.repo || c.repo === f.repo) &&
      (wanted.length === 0 || (c.labels ?? []).some((l) => wanted.includes(l.toLowerCase()))) &&
      (!f.view || (c.views ?? []).includes(f.view)),
  );
}

/** The fields a column condition can test, with their ops and value choices. */
export const FIELDS: {
  id: string;
  label: string;
  ops: { id: string; label: string }[];
  values?: { id: string; label: string }[];
  number?: boolean;
}[] = [
  {
    id: "label",
    label: "Label",
    ops: [
      { id: "has", label: "is" },
      { id: "lacks", label: "isn't" },
    ],
  },
  {
    id: "repo",
    label: "Repo",
    ops: [
      { id: "is", label: "is" },
      { id: "is_not", label: "isn't" },
    ],
  },
  {
    id: "kind",
    label: "Kind",
    ops: [{ id: "is", label: "is" }],
    values: [
      { id: "issue", label: "issue" },
      { id: "pr", label: "PR only" },
      { id: "rogue", label: "rogue PR" },
    ],
  },
  {
    id: "assignee",
    label: "Assignee",
    ops: [
      { id: "is", label: "is" },
      { id: "none", label: "is nobody" },
      { id: "any", label: "is anyone" },
    ],
  },
  {
    id: "pr",
    label: "PR status",
    ops: [{ id: "is", label: "is" }],
    values: [
      { id: "none", label: "no PR" },
      { id: "open", label: "open" },
      { id: "draft", label: "draft" },
      { id: "ci_failing", label: "CI failing" },
      { id: "ci_passing", label: "CI passing" },
      { id: "approved", label: "approved" },
      { id: "conflicts", label: "has conflicts" },
    ],
  },
  {
    id: "age",
    label: "Age (days)",
    number: true,
    ops: [
      { id: "older", label: "over" },
      { id: "newer", label: "under" },
    ],
  },
  { id: "idle", label: "Quiet (days)", number: true, ops: [{ id: "older", label: "over" }] },
  {
    id: "effort",
    label: "Effort",
    ops: [{ id: "is", label: "is" }],
    values: EFFORTS.map((e) => ({ id: e.id, label: e.label })),
  },
  {
    id: "author",
    label: "Author",
    ops: [{ id: "is", label: "is" }],
    values: [
      { id: "first-timer", label: "a first-timer" },
      { id: "contributor", label: "a contributor" },
      { id: "maintainer", label: "a maintainer" },
      { id: "bot", label: "a bot" },
    ],
  },
  { id: "rule", label: "Your rule", ops: [{ id: "matched", label: "matched" }] },
];

function one(c: Condition): string {
  const field = FIELDS.find((f) => f.id === c.field);
  const value = field?.values?.find((v) => v.id === c.value)?.label ?? c.value;
  switch (`${c.field} ${c.op}`) {
    case "label has":
      return `label is ${value}`;
    case "label lacks":
      return `label isn't ${value}`;
    case "repo is":
      return `in ${value}`;
    case "repo is_not":
      return `not in ${value}`;
    case "assignee none":
      return "no assignee";
    case "assignee any":
      return "assigned";
    case "assignee is":
      return `assigned to ${value}`;
    case "age older":
      return `opened over ${value} days ago`;
    case "age newer":
      return `opened in the last ${value} days`;
    case "idle older":
      return `quiet for over ${value} days`;
    case "rule matched":
      return `rule ${value} matched`;
  }
  return `${field?.label.toLowerCase() ?? c.field} is ${value}`;
}

/** A column's conditions as one readable line. */
export function conditionText(cs: Condition[] | null): string {
  if (!cs || cs.length === 0) return "Manual: cards land here when you drag them";
  return cs.map(one).join(" · ");
}
