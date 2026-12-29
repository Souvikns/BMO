import { describe, expect, it } from "vitest";
import type { StagedThread } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { sendableIDs, stagedCount } from "./review";

const thread = (anchor: number, stale: boolean, ids: number[]): StagedThread =>
  ({
    repo: "r",
    anchor,
    kind: "issue",
    title: "t",
    url: "",
    stale,
    changes: ids.map((id) => ({ id, action: { kind: "label" }, edited: false })),
  }) as unknown as StagedThread;

describe("review", () => {
  const threads = [thread(1, false, [10, 11]), thread(2, true, [20]), thread(3, false, [30])];
  it("counts every staged change", () => {
    expect(stagedCount(threads)).toBe(4);
    expect(stagedCount([])).toBe(0);
  });
  it("sends only threads that haven't changed", () => {
    expect(sendableIDs(threads)).toEqual([10, 11, 30]);
  });
});
