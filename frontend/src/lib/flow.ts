import type { AssessmentView } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type {
  Bug,
  PRReview,
} from "../../bindings/github.com/Souvikns/BMO/internal/proposal/models";

/** A bug check's state, for its icon and colour. */
export type CheckState = "ok" | "no" | "open";

/** One line of the bug checks: what was checked, its answer and its state. */
export interface BugLine {
  label: string;
  answer: string;
  state: CheckState;
}

/**
 * The bug checks as lines (docs/specs/2026-12-30-thread-flow-design.md §5).
 * Before a deep look, "Reproducible" says one is running or suggested.
 */
export function bugLines(b: Bug, a: Pick<AssessmentView, "pass" | "deepQueued">): BugLine[] {
  const steps: BugLine =
    b.steps === "complete"
      ? { label: "Steps", answer: "Complete", state: "ok" }
      : { label: "Steps", answer: `Missing: ${b.missing ?? ""}`.trim(), state: "no" };
  let repro: BugLine;
  if (b.reproducible === "yes") repro = { label: "Reproducible", answer: "Yes", state: "ok" };
  else if (b.reproducible === "no")
    repro = { label: "Reproducible", answer: "No, the code says otherwise", state: "no" };
  else if (a.pass === "quick")
    repro = {
      label: "Reproducible",
      answer: a.deepQueued ? "Deep look running…" : "Not checked against the code yet",
      state: "open",
    };
  else repro = { label: "Reproducible", answer: "Unclear from the code", state: "open" };
  const willFix: BugLine =
    b.will_fix === "yes"
      ? { label: "Will fix", answer: "Yes, the reporter offered", state: "ok" }
      : b.will_fix === "no"
        ? { label: "Will fix", answer: "No, the reporter declined", state: "no" }
        : { label: "Will fix", answer: "Not said", state: "open" };
  return [steps, repro, willFix];
}

/** The PR reviews with the one to review first on top, otherwise in the model's order. */
export function reviewOrder(rs: PRReview[] | null | undefined): PRReview[] {
  const all = rs ?? [];
  return [...all.filter((r) => r.first), ...all.filter((r) => !r.first)];
}
