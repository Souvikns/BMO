import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { Check } from "lucide-react";
import { useEffect, useState } from "react";
import { Markdown } from "@/components/Markdown";
import { Button } from "@/components/ui/button";
import { effortLabel } from "@/lib/board";
import { clockTime } from "@/lib/format";
import {
  actionTitle,
  editableText,
  evidenceURL,
  moveLabel,
  verdictLabel,
  withText,
} from "@/lib/proposals";
import { decisionLabel, inFlight, secondsLeft, sendLabel } from "@/lib/sends";
import type {
  AssessmentView,
  Detail,
  ProposalView,
  SendView,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { decide, openSuggestions, retrySend, undoSend, useData, useUI } from "./store";

const heading = "font-medium text-muted-foreground text-xs uppercase tracking-wide";

/** BMO's read on the left; its suggestions, ticked by default, on the right. */
export function TriageTab({ detail }: { detail: Detail }) {
  const a = detail.assessment;
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_380px] gap-6 px-6 py-5 text-sm">
      <div className="flex flex-col gap-5">
        {!a ? (
          <p className="rounded-lg border border-border bg-card p-4 text-muted-foreground">
            BMO is reading this thread. Its read and suggestions show up here after the next sync.
          </p>
        ) : a.outcome !== "ok" ? (
          <p className="rounded-lg border border-attention/40 bg-attention-soft p-4 text-attention">
            {a.outcome === "tool_use"
              ? "The model tried to use a tool. That's treated as a security event, and nothing it said is shown."
              : "AI couldn't read this. Triage it yourself, or try a deep look."}
          </p>
        ) : (
          <Read a={a} detail={detail} />
        )}
        <AlreadyDid sends={detail.sends ?? []} />
        {a && <ModelFooter a={a} />}
      </div>
      <Suggestions detail={detail} />
    </div>
  );
}

function Read({ a, detail }: { a: AssessmentView; detail: Detail }) {
  const v = a.verdict;
  return (
    <>
      {a.stale && (
        <p className="rounded-lg border border-attention/40 bg-attention-soft p-3 text-attention">
          This thread changed after BMO read it. A new read is on the way; its suggestions can't be
          approved.
        </p>
      )}
      <section className="flex flex-col gap-2 rounded-lg border border-primary/20 bg-primary/[0.04] p-4">
        <p className="leading-relaxed">
          <span className="font-semibold">BMO's read: </span>
          {a.summary}
        </p>
        <p className="text-muted-foreground text-xs">
          {a.pass === "quick" ? "Quick read of the thread" : "Deep look at the code and diffs"}
          {v && ` · ${verdictLabel(v.kind)}, ${Math.round(v.confidence * 100)}% sure`}
          {a.needsDecision && " · needs a yes/no or a design"}
        </p>
      </section>
      {a.effort && (
        <section className="flex flex-col gap-1">
          <p className={heading}>Effort for you</p>
          <p>
            <span className="font-medium">~{effortLabel(a.effort.level)}</span>
            <span className="text-muted-foreground"> · {a.effort.why}</span>
          </p>
        </section>
      )}
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5">
        <dt className="text-muted-foreground">Whose move</dt>
        <dd>
          {moveLabel(detail.move.who)}
          {(detail.move.reasons ?? []).length > 0 && (
            <span className="text-muted-foreground">
              {" "}
              · {(detail.move.reasons ?? []).join("; ")}
            </span>
          )}
        </dd>
        <dt className="text-muted-foreground">Blocker</dt>
        <dd>{a.blocker}</dd>
        <dt className="text-muted-foreground">Next step</dt>
        <dd>{a.nextStep}</dd>
      </dl>
      {(a.ruleMatches ?? []).length > 0 && (
        <section className="flex flex-col gap-1.5">
          <p className={heading}>Your rules that matched</p>
          {(a.ruleMatches ?? []).map((m) => (
            <p key={m.rule}>
              <span className="rounded bg-muted px-1 font-mono text-xs">{m.rule}</span>{" "}
              {m.condition || "(deleted rule)"}
              <span className="text-muted-foreground"> · {m.why}</span>
            </p>
          ))}
        </section>
      )}
      {v && (v.evidence ?? []).length > 0 && (
        <section className="flex flex-col gap-2">
          <p className={heading}>Evidence</p>
          {(v.evidence ?? []).map((e) => {
            const url = e.source === "code" ? evidenceURL(detail.repo, a.codeAt, e.ref) : null;
            return (
              <figure
                key={`${e.ref}-${e.quote}`}
                className="flex flex-col gap-1 rounded-lg border border-border bg-card p-3"
              >
                <blockquote className="font-mono text-xs">{e.quote}</blockquote>
                <figcaption className="text-muted-foreground text-xs">
                  {url ? (
                    <button
                      type="button"
                      onClick={() => void Browser.OpenURL(url)}
                      className="text-primary hover:underline"
                    >
                      {e.ref}
                    </button>
                  ) : (
                    e.ref
                  )}{" "}
                  · {e.source}
                </figcaption>
              </figure>
            );
          })}
        </section>
      )}
      {a.deepSuggested && !a.deepQueued && (
        <p className="text-muted-foreground text-xs">
          A deep look can{" "}
          {(detail.prDetails ?? []).length
            ? "read the PR diff and work out why it isn't merged."
            : "check this bug report against the code."}
        </p>
      )}
    </>
  );
}

