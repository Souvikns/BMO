import { describe, expect, it } from "vitest";
import {
  type Action,
  ActionKind,
} from "../../bindings/github.com/Souvikns/BMO/internal/proposal/models";
import {
  actionTitle,
  editableText,
  evidenceURL,
  moveLabel,
  verdictLabel,
  withText,
} from "./proposals";

const act = (a: Partial<Action> & { kind: ActionKind }): Action => ({ reason: "r", ...a });

describe("actionTitle", () => {
  it("names each kind of action", () => {
    expect(
      actionTitle(act({ kind: ActionKind.ActLabel, op: "add", name: "bug", target: 1842 })),
    ).toBe('Add label "bug" to #1842');
    expect(
      actionTitle(act({ kind: ActionKind.ActLabel, op: "remove", name: "bug", target: 1842 })),
    ).toBe('Remove label "bug" from #1842');
    expect(actionTitle(act({ kind: ActionKind.ActComment, purpose: "nudge", target: 1851 }))).toBe(
      "Comment on #1851 (nudge)",
    );
    expect(
      actionTitle(
        act({
          kind: ActionKind.ActClose,
          reason_code: "duplicate",
          duplicate_of: 1790,
          target: 1842,
        }),
      ),
    ).toBe("Close #1842 as duplicate of #1790");
    expect(
      actionTitle(act({ kind: ActionKind.ActClose, reason_code: "not_planned", target: 1842 })),
    ).toBe("Close #1842 as not planned");
    expect(
      actionTitle(
        act({ kind: ActionKind.ActRequestReview, reviewers: ["souvikns"], target: 1851 }),
      ),
    ).toBe("Request review from @souvikns on #1851");
    expect(actionTitle(act({ kind: ActionKind.ActAssign, login: "x", target: 1842 }))).toBe(
      "Assign @x to #1842",
    );
    expect(actionTitle(act({ kind: ActionKind.ActNote, text: "t" }))).toBe("Private note");
  });
});

describe("editableText / withText", () => {
  it("finds the text a person can edit", () => {
    expect(editableText(act({ kind: ActionKind.ActComment, draft: "d" }))).toEqual({
      field: "draft",
      value: "d",
    });
    expect(editableText(act({ kind: ActionKind.ActClose, comment: "c" }))).toEqual({
      field: "comment",
      value: "c",
    });
    expect(editableText(act({ kind: ActionKind.ActNote, text: "t" }))).toEqual({
      field: "text",
      value: "t",
    });
    expect(editableText(act({ kind: ActionKind.ActLabel, name: "bug" }))).toBeNull();
  });
  it("replaces only that text", () => {
    const a = act({ kind: ActionKind.ActComment, draft: "old", target: 1 });
    expect(withText(a, "new")).toEqual({ ...a, draft: "new" });
    expect(a.draft).toBe("old");
  });
});

describe("labels", () => {
  it("names verdicts and moves", () => {
    expect(verdictLabel("valid_bug")).toBe("Valid bug");
    expect(verdictLabel("works_as_intended")).toBe("Works as intended");
    expect(moveLabel("you")).toBe("Your move");
    expect(moveLabel("author")).toBe("Author's move");
    expect(moveLabel("nobody")).toBe("Nobody's move");
  });
});

describe("evidenceURL", () => {
  it("links code evidence to the cloned commit", () => {
    expect(evidenceURL("asyncapi/cli", "abc", "src/a.ts:42")).toBe(
      "https://github.com/asyncapi/cli/blob/abc/src/a.ts#L42",
    );
    expect(evidenceURL("asyncapi/cli", "abc", "src/a.ts")).toBe(
      "https://github.com/asyncapi/cli/blob/abc/src/a.ts",
    );
    expect(evidenceURL("asyncapi/cli", "", "src/a.ts:1")).toBeNull();
    expect(evidenceURL("asyncapi/cli", "abc", "#1842")).toBeNull();
  });
});
