import type {
  ProposalView,
  SendView,
} from "../../bindings/github.com/Souvikns/BMO/internal/app/models";

/** Whole seconds until an ISO time, never below zero. */
export function secondsLeft(iso: string, now: Date): number {
  return Math.max(0, Math.ceil((Date.parse(iso) - now.getTime()) / 1000));
}

/** Whether a send is with GitHub, or about to be: its proposal can't be re-decided, only undone. */
export function inFlight(send: SendView | null | undefined): boolean {
  return send?.state === "sending" || send?.state === "sent" || send?.state === "undoing";
}

/** The chip on a decided proposal: where its action is on the way to GitHub. */
export function decisionLabel(p: ProposalView, dryRun: boolean): string {
  if (p.decision === "pending" || p.decision === "rejected" || p.decision === "stale")
    return p.decision;
  if (!p.sendable)
    return p.action.kind === "note" ? "noted" : `${p.decision} · BMO doesn't send this yet`;
  return p.send ? sendLabel(p.send.state, dryRun) : p.decision;
}

/** A send's state in words. */
export function sendLabel(state: string, dryRun: boolean): string {
  switch (state) {
    case "queued":
      return "sending soon";
    case "sending":
      return "sending…";
    case "sent":
      return dryRun ? "sent · dry run" : "sent";
    case "failed":
      return "failed";
    case "stale":
      return "not sent · thread changed";
    case "undoing":
      return "undoing…";
    case "undone":
      return "undone";
  }
  return state;
}
