import { describe, expect, it } from "vitest";
import { effortLook } from "./kinds";

describe("effortLook", () => {
  it("colours each level", () => {
    expect(effortLook("2m").text).toBe("text-effort-2m");
    expect(effortLook("big").tint).toBe("bg-effort-big/12");
  });
  it("leaves the unread group muted", () => {
    expect(effortLook("unread").text).toBe("text-muted-foreground");
  });
});
