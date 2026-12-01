import type { Repo } from "../../bindings/github.com/Souvikns/BMO/internal/github/models";

/** The repos offered in the picker; like RepoList, but never null. */
export interface PickerList {
  repos: Repo[];
  ssoHidden: boolean;
}

/** One owner's repos in the picker. */
export interface RepoGroup {
  owner: string;
  repos: Repo[];
}

/**
 * Filters repos by a search query and, optionally, one owner, then groups them
 * by owner. The viewer's own repos come first, then orgs by most recent
 * activity; repos inside a group are sorted by most recent push.
 */
export function groupRepos(repos: Repo[], query: string, viewer: string, owner = ""): RepoGroup[] {
  const q = query.trim().toLowerCase();
  const matching = repos.filter(
    (r) =>
      (!owner || r.owner === owner) &&
      (!q || r.fullName.toLowerCase().includes(q) || r.description.toLowerCase().includes(q)),
  );

  const byOwner = new Map<string, Repo[]>();
  for (const r of matching) {
    const list = byOwner.get(r.owner) ?? [];
    list.push(r);
    byOwner.set(r.owner, list);
  }

  const groups = [...byOwner].map(([owner, list]) => ({
    owner,
    repos: [...list].sort((a, b) => pushedAt(b) - pushedAt(a)),
  }));
  const isViewer = (g: RepoGroup) => g.owner.toLowerCase() === viewer.toLowerCase();
  return groups.sort((a, b) => {
    if (isViewer(a) !== isViewer(b)) return isViewer(a) ? -1 : 1;
    return latest(b) - latest(a);
  });
}

function pushedAt(r: Repo): number {
  const t = Date.parse(r.pushedAt);
  return Number.isNaN(t) ? 0 : t;
}

function latest(g: RepoGroup): number {
  return g.repos[0] ? pushedAt(g.repos[0]) : 0;
}

/** Formats an ISO time as a short age such as "today", "3d ago" or "2y ago". */
export function timeAgo(iso: string, now: Date): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t) || t <= 0) return "never";
  const days = Math.floor((now.getTime() - t) / 86_400_000);
  if (days < 1) return "today";
  if (days < 30) return `${days}d ago`;
  if (days < 365) return `${Math.floor(days / 30)}mo ago`;
  return `${Math.floor(days / 365)}y ago`;
}
