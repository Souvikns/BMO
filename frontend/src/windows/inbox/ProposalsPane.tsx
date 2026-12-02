import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Markdown } from "@/components/Markdown";
import { Button } from "@/components/ui/button";
import { clockTime } from "@/lib/inbox";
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
import type { Move } from "../../../bindings/github.com/Souvikns/BMO/internal/thread/models";
import { Chip } from "./bits";
import { decide, deepLook, focusedIndex, retrySend, undoSend, useData, useNav } from "./store";

/** The right column: BMO's assessment of the thread and the actions it proposes. */
export function ProposalsPane({ detail }: { detail: Detail }) {
  const a = detail.assessment;
  return (
    <div className="flex flex-col gap-4 text-sm">
      <header className="flex items-center justify-between gap-2">
        <span className="flex items-center gap-1.5">
          <span className="font-semibold">Assessment</span>
          {a && a.outcome === "ok" && <Chip>{a.pass === "quick" ? "Quick" : "Deep"}</Chip>}
        </span>
        {!a?.deepQueued && (
          <Button
            size="xs"
            variant={a?.deepSuggested ? "outline" : "ghost"}
            onClick={() => void deepLook(detail)}
          >
            Deep look <Keycap>d</Keycap>
          </Button>
        )}
      </header>
      {a?.deepQueued ? (
        <p className="text-muted-foreground text-xs">
          Deep look queued… BMO will check the code{detail.prDetails?.length ? " and the PRs" : ""}.
        </p>
      ) : (
        a?.deepSuggested && (
          <p className="text-muted-foreground text-xs">
            Deep look suggested:{" "}
            {detail.prDetails?.length
              ? "it can read the PR diff and work out why it isn't merged."
              : "it can check this bug report against the code."}
          </p>
        )
      )}
      {!a ? (
        <>
          <p className="text-muted-foreground">
            Not triaged yet. BMO assesses this thread after a sync.
          </p>
          <MoveBox move={detail.move} />
        </>
      ) : a.outcome !== "ok" ? (
        <Failed a={a} />
      ) : (
        <Assessed a={a} detail={detail} />
      )}
      <Earlier sends={detail.earlier ?? []} />
    </div>
  );
}

/** Sends from proposals no longer shown, so they can still be undone. */
function Earlier({ sends }: { sends: SendView[] }) {
  const dryRun = useData((s) => s.overview?.dryRun ?? true);
  if (sends.length === 0) return null;
  return (
    <section className="flex flex-col gap-2">
      <p className="font-medium text-muted-foreground text-xs uppercase tracking-wide">
        Sent by BMO
      </p>
      {sends.map((s) => (
        <div key={s.id} className="flex flex-col gap-1 rounded-lg border border-border bg-card p-3">
          <div className="flex items-start justify-between gap-2">
            <p>{actionTitle(s.action)}</p>
            <Chip attention={s.state === "failed"}>{sendLabel(s.state, dryRun)}</Chip>
          </div>
          {s.sentAt && <p className="text-muted-foreground text-xs">Sent {clockTime(s.sentAt)}</p>}
          {s.error && <p className="text-destructive text-xs">{s.error}</p>}
          <div className="flex gap-1.5">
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
          </div>
        </div>
      ))}
    </section>
  );
}

/** Seconds left in the send buffer, ticking. */
function Countdown({ until }: { until: string }) {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 250);
    return () => clearInterval(id);
  }, []);
  const left = secondsLeft(until, now);
  return <>{left > 0 ? `Sending in ${left} s` : "Sending…"}</>;
}

function Failed({ a }: { a: AssessmentView }) {
  return (
    <div className="rounded-lg border border-attention/40 bg-attention-soft p-3 text-attention">
      {a.outcome === "tool_use"
        ? "The model tried to use a tool. Nothing it said is shown."
        : "AI couldn't read this. Triage it yourself, or wait for the thread to change."}
      <Footer a={a} />
    </div>
  );
}

