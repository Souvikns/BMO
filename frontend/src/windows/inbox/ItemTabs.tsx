import { cn } from "cn";
import { Check as CheckIcon, Minus, X } from "lucide-react";
import { Markdown } from "@/components/Markdown";
import { shortDate } from "@/lib/inbox";
import type { Detail } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type {
  Check,
  Event,
} from "../../../bindings/github.com/Souvikns/BMO/internal/thread/models";
import { CI } from "./bits";

/**
 * The issue's description as a framed document, then the conversation as a
 * thread of replies, so the report and the discussion never blur together.
 */
export function IssueTab({ detail }: { detail: Detail }) {
  const issue = detail.issue;
  if (!issue) return null;
  const all = (detail.story ?? []).filter(
    (e) => e.number === issue.number && e.kind === "commented",
  );
  const comments = all.filter((e) => !e.isBot);
  const bots = all.length - comments.length;
  const labels = issue.labels ?? [];
  const assignees = issue.assignees ?? [];

  return (
    <article className="flex max-w-3xl flex-col gap-6">
      <section className="overflow-hidden rounded-lg border border-border bg-card shadow-xs">
        <header className="flex flex-wrap items-center gap-x-2 gap-y-1 border-border border-b bg-muted/50 px-4 py-2.5 text-xs">
          <span className="font-semibold text-[11px] text-muted-foreground uppercase tracking-wide">
            Description
          </span>
          <span className="text-muted-foreground">
            · <span className="font-medium text-foreground">@{issue.author}</span> opened #
            {issue.number} on {shortDate(issue.createdAt)}
          </span>
          <span className="flex-1" />
          {labels.map((l) => (
            <span key={l} className="rounded-full border border-border bg-card px-2 py-px">
              {l}
            </span>
          ))}
        </header>
        <div className="px-5 py-4">
          <Body text={issue.body} empty="No description." />
        </div>
        {assignees.length > 0 && (
          <footer className="border-border border-t px-4 py-2 text-muted-foreground text-xs">
            Assigned to {assignees.map((a) => `@${a}`).join(", ")}
          </footer>
        )}
      </section>

      <section className="flex flex-col gap-3">
        <h2 className="flex items-center gap-2 font-semibold text-[11px] text-muted-foreground uppercase tracking-wide">
          Conversation
          <span className="font-normal normal-case tracking-normal">
            · {comments.length} {comments.length === 1 ? "reply" : "replies"}
            {bots > 0 && ` · ${bots} bot ${bots === 1 ? "comment" : "comments"} hidden`}
          </span>
        </h2>
        {comments.length === 0 ? (
          <p className="text-muted-foreground text-sm">No replies yet.</p>
        ) : (
          <ol className="relative flex flex-col gap-4 before:absolute before:top-4 before:bottom-4 before:left-[15px] before:w-px before:bg-border">
            {comments.map((c) => (
              <Reply key={`${c.actor}-${c.at}`} event={c} isAuthor={c.actor === issue.author} />
            ))}
          </ol>
        )}
      </section>
    </article>
  );
}

function Reply({ event, isAuthor }: { event: Event; isAuthor: boolean }) {
  const maintainer = MAINTAINER.has(event.association);
  const roles = [
    isAuthor && "author",
    maintainer && "maintainer",
    !maintainer && FIRST_TIME.has(event.association) && "first-timer",
  ].filter((r): r is string => Boolean(r));
  return (
    <li className="relative flex gap-3">
      <span
        aria-hidden
        className={cn(
          "z-10 flex size-8 shrink-0 items-center justify-center rounded-full border font-semibold text-xs uppercase",
          maintainer
            ? "border-primary/30 bg-primary/10 text-primary"
            : "border-border bg-muted text-muted-foreground",
        )}
      >
        {event.actor.slice(0, 1)}
      </span>
      <div
        className={cn(
          "min-w-0 flex-1 rounded-lg border px-4 py-3",
          maintainer ? "border-primary/20 bg-primary/[0.03]" : "border-border/70 bg-background",
        )}
      >
        <p className="mb-1.5 flex items-center gap-2 text-xs">
          <span className="font-semibold">@{event.actor}</span>
          {roles.map((role) => (
            <span
              key={role}
              className={cn(
                "rounded-full px-1.5 py-px text-[10px]",
                role === "maintainer"
                  ? "bg-primary/10 text-primary"
                  : "bg-muted text-muted-foreground",
              )}
            >
              {role}
            </span>
          ))}
          <span className="text-muted-foreground">{shortDate(event.at)}</span>
        </p>
        <Body text={event.body} empty="(empty comment)" />
      </div>
    </li>
  );
}

const MAINTAINER = new Set(["OWNER", "MEMBER", "COLLABORATOR"]);
const FIRST_TIME = new Set(["FIRST_TIME_CONTRIBUTOR", "FIRST_TIMER"]);

function Body({ text, empty }: { text: string; empty: string }) {
  if (!text.trim()) return <p className="text-muted-foreground text-sm italic">{empty}</p>;
  return <Markdown text={text} />;
}

/** Each PR: size, CI, process checks and changed files. */
export function ChangesTab({ detail }: { detail: Detail }) {
  return (
    <div className="flex max-w-3xl flex-col gap-6">
      {(detail.prDetails ?? []).map((p) => (
        <section key={p.number} className="flex flex-col gap-3">
          <div>
            <p className="font-semibold">
              PR #{p.number} · {p.title}
            </p>
            <p className="text-muted-foreground text-sm">
              @{p.author} · {p.draft ? "draft" : "open"} · <CI state={p.ci} /> · {p.changedFiles}{" "}
              {p.changedFiles === 1 ? "file" : "files"}, +{p.additions} −{p.deletions}
            </p>
          </div>
          <div className="rounded-lg border border-border bg-card p-4">
            <p className="mb-2 font-semibold text-sm">CONTRIBUTING checks</p>
            <Checks checks={p.checks ?? []} />
          </div>
          <ul className="rounded-lg border border-border bg-card font-mono text-xs">
            {(p.files ?? []).map((f) => (
              <li
                key={f.path}
                className="flex gap-3 border-border border-b px-3 py-1.5 last:border-b-0"
              >
                <span className="min-w-0 flex-1 truncate">{f.path}</span>
                <span className="text-passing tabular-nums">+{f.additions}</span>
                <span className="text-destructive tabular-nums">−{f.deletions}</span>
              </li>
            ))}
            {p.changedFiles > (p.files ?? []).length && (
              <li className="px-3 py-1.5 text-muted-foreground">
                {p.changedFiles - (p.files ?? []).length} more files on GitHub
              </li>
            )}
          </ul>
        </section>
      ))}
    </div>
  );
}

/** A two-column list of process checks: ✓, ✕, or – when BMO can't tell yet. */
export function Checks({ checks }: { checks: Check[] }) {
  return (
    <ul className="grid grid-cols-2 gap-x-6 gap-y-1 text-sm">
      {checks.map((c) => {
        const Icon = c.status === "pass" ? CheckIcon : c.status === "fail" ? X : Minus;
        return (
          <li key={c.name} className="flex items-center gap-1.5">
            <Icon
              className={cn(
                "size-4 shrink-0",
                c.status === "pass" && "text-passing",
                c.status === "fail" && "text-destructive",
                c.status === "unknown" && "text-muted-foreground",
              )}
              aria-label={c.status}
            />
            <span className={cn(c.status === "unknown" && "text-muted-foreground")}>{c.name}</span>
          </li>
        );
      })}
    </ul>
  );
}
