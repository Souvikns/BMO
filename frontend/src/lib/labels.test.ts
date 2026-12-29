import { describe, expect, it } from "vitest";
import { colorOf, isLight, labelStyle } from "./labels";

describe("labelStyle", () => {
  it("uses the label's colour, with readable text", () => {
    expect(labelStyle("d73a4a")).toEqual({
      backgroundColor: "#d73a4a",
      color: "var(--card)",
      borderColor: "transparent",
    });
    expect(labelStyle("fbca04")?.color).toBe("var(--foreground)");
  });
  it("is null for an unknown or invalid colour", () => {
    expect(labelStyle(undefined)).toBeNull();
    expect(labelStyle("red")).toBeNull();
  });
});

describe("isLight", () => {
  it.each([
    ["ffffff", true],
    ["a2eeef", true],
    ["000000", false],
    ["0075ca", false],
  ])("%s is light: %s", (hex, want) => {
    expect(isLight(hex)).toBe(want);
  });
});

describe("colorOf", () => {
  const colors = { "o/a": { bug: "d73a4a" }, "o/b": { docs: "0075ca" } };
  it("looks in one repo, or any repo", () => {
    expect(colorOf(colors, "o/a", "bug")).toBe("d73a4a");
    expect(colorOf(colors, "o/a", "docs")).toBeUndefined();
    expect(colorOf(colors, "", "docs")).toBe("0075ca");
    expect(colorOf(null, "", "docs")).toBeUndefined();
  });
});
