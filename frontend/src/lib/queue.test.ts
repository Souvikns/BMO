import { describe, expect, it } from "vitest";
import type { QueueItem } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { filterQueue, keepCursor, progress, sections, shortRef, step } from "./queue";

const item = (anchor: number, group: string, repo = "asyncapi/cli", title = `t${anchor}`) =>
  ({ repo, anchor, group, title }) as QueueItem;

const q = [
  item(1, "2m"),
  item(2, "2m"),
  item(3, "15m", "asyncapi/glee", "Crash on start"),
  item(4, "unread"),
];

describe("sections", () => {
  it("keeps the queue order and drops empty groups", () => {
    expect(sections(q).map((s) => [s.label, s.items.map((i) => i.anchor)])).toEqual([
      ["2 min", [1, 2]],
      ["15 min", [3]],
      ["Not read yet", [4]],
    ]);
  });
});

describe("filterQueue", () => {
  it.each([
    ["", "", [1, 2, 3, 4]],
    ["asyncapi/glee", "", [3]],
    ["", "crash", [3]],
    ["", "#2", [2]],
    ["asyncapi/cli", "crash", []],
  ])("repo %j, search %j", (repo, search, want) => {
    expect(filterQueue(q, repo, search).map((i) => i.anchor)).toEqual(want);
  });
});

describe("step", () => {
  it.each([
    [null, 1, 1],
    [1, 1, 2],
    [4, 1, 4],
    [1, -1, 1],
    [3, -1, 2],
  ])("from %j by %d", (from, delta, want) => {
    const cur = from === null ? null : { repo: q[from - 1]?.repo ?? "", anchor: from };
    expect(step(q, cur, delta)?.anchor).toBe(want);
  });
  it("returns null for an empty queue", () => expect(step([], null, 1)).toBeNull());
});

describe("keepCursor", () => {
  it("stays on its item", () =>
    expect(keepCursor(q, { repo: "asyncapi/glee", anchor: 3 }, 0)?.anchor).toBe(3));
  it("moves to the next item when its item left", () =>
    expect(
      keepCursor(
        [item(1, "2m"), item(3, "15m"), item(4, "unread")],
        { repo: "asyncapi/cli", anchor: 2 },
        1,
      )?.anchor,
    ).toBe(3));
  it("moves to the last item when the last one left", () =>
    expect(keepCursor([item(1, "2m")], { repo: "asyncapi/cli", anchor: 2 }, 1)?.anchor).toBe(1));
});

describe("progress and shortRef", () => {
  it("counts position and quick wins", () => {
    expect(progress(q, { repo: "asyncapi/cli", anchor: 2 })).toBe("2 of 4 · 2 quick wins left");
    expect(progress(q, null)).toBe("4 to go · 2 quick wins left");
  });
  it("shortens the repo", () =>
    expect(shortRef({ repo: "asyncapi/cli", anchor: 1852 })).toBe("cli#1852"));
});
