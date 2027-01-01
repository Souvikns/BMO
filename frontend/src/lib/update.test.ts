import { describe, expect, it } from "vitest";
import { progressText, updateKey } from "./update";

describe("updateKey", () => {
  it("maps the dialog's keys", () => {
    expect(updateKey({ key: "Enter", metaKey: false })).toBe("install");
    expect(updateKey({ key: "Escape", metaKey: false })).toBe("later");
    expect(updateKey({ key: "Backspace", metaKey: true })).toBe("skip");
  });

  it("ignores everything else", () => {
    expect(updateKey({ key: "Backspace", metaKey: false })).toBeNull();
    expect(updateKey({ key: "Enter", metaKey: true })).toBeNull();
    expect(updateKey({ key: "a", metaKey: false })).toBeNull();
  });
});

describe("progressText", () => {
  it("shows a percent when the size is known", () => {
    expect(progressText({ written: 21, total: 50 })).toBe("Downloading… 42%");
    expect(progressText({ written: 60, total: 50 })).toBe("Downloading… 100%");
  });

  it("drops the percent when the size is unknown", () => {
    expect(progressText({ written: 10, total: 0 })).toBe("Downloading…");
  });
});
