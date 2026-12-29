import { describe, expect, it } from "vitest";
import type { Status } from "../../bindings/github.com/Souvikns/BMO/internal/poller/models";
import { headline, syncLine } from "./tray";

const zero = "0001-01-01T00:00:00Z";
const base: Status = {
  syncing: false,
  repo: "",
  syncDone: 0,
  syncTotal: 0,
  syncItem: 0,
  syncedAt: zero,
  nextSync: zero,
  error: "",
  triaging: "",
  quickDone: 0,
  quickTotal: 0,
  deepQueued: 0,
  triageNote: "",
};
const now = new Date("2026-12-29T12:30:00Z");

describe("headline", () => {
  it.each([
    [0, "All caught up"],
    [1, "1 thing needs you"],
    [10, "10 things need you"],
  ])("%d → %s", (n, want) => expect(headline(n)).toBe(want));
});

describe("syncLine", () => {
  it("before the first sync", () => expect(syncLine(base, now)).toBe("Not synced yet"));
  it("while syncing a repo", () =>
    expect(
      syncLine({ ...base, syncing: true, repo: "asyncapi/cli", syncDone: 3, syncTotal: 9 }, now),
    ).toBe("Syncing asyncapi/cli (3/9)"));
  it("after a sync", () =>
    expect(syncLine({ ...base, syncedAt: "2026-12-29T12:28:00Z" }, now)).toBe("Synced 2m ago"));
  it("just synced, with the next sync", () =>
    expect(
      syncLine(
        { ...base, syncedAt: "2026-12-29T12:30:00Z", nextSync: "2026-12-29T12:35:00Z" },
        now,
      ),
    ).toMatch(/^Synced just now · next sync \d\d:\d\d$/));
});
