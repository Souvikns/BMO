import { describe, expect, it } from "vitest";
import type { Event } from "../../bindings/github.com/Souvikns/BMO/internal/thread/models";
import { describeEvent, foldBots, shortAge } from "./format";

const event = (over: Partial<Event>): Event => ({
  number: 1,
  kind: "commented",
  actor: "a",
  association: "",
  isBot: false,
  at: "2026-11-28T09:00:00Z",
  body: "",
  detail: "",
  ref: null,
  ...over,
});

describe("shortAge", () => {
  const now = new Date("2026-12-01T12:00:00Z");
  it.each([
    ["2026-12-01T11:55:00Z", "5m"],
    ["2026-12-01T09:00:00Z", "3h"],
    ["2026-11-29T12:00:00Z", "2d"],
    ["2026-08-01T12:00:00Z", "4mo"],
    ["not a date", ""],
  ])("%s is %s", (iso, want) => {
    expect(shortAge(iso, now)).toBe(want);
  });
});

describe("foldBots", () => {
  it("folds consecutive bot events but keeps a bot's opened event", () => {
    const entries = foldBots([
      event({ kind: "opened", isBot: true }),
      event({ isBot: true }),
      event({ isBot: true }),
      event({ actor: "person" }),
      event({ isBot: true }),
    ]);
    expect(entries.map((e) => (e.kind === "bots" ? `bots×${e.events.length}` : "event"))).toEqual([
      "event",
      "bots×2",
      "event",
      "bots×1",
    ]);
  });
});

describe("describeEvent", () => {
  const isPR = (n: number) => n === 1851;
  it("names the member an event happened on", () => {
    expect(describeEvent(event({ kind: "opened", number: 1851 }), isPR)).toBe("opened PR #1851");
    expect(describeEvent(event({ kind: "labeled", number: 1842, detail: "bug" }), isPR)).toBe(
      "added bug to the issue",
    );
    expect(describeEvent(event({ kind: "reviewed", number: 1851, detail: "approved" }), isPR)).toBe(
      "approved PR #1851",
    );
  });
});
