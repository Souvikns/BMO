import { describe, expect, it } from "vitest";
import type { Repo } from "../../bindings/github.com/Souvikns/BMO/internal/github/models";
import { groupRepos, timeAgo } from "./repos";

function repo(fullName: string, pushedAt: string, description = ""): Repo {
  const [owner = "", name = ""] = fullName.split("/");
  return {
    fullName,
    owner,
    name,
    description,
    private: false,
    fork: false,
    openIssues: 0,
    pushedAt,
    permission: "triage",
  };
}

const repos = [
  repo("asyncapi/glee", "2026-10-01T00:00:00Z"),
  repo("asyncapi/cli", "2026-11-30T00:00:00Z", "AsyncAPI command line tool"),
  repo("me/dotfiles", "2025-01-01T00:00:00Z"),
  repo("other-org/tool", "2026-11-01T00:00:00Z"),
];

describe("groupRepos", () => {
  it("puts the viewer first, then orgs by latest activity, repos by latest push", () => {
    const groups = groupRepos(repos, "", "Me");
    expect(groups.map((g) => g.owner)).toEqual(["me", "asyncapi", "other-org"]);
    expect(groups[1]?.repos.map((r) => r.name)).toEqual(["cli", "glee"]);
  });

  it("filters by name and description, case-insensitively", () => {
    expect(groupRepos(repos, "GLEE", "me").flatMap((g) => g.repos.map((r) => r.fullName))).toEqual([
      "asyncapi/glee",
    ]);
    expect(
      groupRepos(repos, "command line", "me").flatMap((g) => g.repos.map((r) => r.fullName)),
    ).toEqual(["asyncapi/cli"]);
  });

  it("narrows to one owner, combined with the search", () => {
    const names = (owner: string, q = "") =>
      groupRepos(repos, q, "me", owner).flatMap((g) => g.repos.map((r) => r.fullName));
    expect(names("asyncapi")).toEqual(["asyncapi/cli", "asyncapi/glee"]);
    expect(names("asyncapi", "glee")).toEqual(["asyncapi/glee"]);
    expect(names("other-org", "glee")).toEqual([]);
  });

  it("returns no groups when nothing matches", () => {
    expect(groupRepos(repos, "nothing-like-this", "me")).toEqual([]);
  });
});

describe("timeAgo", () => {
  const now = new Date("2026-12-01T12:00:00Z");
  it.each([
    ["2026-12-01T09:00:00Z", "today"],
    ["2026-11-28T12:00:00Z", "3d ago"],
    ["2026-09-01T12:00:00Z", "3mo ago"],
    ["2024-11-01T12:00:00Z", "2y ago"],
    ["0001-01-01T00:00:00Z", "never"],
  ])("%s → %s", (iso, want) => {
    expect(timeAgo(iso, now)).toBe(want);
  });
});
