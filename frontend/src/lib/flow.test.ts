import { describe, expect, it } from "vitest";
import type {
  Bug,
  PRReview,
} from "../../bindings/github.com/Souvikns/BMO/internal/proposal/models";
import { bugLines, reviewOrder } from "./flow";

const bug = (over: Partial<Bug> = {}): Bug => ({
  steps: "complete",
  reproducible: "unclear",
  why: "w",
  evidence: [],
  will_fix: "not_said",
  ...over,
});
const deep = { pass: "deep", deepQueued: false };

describe("bugLines", () => {
  it("reads a confirmed bug with a willing reporter", () => {
    expect(
      bugLines(bug({ reproducible: "yes", will_fix: "yes" }), deep).map((l) => l.state),
    ).toEqual(["ok", "ok", "ok"]);
  });
  it("says what's missing", () => {
    expect(bugLines(bug({ steps: "missing", missing: "The version." }), deep)[0]).toEqual({
      label: "Steps",
      answer: "Missing: The version.",
      state: "no",
    });
  });
  it.each([
    ["deep look running", { pass: "quick", deepQueued: true }, "Deep look running…"],
    ["no deep look yet", { pass: "quick", deepQueued: false }, "Not checked against the code yet"],
    ["deep look said unclear", deep, "Unclear from the code"],
  ])("reproducible: %s", (_, a, answer) => {
    expect(bugLines(bug(), a)[1]?.answer).toBe(answer);
  });
  it("a reporter who declined", () => {
    expect(bugLines(bug({ will_fix: "no" }), deep)[2]?.state).toBe("no");
  });
});

describe("reviewOrder", () => {
  const r = (number: number, first: boolean): PRReview => ({ number, does: "d", check: [], first });
  it("puts the first PR on top and keeps the rest in order", () => {
    expect(reviewOrder([r(1, false), r(2, false), r(3, true)]).map((x) => x.number)).toEqual([
      3, 1, 2,
    ]);
  });
  it("handles none", () => {
    expect(reviewOrder(null)).toEqual([]);
  });
});
