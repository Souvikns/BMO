import type { Action } from "../../bindings/github.com/Souvikns/BMO/internal/proposal/models";

const CLOSE_REASONS: Record<string, string> = {
  completed: "completed",
  not_planned: "not planned",
  duplicate: "duplicate",
};

/** A one-line description of a proposed action. */
export function actionTitle(a: Action): string {
  switch (a.kind) {
    case "label":
      return a.op === "remove"
        ? `Remove label "${a.name}" from #${a.target}`
        : `Add label "${a.name}" to #${a.target}`;
    case "comment":
      return a.purpose === "rule"
        ? `Post your comment on #${a.target}`
        : `Comment on #${a.target} (${(a.purpose ?? "").replace("_", " ")})`;
    case "close":
      return a.reason_code === "duplicate"
        ? `Close #${a.target} as duplicate of #${a.duplicate_of}`
        : `Close #${a.target} as ${CLOSE_REASONS[a.reason_code ?? ""] ?? a.reason_code}`;
    case "request_review":
      return `Request review from ${(a.reviewers ?? []).map((r) => `@${r}`).join(", ")} on #${a.target}`;
    case "assign":
      return `Assign @${a.login} to #${a.target}`;
    case "note":
      return "Private note";
  }
  return a.kind;
}

/** The text of an action a person can edit before approving, or null. */
export function editableText(
  a: Action,
): { field: "draft" | "comment" | "text"; value: string } | null {
  if (a.kind === "comment") return { field: "draft", value: a.draft ?? "" };
  if (a.kind === "close") return { field: "comment", value: a.comment ?? "" };
  if (a.kind === "note") return { field: "text", value: a.text ?? "" };
  return null;
}

/** A copy of a with its editable text replaced. */
export function withText(a: Action, value: string): Action {
  const e = editableText(a);
  return e ? { ...a, [e.field]: value } : a;
}

const VERDICTS: Record<string, string> = {
  valid_bug: "Valid bug",
  works_as_intended: "Works as intended",
  duplicate: "Duplicate",
  already_fixed: "Already fixed",
  needs_info: "Needs info",
  feature_request: "Feature request",
  question: "Question",
};

/** A verdict kind in words. */
export function verdictLabel(kind: string): string {
  return VERDICTS[kind] ?? kind;
}

/** Whose move it is, in words. */
export function moveLabel(who: string): string {
  if (who === "you") return "Your move";
  if (who === "author") return "Author's move";
  return "Nobody's move";
}

/** A GitHub link to code evidence at the commit BMO searched, or null. */
export function evidenceURL(repo: string, codeAt: string, ref: string): string | null {
  if (!codeAt || ref.startsWith("#")) return null;
  const [path, line] = ref.split(":");
  if (!path) return null;
  return `https://github.com/${repo}/blob/${codeAt}/${path}${line ? `#L${line}` : ""}`;
}