function Assessed({ a, detail }: { a: AssessmentView; detail: Detail }) {
  const notice = useNav((s) => s.notice);
  const at = useNav((s) => focusedIndex(detail, s.action));
  return (
    <>
      {a.stale && (
        <p className="rounded-lg border border-attention/40 bg-attention-soft p-3 text-attention">
          This thread changed after the assessment. A new one is on the way.
        </p>
      )}
      <p className="leading-relaxed">{a.summary}</p>
      {a.verdict && <VerdictBox a={a} repo={detail.repo} />}
      <MoveBox move={a.move} />
      <dl className="flex flex-col gap-2">
        <dt className="font-medium text-muted-foreground text-xs uppercase tracking-wide">
          Blocker
        </dt>
        <dd>{a.blocker}</dd>
        <dt className="font-medium text-muted-foreground text-xs uppercase tracking-wide">
          Next step
        </dt>
        <dd>{a.nextStep}</dd>
      </dl>
      <div className="flex flex-col gap-2">
        <div className="flex items-center justify-between gap-2">
          <p className="font-medium text-muted-foreground text-xs uppercase tracking-wide">
            Proposed actions
          </p>
          {(a.proposals ?? []).length > 1 && (
            <span className="flex items-center gap-1 text-muted-foreground text-xs">
              <Keycap>⇧J</Keycap>
              <Keycap>⇧K</Keycap>
            </span>
          )}
        </div>
        {(a.proposals ?? []).length === 0 && (
          <p className="text-muted-foreground">Nothing to do right now.</p>
        )}
        {(a.proposals ?? []).map((p, i) => (
          <ProposalCard
            key={p.id}
            p={p}
            index={i}
            focused={!a.stale && i === at}
            disabled={a.stale}
          />
        ))}
        {notice && <p className="text-muted-foreground text-xs">{notice}</p>}
      </div>
      <Footer a={a} />
    </>
  );
}

