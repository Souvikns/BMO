import type { StagedThread } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";

/** How many approved changes wait for Send all, changed threads included. */
export function stagedCount(threads: StagedThread[]): number {
  return threads.reduce((n, t) => n + (t.changes ?? []).length, 0);
}

/** The ids Send all sends: every staged change of a thread that hasn't changed since. */
export function sendableIDs(threads: StagedThread[]): number[] {
  return threads.filter((t) => !t.stale).flatMap((t) => (t.changes ?? []).map((c) => c.id));
}
