import { cn } from "cn";
import { useState } from "react";
import { Markdown } from "@/components/Markdown";
import { describeEvent, foldBots, shortDate } from "@/lib/format";
import type {
  Detail,
  PRDetail,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Event } from "../../../bindings/github.com/Souvikns/BMO/internal/thread/models";
import { CI } from "./bits";
import { Checks } from "./ItemTabs";

/** One timeline for the issue and its PRs, with rogue-PR boxes on top. */
export function StoryTab({ detail }: { detail: Detail }) {
  const prs = detail.prDetails ?? [];
  const prByNumber = new Map(prs.map((p) => [p.number, p]));
  const isPR = (n: number) => prByNumber.has(n);
  const entries = foldBots(detail.story ?? []);

  return (
    <div className="flex max-w-3xl flex-col gap-4">
      {detail.rogue && (
        <div className="rounded-lg border border-attention/40 bg-attention-soft p-4 text-sm">
          <span className="font-semibold text-attention">Why it's flagged as rogue: </span>
          this PR doesn't link an issue, so the change wasn't discussed or assigned before it was
          opened.
        </div>
      )}

      <ol className="relative flex flex-col gap-4 before:absolute before:top-2 before:bottom-2 before:left-[9px] before:w-px before:bg-border">
        {entries.map((entry) =>
          entry.kind === "bots" ? (
            <BotRun
              key={`bots-${entry.events[0]?.at}-${entry.events[0]?.number}`}
              events={entry.events}
              isPR={isPR}
            />
          ) : (
            <StoryEvent
              key={`${entry.event.number}-${entry.event.kind}-${entry.event.at}-${entry.event.actor}`}
              event={entry.event}
              isPR={isPR}
              pr={entry.event.kind === "opened" ? prByNumber.get(entry.event.number) : undefined}
              waiting={
                detail.waiting?.who === entry.event.actor && detail.waiting.since === entry.event.at
              }
            />
          ),
        )}
      </ol>

      {detail.rogue &&
        prs.map((p) => (
          <div key={p.number} className="rounded-lg border border-border bg-card p-4">
            <p className="mb-2 font-semibold text-sm">CONTRIBUTING checks</p>
            <Checks checks={p.checks ?? []} />
          </div>
        ))}
    </div>
  );
}

function StoryEvent({
  event,
  isPR,
  pr,
  waiting,
}: {
  event: Event;
  isPR: (n: number) => boolean;
  pr?: PRDetail;
  waiting: boolean;
}) {
  const [open, setOpen] = useState(false);
  const speaks = event.kind === "commented" || event.kind === "reviewed" || event.kind === "opened";
  const firstTime =
    event.kind === "opened" &&
    (event.association === "FIRST_TIME_CONTRIBUTOR" || event.association === "FIRST_TIMER");
  const body = event.body.trim();
  const long = body.length > 400;

  return (
    <li className="relative pl-8">
      <span
        className={cn(
          "absolute top-0.5 left-0 size-[19px] rounded-full border-2 bg-background",
          waiting ? "border-attention" : isPR(event.number) ? "border-primary" : "border-border",
        )}
      />
      <p className="text-sm">
        <span className="font-semibold">@{event.actor || "ghost"}</span>{" "}
        <span className="text-muted-foreground">
          {describeEvent(event, isPR)} · {shortDate(event.at)}
          {firstTime && " · first contribution"}
        </span>
        {waiting && <span className="font-medium text-attention"> · no maintainer answered</span>}
      </p>
      {speaks && body && event.kind !== "opened" && (
        <div className="mt-1">
          <div className={cn(!open && long && "max-h-40 overflow-hidden")}>
            <Markdown text={body} />
          </div>
          {long && (
            <button
              type="button"
              onClick={() => setOpen(!open)}
              className="text-primary text-xs underline-offset-2 hover:underline"
            >
              {open ? "show less" : "show more"}
            </button>
          )}
        </div>
      )}
      {pr && (
        <div className="mt-2 rounded-lg border border-border bg-card px-3 py-2 text-sm">
          <span className="font-medium">PR #{pr.number}: </span>
          {pr.changedFiles} {pr.changedFiles === 1 ? "file" : "files"}, +{pr.additions} −
          {pr.deletions}, <CI state={pr.ci} />
          {pr.draft && ", draft"}
          {testsNote(pr)}.
        </div>
      )}
    </li>
  );
}

function BotRun({ events, isPR }: { events: Event[]; isPR: (n: number) => boolean }) {
  const [open, setOpen] = useState(false);
  return (
    <li className="relative pl-8">
      <span className="absolute top-0.5 left-0 size-[19px] rounded-full border-2 border-border border-dashed bg-background" />
      {open ? (
        <ul className="flex flex-col gap-1 text-muted-foreground text-sm">
          {events.map((e) => (
            <li key={`${e.number}-${e.kind}-${e.at}-${e.actor}`}>
              @{e.actor} {describeEvent(e, isPR)} · {shortDate(e.at)}
            </li>
          ))}
          <li>
            <button
              type="button"
              onClick={() => setOpen(false)}
              className="text-primary text-xs underline-offset-2 hover:underline"
            >
              hide
            </button>
          </li>
        </ul>
      ) : (
        <p className="text-muted-foreground text-sm">
          {events.length} bot {events.length === 1 ? "event" : "events"} hidden ·{" "}
          <button
            type="button"
            onClick={() => setOpen(true)}
            className="text-primary underline-offset-2 hover:underline"
          >
            show
          </button>
        </p>
      )}
    </li>
  );
}

// testsNote reuses the PR's "Tests for the change" check, worked out in Go.
function testsNote(pr: PRDetail): string {
  const status = (pr.checks ?? []).find((c) => c.name === "Tests for the change")?.status;
  if (status === "pass") return ", touches tests";
  if (status === "fail") return ", no tests";
  return "";
}
