import type { Status } from "../../bindings/github.com/Souvikns/BMO/internal/poller/models";
import { clockTime, shortAge } from "./format";

/** The popover's headline: how many things need the maintainer. */
export function headline(needYou: number): string {
  if (needYou === 0) return "All caught up";
  return needYou === 1 ? "1 thing needs you" : `${needYou} things need you`;
}

/** The line under the headline: what syncing is doing, or when it last ran and runs next. */
export function syncLine(status: Status, now: Date): string {
  if (status.syncing) {
    if (!status.repo) return "Syncing…";
    return status.syncTotal > 0
      ? `Syncing ${status.repo} (${status.syncDone}/${status.syncTotal})`
      : `Syncing ${status.repo}`;
  }
  if (Date.parse(status.syncedAt) > 0) {
    const ago = shortAge(status.syncedAt, now);
    let text = `Synced ${ago === "0m" ? "just now" : `${ago} ago`}`;
    if (Date.parse(status.nextSync) > 0) text += ` · next sync ${clockTime(status.nextSync)}`;
    return text;
  }
  return "Not synced yet";
}
