import { describe, expect, it } from "vitest";
import { decisionsText, fromDraft, toDraft } from "./settings";

const saved = {
  engine: "claude",
  syncMinutes: 10,
  quickModel: "",
  deepModel: "a/b",
  claudeQuickModel: "claude-haiku-5-5",
  claudeDeepModel: "",
  quickCap: 0,
  deepCap: 30,
  quickTimeoutSec: 0,
  deepTimeoutSec: 300,
};

describe("settings drafts", () => {
  it("shows a default as a blank field", () => {
    expect(toDraft(saved)).toMatchObject({ syncMinutes: "10", quickModel: "", quickCap: "" });
  });
  it("round-trips, and a blank field means the default", () => {
    expect(fromDraft(toDraft(saved))).toEqual(saved);
    expect(fromDraft({ ...toDraft(saved), deepCap: " ", quickModel: " x/y " })).toMatchObject({
      deepCap: 0,
      quickModel: "x/y",
    });
  });
});

describe("decisionsText", () => {
  it("says when there are none", () => {
    expect(decisionsText({ stats: { approved: 0, edited: 0, rejected: 0 }, rate: 0 })).toBe(
      "No decisions yet",
    );
  });
  it("lists only what happened, with the rate", () => {
    expect(decisionsText({ stats: { approved: 38, edited: 0, rejected: 2 }, rate: 0.95 })).toBe(
      "38 ok · 2 rejected (95%)",
    );
  });
});
