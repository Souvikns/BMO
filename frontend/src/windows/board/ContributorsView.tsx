import { cn } from "cn";
import { useState } from "react";
import { shortAge } from "@/lib/format";
import type { Contributor } from "../../../bindings/github.com/Souvikns/BMO/internal/people/models";
import { openCard, useData, useRepos } from "./store";

type Narrow = "" | "waiting" | "active" | "first-timers";

/** One row per person across the watched repos: who's working on what, who's waiting on you. */
export function ContributorsView() {
  const data = useData((s) => s.contributors);
  const repos = useRepos();
  const [repo, setRepo] = useState("");
  const [narrow, setNarrow] = useState<Narrow>("");
  const [query, setQuery] = useState("");
  const now = new Date();
  const monthAgo = now.getTime() - 30 * 86_400_000;
  const people = (data?.people ?? []).filter(
    (p) =>
      (!repo || (p.repos ?? []).includes(repo)) &&
      (!query || p.login.toLowerCase().includes(query.toLowerCase())) &&
      (narrow !== "waiting" || p.waiting) &&
      (narrow !== "active" || Date.parse(p.lastActive) > monthAgo) &&
      (narrow !== "first-timers" || p.role === "first-timer"),
  );
  if (!data) return <p className="p-6 text-muted-foreground text-sm">Loading…</p>;
  const s = data.summary;
  const chip = (on: boolean) =>
    cn(
      "rounded-full border px-3 py-1 text-sm",
      on ? "border-foreground bg-foreground text-background" : "border-border hover:bg-muted",
    );
  return (
    <div className="flex h-full flex-col gap-4 overflow-y-auto p-5">
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className={chip(repo === "")} onClick={() => setRepo("")}>
          All repos
        </button>
        {repos.map((r) => (
          <button key={r} type="button" className={chip(repo === r)} onClick={() => setRepo(r)}>
            {r}
          </button>
        ))}
        <span className="mx-1 h-5 w-px bg-border" />
        {(
          [
            ["waiting", "Waiting on me"],
            ["active", "Active this month"],
            ["first-timers", "First-timers"],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            className={chip(narrow === id)}
            onClick={() => setNarrow(narrow === id ? "" : id)}
          >
            {label}
          </button>
        ))}
        <span className="flex-1" />
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Search people"
          className="h-8 w-56 rounded-md border border-border bg-card px-2 text-sm"
        />
      </div>
      <div className="grid grid-cols-4 gap-3">
        <Tile n={s.waitingOnYou} text="people waiting on a reply or review from you" />
        <Tile n={s.inProgress} text="people with work in progress" />
        <Tile n={s.stalled} text="stalled for more than 10 days" attention={s.stalled > 0} />
        <Tile n={s.firstTimers} text="first-time contributors this week" />
      </div>
      <table className="w-full overflow-hidden rounded-lg border border-border bg-card text-sm">
        <thead className="text-left text-muted-foreground text-xs uppercase tracking-wide">
          <tr className="border-border border-b">
            <th className="px-4 py-2.5 font-medium">Person</th>
            <th className="px-4 py-2.5 font-medium">Working on</th>
            <th className="px-4 py-2.5 font-medium">Waiting on you</th>
            <th className="px-4 py-2.5 font-medium">Last active</th>
            <th className="px-4 py-2.5 font-medium">Track record</th>
            <th className="px-4 py-2.5 font-medium">BMO suggests</th>
          </tr>
        </thead>
        <tbody>
          {people.map((p) => (
            <Row key={p.login} p={p} now={now} />
          ))}
        </tbody>
      </table>
      {people.length === 0 && <p className="text-muted-foreground text-sm">Nobody here.</p>}
      <p className="text-muted-foreground text-xs">
        Built from synced threads. Track records come from one GitHub search per person, refreshed
        daily.
      </p>
    </div>
  );
}

function Tile({ n, text, attention }: { n: number; text: string; attention?: boolean }) {
  return (
    <div
      className={cn(
        "rounded-lg border bg-card p-4",
        attention ? "border-attention/50" : "border-border",
      )}
    >
      <p className={cn("font-semibold text-2xl tabular-nums", attention && "text-attention")}>
        {n}
      </p>
      <p className="text-muted-foreground text-sm">{text}</p>
    </div>
  );
}

function Row({ p, now }: { p: Contributor; now: Date }) {
  const work = p.working ?? [];
  const first = work[0];
  return (
    <tr
      className={cn(
        "border-border border-b last:border-b-0",
        p.stalled && "shadow-[inset_3px_0_0_var(--attention)]",
      )}
    >
      <td className="px-4 py-3">
        <p className="font-semibold">@{p.login}</p>
        <span className="rounded-full border border-border px-2 py-px text-xs">{p.role}</span>
      </td>
      <td className="px-4 py-3">
        {first ? (
          <button
            type="button"
            className="text-left hover:underline"
            onClick={() => openCard({ repo: first.repo, anchor: first.anchor })}
          >
            {first.repo.split("/")[1]} {first.isPR ? "PR " : ""}#{first.number}
            {first.draft && " (draft)"} · {first.title}
            {first.rogue && <span className="ml-1 text-attention text-xs">rogue PR</span>}
          </button>
        ) : (
          <span className="text-muted-foreground">—</span>
        )}
        {work.length > 1 && (
          <span className="text-muted-foreground text-xs"> +{work.length - 1} more</span>
        )}
      </td>
      <td className="px-4 py-3">
        {p.waiting ? (
          <span className="font-medium text-destructive">
            {p.waiting.what === "review" ? "Your review" : "A reply"} ·{" "}
            {shortAge(p.waiting.since, now)}
          </span>
        ) : (
          <span className="text-muted-foreground">Nothing</span>
        )}
      </td>
      <td className={cn("px-4 py-3", p.stalled && "font-medium text-attention")}>
        {Date.parse(p.lastActive) > 0 ? `${shortAge(p.lastActive, now)} ago` : "—"}
      </td>
      <td className="px-4 py-3 text-muted-foreground">
        {p.merged === null ? "…" : p.merged === 0 ? "No merged PRs" : `${p.merged} merged PRs`}
      </td>
      <td className="px-4 py-3">
        {p.suggestion ? (
          <button
            type="button"
            onClick={() =>
              p.suggestion && openCard({ repo: p.suggestion.repo, anchor: p.suggestion.anchor })
            }
            className="w-full rounded-md border border-primary/30 bg-primary/5 px-3 py-1.5 text-left text-primary"
          >
            {p.suggestion.text}
          </button>
        ) : (
          <span className="text-muted-foreground">Nothing to do</span>
        )}
      </td>
    </tr>
  );
}
