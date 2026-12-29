import { describe, expect, it } from "vitest";
import { effortLook, typeLook } from "./kinds";

describe("typeLook", () => {
  it.each([
    ["bug", "Bug", "text-type-bug"],
    ["pr", "Pull request", "text-type-pr"],
    ["", "Issue", "text-muted-foreground"],
    ["something new", "Issue", "text-muted-foreground"],
  ])("%s", (t, label, text) => {
    expect(typeLook(t)).toMatchObject({ label, text });
  });
});

describe("effortLook", () => {
  it("colours each level", () => {
    expect(effortLook("2m").text).toBe("text-effort-2m");
    expect(effortLook("big").tint).toBe("bg-effort-big/12");
  });
  it("leaves the unread group muted", () => {
    expect(effortLook("unread").text).toBe("text-muted-foreground");
  });
});