function VerdictBox({ a, repo }: { a: AssessmentView; repo: string }) {
  const v = a.verdict;
  if (!v) return null;
  return (
    <div className="flex flex-col gap-2 rounded-lg border border-border bg-card p-3">
      <div className="flex items-center gap-2">
        <Chip attention={v.confidence < 0.6}>{verdictLabel(v.kind)}</Chip>
        <span className="text-muted-foreground text-xs">
          {Math.round(v.confidence * 100)}% sure
        </span>
      </div>
      {(v.evidence ?? []).map((e) => {
        const url = e.source === "code" ? evidenceURL(repo, a.codeAt, e.ref) : null;
        return (
          <figure key={`${e.ref}-${e.quote}`} className="flex flex-col gap-1">
            <blockquote className="border-border border-l-2 pl-2 font-mono text-xs">
              {e.quote}
            </blockquote>
            <figcaption className="text-muted-foreground text-xs">
              {url ? (
                <button
                  type="button"
                  onClick={() => void Browser.OpenURL(url)}
                  className="text-primary underline-offset-2 hover:underline"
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
    </div>
  );
}

function MoveBox({ move }: { move: Move }) {
  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-center gap-1.5">
        <Chip attention={move.who === "you"}>{moveLabel(move.who)}</Chip>
        {move.stalled && <Chip attention>stalled {move.idleDays} days</Chip>}
      </div>
      {(move.reasons ?? []).map((r) => (
        <p key={r} className="text-muted-foreground text-xs">
          {r}
        </p>
      ))}
    </div>
  );
}

function ProposalCard({
  p,
  index,
  focused,
  disabled,
}: {
  p: ProposalView;
  index: number;
  focused: boolean;
  disabled: boolean;
}) {
  const editing = useNav((s) => focused && s.editing);
  const draft = useNav((s) => s.draft);
  const dryRun = useData((s) => s.overview?.dryRun ?? true);
  const shown = p.edited ?? p.action;
  const text = editableText(shown);
  const isPending = p.decision === "pending";
  const send = p.send;
  const locked = inFlight(send) || send?.state === "queued"; // only undo applies

  const focus = () => {
    if (!disabled && !focused) useNav.setState({ action: index, editing: false });
  };
  const decideHere = (d: "approved" | "rejected" | "pending") => {
    useNav.setState({ action: index });
    void decide(d);
  };
  const startEdit = () => {
    if (!text) return;
    useNav.setState({ action: index, editing: true, draft: text.value });
  };

  return (
    // biome-ignore lint/a11y/useKeyWithClickEvents: ⇧J/⇧K move the focus from the keyboard
    <article
      onClick={focus}
      className={cn(
        "flex flex-col gap-2 rounded-lg border bg-card p-3",
        focused ? "border-primary ring-2 ring-primary/20" : "border-border",
        !disabled && !focused && "cursor-pointer",
        !isPending && !focused && "opacity-70",
      )}
    >
      <header className="flex items-start justify-between gap-2">
        <p className="font-medium">{actionTitle(shown)}</p>
        {!isPending && <Chip attention={send?.state === "failed"}>{decisionLabel(p, dryRun)}</Chip>}
        {shown.kind === "note" && <Chip>Private</Chip>}
      </header>
      <p className="text-muted-foreground text-xs">{shown.reason}</p>
      {send && <SendLine send={send} />}
      {editing ? (
        <textarea
          // biome-ignore lint/a11y/noAutofocus: the user just asked to edit this text
          autoFocus
          value={draft}
          onChange={(e) => useNav.setState({ draft: e.target.value })}
          onKeyDown={(e) => {
            if (e.key === "Enter" && e.metaKey) {
              e.preventDefault();
              void decide("edited", withText(p.action, draft));
            } else if (e.key === "Escape") {
              e.preventDefault();
              useNav.setState({ editing: false });
            }
          }}
          className="min-h-32 rounded-md border border-border bg-background p-2 font-mono text-xs"
        />
      ) : (
        text &&
        (shown.kind === "note" ? (
          <p className="whitespace-pre-wrap">{text.value}</p>
        ) : (
          <div className="rounded-md bg-muted/50 p-2">
            <Markdown text={text.value} />
          </div>
        ))
      )}
      {!disabled && (
        <div className="flex flex-wrap gap-1.5">
          {editing ? (
            <>
              <Button size="xs" onClick={() => void decide("edited", withText(p.action, draft))}>
                Save <Keycap>⌘↵</Keycap>
              </Button>
              <Button size="xs" variant="ghost" onClick={() => useNav.setState({ editing: false })}>
                Cancel <Keycap>esc</Keycap>
              </Button>
            </>
          ) : (
            <>
              {!locked && (isPending || p.decision === "rejected") ? (
                <Button size="xs" onClick={() => decideHere("approved")}>
                  Approve {focused && <Keycap>a</Keycap>}
                </Button>
              ) : null}
              {!locked && text && (
                <Button size="xs" variant="outline" onClick={startEdit}>
                  Edit {focused && <Keycap>e</Keycap>}
                </Button>
              )}
              {!locked && p.decision !== "rejected" && (
                <Button size="xs" variant="ghost" onClick={() => decideHere("rejected")}>
                  Reject {focused && <Keycap>x</Keycap>}
                </Button>
              )}
              {send?.state === "failed" && (
                <Button size="xs" variant="outline" onClick={() => void retrySend(send.id)}>
                  Retry {focused && <Keycap>r</Keycap>}
                </Button>
              )}
              {!isPending && send?.state !== "sending" && send?.state !== "undoing" && (
                <Button size="xs" variant="ghost" onClick={() => decideHere("pending")}>
                  {send?.state === "sent" ? "Undo on GitHub" : "Undo"}{" "}
                  {focused && <Keycap>u</Keycap>}
                </Button>
              )}
            </>
          )}
        </div>
      )}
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

function Footer({ a }: { a: AssessmentView }) {
  return (
    <div className="flex flex-col gap-1 border-border border-t pt-3 text-muted-foreground text-xs">
      <p>
        {a.model || "model"} · {a.attempts} {a.attempts === 1 ? "attempt" : "attempts"}
        {a.cost > 0 && ` · $${a.cost.toFixed(4)}`}
      </p>
      {a.noCode && <p>No code evidence: {a.noCode}</p>}
      <details>
        <summary className="cursor-pointer">What the model saw</summary>
        <pre className="mt-2 max-h-80 overflow-auto whitespace-pre-wrap rounded-md bg-muted/50 p-2 font-mono text-[11px]">
          {a.prompt}
        </pre>
      </details>
    </div>
  );
}