/** Sent actions from the sends log, each with Undo while GitHub allows it. */
function AlreadyDid({ sends }: { sends: SendView[] }) {
  const dryRun = useData((s) => s.overview?.dryRun ?? true);
  const done = sends.filter((s) => s.state !== "queued");
  if (done.length === 0) return null;
  return (
    <section className="flex flex-col gap-2">
      <p className={heading}>What BMO already did</p>
      <ul className="flex flex-col divide-y divide-border rounded-lg border border-border bg-card">
        {done.map((s) => (
          <li key={s.id} className="flex items-start gap-2 px-3 py-2">
            <Check
              className={cn(
                "mt-0.5 size-4 shrink-0",
                s.state === "sent" ? "text-passing" : "text-muted-foreground",
              )}
            />
            <span className="min-w-0 flex-1">
              {actionTitle(s.action)}
              <span className="text-muted-foreground text-xs">
                {" "}
                · {sendLabel(s.state, dryRun)}
                {s.sentAt && ` ${clockTime(s.sentAt)}`}
              </span>
              {s.error && <span className="block text-destructive text-xs">{s.error}</span>}
            </span>
            {s.state === "sent" && (
              <Button size="xs" variant="ghost" onClick={() => void undoSend(s.id)}>
                Undo
              </Button>
            )}
            {s.state === "failed" && (
              <Button size="xs" variant="outline" onClick={() => void retrySend(s.id)}>
                Retry
              </Button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}

function ModelFooter({ a }: { a: AssessmentView }) {
  return (
    <div className="flex flex-col gap-1 border-border border-t pt-3 text-muted-foreground text-xs">
      <p>
        {a.model || "model"} · {a.attempts} {a.attempts === 1 ? "attempt" : "attempts"}
        {a.cost > 0 && ` · $${a.cost.toFixed(4)}`}
      </p>
      {a.noCode && a.pass === "deep" && <p>No code evidence: {a.noCode}</p>}
      <details>
        <summary className="cursor-pointer">What the model saw</summary>
        <pre className="mt-2 max-h-80 overflow-auto whitespace-pre-wrap rounded-md bg-muted/50 p-2 font-mono text-[11px]">
          {a.prompt}
        </pre>
      </details>
    </div>
  );
}

export function Suggestions({ detail }: { detail: Detail }) {
  const all = openSuggestions(detail);
  const notes = (detail.assessment?.proposals ?? []).filter((p) => p.action.kind === "note");
  return (
    <aside className="flex flex-col gap-3">
      <p className="flex justify-between font-semibold">
        Next steps BMO suggests{" "}
        <span className="font-normal text-muted-foreground text-xs">{all.length}</span>
      </p>
      {all.length === 0 && <p className="text-muted-foreground">Nothing to do right now.</p>}
      {all.map((p, i) => (
        <Suggestion key={p.id} p={p} n={i + 1} />
      ))}
      {notes.map((p) => (
        <div key={p.id} className="rounded-lg border border-border border-dashed bg-muted/40 p-3">
          <p className="font-medium text-xs">Private · never posted</p>
          <p className="mt-1 whitespace-pre-wrap">{p.action.text}</p>
        </div>
      ))}
    </aside>
  );
}

/** Where a kind of action goes once approved. */
function where(p: ProposalView): string {
  if (p.sendable) return "GitHub";
  return "Recorded, not sent yet";
}

function Suggestion({ p, n }: { p: ProposalView; n: number }) {
  const unticked = useUI((s) => !!s.unticked[p.id]);
  const editing = useUI((s) => s.editing === p.id);
  const draft = useUI((s) => s.draft);
  const dryRun = useData((s) => s.overview?.dryRun ?? true);
  const shown = p.edited ?? p.action;
  const text = editableText(shown);
  const pending = p.decision === "pending";
  const locked = inFlight(p.send) || p.send?.state === "queued";
  const tick = () =>
    useUI.setState((s) => ({ unticked: { ...s.unticked, [p.id]: !s.unticked[p.id] } }));
  return (
    <article
      className={cn(
        "flex flex-col gap-2 rounded-lg border border-border bg-card p-3",
        !pending && "opacity-80",
      )}
    >
      <header className="flex items-start gap-2">
        <span className="mt-0.5 w-4 text-muted-foreground text-xs tabular-nums">{n}</span>
        {pending && (
          <input
            type="checkbox"
            aria-label="Include in Approve"
            checked={!unticked}
            onChange={tick}
            className="mt-0.5"
          />
        )}
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="flex flex-wrap gap-1">
            <span className="rounded bg-muted px-1.5 py-px font-semibold text-[10px] uppercase tracking-wide">
              {where(p)}
            </span>
            {shown.rule && (
              <span className="rounded bg-primary/10 px-1.5 py-px text-[10px] text-primary">
                rule {shown.rule}
              </span>
            )}
          </span>
          <span className="font-medium">{actionTitle(shown)}</span>
          <span className="text-muted-foreground text-xs">{shown.reason}</span>
        </span>
        {!pending && (
          <span className="shrink-0 text-muted-foreground text-xs">{decisionLabel(p, dryRun)}</span>
        )}
      </header>
      {p.send && <SendLine send={p.send} />}
      {editing ? (
        <textarea
          // biome-ignore lint/a11y/noAutofocus: the user just asked to edit this text
          autoFocus
          value={draft}
          onChange={(e) => useUI.setState({ draft: e.target.value })}
          onKeyDown={(e) => {
            if (e.metaKey && e.key === "Enter") {
              e.preventDefault();
              void decide(p, "edited", withText(p.action, draft));
            }
          }}
          className="min-h-32 rounded-md border border-border bg-background p-2 font-mono text-xs"
        />
      ) : (
        text && (
          <div className="rounded-md bg-muted/50 p-2">
            <Markdown text={text.value} />
          </div>
        )
      )}
      <div className="flex flex-wrap gap-1.5">
        {editing ? (
          <>
            <Button size="xs" onClick={() => void decide(p, "edited", withText(p.action, draft))}>
              Save and approve
            </Button>
            <Button size="xs" variant="ghost" onClick={() => useUI.setState({ editing: null })}>
              Cancel
            </Button>
          </>
        ) : (
          <>
            {!locked && (pending || p.decision === "rejected") && (
              <Button size="xs" variant="outline" onClick={() => void decide(p, "approved")}>
                Approve
              </Button>
            )}
            {!locked && text && (
              <Button
                size="xs"
                variant="outline"
                onClick={() => useUI.setState({ editing: p.id, draft: text.value })}
              >
                Edit
              </Button>
            )}
            {!locked && p.decision !== "rejected" && (
              <Button size="xs" variant="ghost" onClick={() => void decide(p, "rejected")}>
                Reject
              </Button>
            )}
            {p.send?.state === "failed" && (
              <Button
                size="xs"
                variant="outline"
                onClick={() => p.send && void retrySend(p.send.id)}
              >
                Retry
              </Button>
            )}
            {!pending && p.send?.state !== "sending" && p.send?.state !== "undoing" && (
              <Button size="xs" variant="ghost" onClick={() => void decide(p, "pending")}>
                {p.send?.state === "sent" ? "Undo on GitHub" : "Undo"}
              </Button>
            )}
          </>
        )}
      </div>
    </article>
  );
}

/** Where an approved action is on its way to GitHub. */
function SendLine({ send }: { send: SendView }) {
  switch (send.state) {
    case "queued":
      return (
        <p className="text-muted-foreground text-xs">
          <Countdown until={send.sendAt} />
        </p>
      );
    case "sent":
      return (
        <p className="text-muted-foreground text-xs">
          Sent {clockTime(send.sentAt)}
          {send.error && ` · ${send.error}`}
        </p>
      );
    case "failed":
    case "stale":
      return <p className="text-destructive text-xs">{send.error}</p>;
  }
  return null;
}

/** Seconds left in the send buffer, ticking. */
function Countdown({ until }: { until: string }) {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 250);
    return () => clearInterval(id);
  }, []);
  const left = secondsLeft(until, now);
  return <>{left > 0 ? `Sending in ${left} s · Undo takes it back` : "Sending…"}</>;
}
