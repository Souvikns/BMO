import { describe, expect, it } from "vitest";
import type { Card } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { EffortLevel } from "../../bindings/github.com/Souvikns/BMO/internal/proposal/models";
import {
  type BoardFilter,
  conditionText,
  effortLabel,
  filterCards,
  sortCards,
  waitedSince,
} from "./board";

const card = (anchor: number, over: Partial<Card> = {}): Card =>
  ({
    repo: "asyncapi/cli",
    anchor,
    labels: [],
    views: [],
    column: "needs_ok",
    effort: null,
    createdAt: "2026-11-20T00:00:00Z",
    lastActivity: "2026-11-20T00:00:00Z",
    waiting: null,
    waitingSince: "",
    ...over,
  }) as Card;

const ids = (cs: Card[]) => cs.map((c) => c.anchor);

describe("effortLabel", () => {
  it.each([
    ["2m", "2 min"],
    ["15m", "15 min"],
    ["1h", "1 h"],
    ["big", "Big"],
  ])("%s is %s", (level, want) => {
    expect(effortLabel(level)).toBe(want);
  });
});

describe("sortCards", () => {
  const cards = [
    card(1, {
      effort: { level: EffortLevel.EffortBig, why: "" },
      createdAt: "2026-11-01T00:00:00Z",
    }),
    card(2, {
      effort: { level: EffortLevel.Effort2m, why: "" },
      createdAt: "2026-11-25T00:00:00Z",
    }),
    card(3, { createdAt: "2026-11-02T00:00:00Z", lastActivity: "2026-11-30T00:00:00Z" }),
    card(4, {
      effort: { level: EffortLevel.Effort2m, why: "" },
      createdAt: "2026-11-10T00:00:00Z",
      waiting: { who: "kai", since: "2026-11-11T00:00:00Z" },
    }),
  ];

  it("puts the quickest first, oldest first within a level, unknown effort last", () => {
    expect(ids(sortCards(cards, "quickest"))).toEqual([4, 2, 1, 3]);
  });
  it("puts who has waited longest first", () => {
    expect(ids(sortCards(cards, "waiting"))).toEqual([1, 3, 4, 2]);
  });
  it("sorts by newest and by last activity", () => {
    expect(ids(sortCards(cards, "newest"))).toEqual([2, 4, 3, 1]);
    expect(ids(sortCards(cards, "activity"))[0]).toBe(3);
  });
  it("doesn't change the input", () => {
    sortCards(cards, "newest");
    expect(ids(cards)).toEqual([1, 2, 3, 4]);
  });
});

describe("waitedSince", () => {
  it("is when someone started waiting on you, or on the author, or when it was opened", () => {
    expect(waitedSince(card(1, { waiting: { who: "a", since: "2026-11-11T00:00:00Z" } }))).toBe(
      "2026-11-11T00:00:00Z",
    );
    expect(waitedSince(card(1, { waitingSince: "2026-11-12T00:00:00Z" }))).toBe(
      "2026-11-12T00:00:00Z",
    );
    expect(waitedSince(card(1))).toBe("2026-11-20T00:00:00Z");
  });
});

describe("filterCards", () => {
  const cards = [
    card(1, { labels: ["bug"], views: ["bots"] }),
    card(2, { repo: "asyncapi/glee", labels: ["docs"] }),
    card(3, { column: "done" }),
  ];
  const all: BoardFilter = { repo: "", labels: [], view: "", showDone: false };

  it("hides Done unless asked", () => {
    expect(ids(filterCards(cards, all))).toEqual([1, 2]);
    expect(ids(filterCards(cards, { ...all, showDone: true }))).toEqual([1, 2, 3]);
  });
  it("filters by repo, by any of the labels, and by saved view", () => {
    expect(ids(filterCards(cards, { ...all, repo: "asyncapi/glee" }))).toEqual([2]);
    expect(ids(filterCards(cards, { ...all, labels: ["docs", "bug"] }))).toEqual([1, 2]);
    expect(ids(filterCards(cards, { ...all, labels: ["Bug"] }))).toEqual([1]);
    expect(ids(filterCards(cards, { ...all, view: "bots" }))).toEqual([1]);
  });
});

describe("conditionText", () => {
  it("reads a column's rule as a sentence", () => {
    expect(
      conditionText([
        { field: "label", op: "has", value: "docs" },
        { field: "assignee", op: "none", value: "" },
        { field: "age", op: "older", value: "14" },
      ]),
    ).toBe("label is docs · no assignee · opened over 14 days ago");
    expect(conditionText([])).toBe("Manual: cards land here when you drag them");
  });
});
