import { describe, expect, it } from "vitest";
import type {
  AssessmentView,
  Detail,
} from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Bug } from "../../bindings/github.com/Souvikns/BMO/internal/proposal/models";
import { checksFlagged, type PaneTab, paneTabsFor, stepTab } from "./pane-tabs";

const bug: Bug = {
  steps: "complete",
  reproducible: "yes",
  why: "w",
  evidence: [],
  will_fix: "not_said",
};
const withA = (over: Partial<AssessmentView> | null): Pick<Detail, "assessment"> => ({
  assessment:
    over === null
      ? null
      : ({
          outcome: "ok",
          pass: "deep",
          deepQueued: false,
          bug: null,
          prReviews: null,
          ...over,
        } as AssessmentView),
});

describe("paneTabsFor", () => {
  it.each([
    ["not read yet", withA(null), ["triage", "conversation", "activity"]],
    ["no checks", withA({}), ["triage", "conversation", "activity"]],
    ["bug checks", withA({ bug }), ["triage", "checks", "conversation", "activity"]],
    [
      "PR reviews",
      withA({ prReviews: [{ number: 1, does: "d", check: ["c"], first: true }] }),
      ["triage", "checks", "conversation", "activity"],
    ],
    ["unreadable", withA({ outcome: "malformed", bug }), ["triage", "conversation", "activity"]],
  ])("%s", (_, d, want) => {
    expect(paneTabsFor(d)).toEqual(want);
  });
});

describe("checksFlagged", () => {
  it("flags a missing step", () => {
    expect(checksFlagged(withA({ bug: { ...bug, steps: "missing", missing: "v" } }))).toBe(true);
  });
  it("leaves a clean bug alone", () => {
    expect(checksFlagged(withA({ bug }))).toBe(false);
  });
  it("leaves a thread without bug checks alone", () => {
    expect(checksFlagged(withA({}))).toBe(false);
  });
});

describe("stepTab", () => {
  const tabs: PaneTab[] = ["triage", "conversation", "activity"];
  it.each([
    ["right", "triage", 1, "conversation"],
    ["left", "conversation", -1, "triage"],
    ["stops at the end", "activity", 1, "activity"],
    ["stops at the start", "triage", -1, "triage"],
    ["from a hidden tab", "checks", 1, "conversation"],
  ] as const)("%s", (_, from, delta, want) => {
    expect(stepTab(tabs, from, delta)).toEqual(want);
  });
});
