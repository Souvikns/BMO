import { describe, expect, it } from "vitest";
import { type KeyPress, type QueueMode, queueKey } from "./queue-keys";

const press = (key: string, over: Partial<KeyPress> = {}): KeyPress => ({
  key,
  meta: false,
  alt: false,
  typing: false,
  ...over,
});
const list: QueueMode = { focus: false, expanded: false, search: "", help: false };
const open: QueueMode = { ...list, expanded: true };
const focus: QueueMode = { ...list, focus: true };

describe("queueKey", () => {
  it.each([
    ["j in the list", press("j"), list, { kind: "move", delta: 1 }],
    ["k in focus", press("k"), focus, { kind: "move", delta: -1 }],
    ["down arrow", press("ArrowDown"), list, { kind: "move", delta: 1 }],
    ["space toggles a row", press(" "), list, { kind: "toggle" }],
    ["space does nothing in focus", press(" "), focus, null],
    ["enter goes to focus", press("Enter"), list, { kind: "focus" }],
    ["enter in focus does nothing", press("Enter"), focus, null],
    ["esc leaves focus", press("Escape"), focus, { kind: "back" }],
    ["esc closes an open row", press("Escape"), open, { kind: "collapse" }],
    ["esc clears the search", press("Escape"), { ...list, search: "x" }, { kind: "clearSearch" }],
    ["esc with nothing to do", press("Escape"), list, null],
    ["esc closes the key overlay", press("Escape"), { ...list, help: true }, { kind: "back" }],
    [
      "esc while typing still leaves focus",
      press("Escape", { typing: true }),
      focus,
      { kind: "back" },
    ],
    ["a approves", press("a"), open, { kind: "approve" }],
    ["typing a is text", press("a", { typing: true }), open, null],
    ["⌘R is the window's", press("r", { meta: true }), list, null],
    ["⌘A is the browser's", press("a", { meta: true }), open, null],
    ["shift-A isn't approve", press("A"), open, null],
    ["3 ticks the third suggestion", press("3"), open, { kind: "tick", n: 3 }],
    ["digits need the suggestions on screen", press("3"), list, null],
    ["0 isn't a suggestion", press("0"), focus, null],
    ["u undoes", press("u"), list, { kind: "undo" }],
    ["/ searches", press("/"), list, { kind: "search" }],
    ["? shows the keys", press("?"), focus, { kind: "help" }],
    ["unknown keys pass", press("x"), list, null],
  ])("%s", (_, k, m, want) => {
    expect(queueKey(k, m)).toEqual(want);
  });
});
