import { describe, expect, it } from "vitest";
import { type KeyPress, type QueueMode, queueKey } from "./queue-keys";

const press = (key: string, over: Partial<KeyPress> = {}): KeyPress => ({
  key,
  meta: false,
  alt: false,
  typing: false,
  ...over,
});
const idle: QueueMode = { search: "", help: false, writing: false, review: false };

describe("queueKey", () => {
  it.each([
    ["j moves down", press("j"), idle, { kind: "move", delta: 1 }],
    ["k moves up", press("k"), idle, { kind: "move", delta: -1 }],
    ["] is the next tab", press("]"), idle, { kind: "tab", delta: 1 }],
    ["[ is the previous tab", press("["), idle, { kind: "tab", delta: -1 }],
    ["typing ] is text", press("]", { typing: true }), idle, null],
    ["down arrow", press("ArrowDown"), idle, { kind: "move", delta: 1 }],
    ["space passes", press(" "), idle, null],
    ["enter passes", press("Enter"), idle, null],
    ["esc clears the search", press("Escape"), { ...idle, search: "x" }, { kind: "clearSearch" }],
    ["esc with nothing to do", press("Escape"), idle, null],
    ["esc closes the key overlay", press("Escape"), { ...idle, help: true }, { kind: "back" }],
    [
      "esc while writing cancels it",
      press("Escape", { typing: true }),
      { ...idle, writing: true },
      { kind: "back" },
    ],
    [
      "esc cancels writing before clearing the search",
      press("Escape"),
      { ...idle, writing: true, search: "x" },
      { kind: "back" },
    ],
    ["a approves", press("a"), idle, { kind: "approve" }],
    ["r opens the review", press("r"), idle, { kind: "review" }],
    ["the review keeps its own keys", press("a"), { ...idle, review: true }, null],
    ["esc is the review's own", press("Escape"), { ...idle, review: true }, null],
    ["typing a is text", press("a", { typing: true }), idle, null],
    ["⌘R is the window's", press("r", { meta: true }), idle, null],
    ["⌘A is the browser's", press("a", { meta: true }), idle, null],
    ["shift-A isn't approve", press("A"), idle, null],
    ["3 ticks the third suggestion", press("3"), idle, { kind: "tick", n: 3 }],
    ["0 isn't a suggestion", press("0"), idle, null],
    ["typing a digit is text", press("3", { typing: true }), idle, null],
    ["u undoes", press("u"), idle, { kind: "undo" }],
    ["/ searches", press("/"), idle, { kind: "search" }],
    ["? shows the keys", press("?"), idle, { kind: "help" }],
    ["unknown keys pass", press("x"), idle, null],
  ])("%s", (_, k, m, want) => {
    expect(queueKey(k, m)).toEqual(want);
  });
});
