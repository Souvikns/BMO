import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { Check, CircleDashed, X } from "lucide-react";
import { bugLines, type CheckState, reviewOrder } from "@/lib/flow";
import { evidenceURL } from "@/lib/proposals";
import type {
  AssessmentView,
  Detail,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Evidence } from "../../../bindings/github.com/Souvikns/BMO/internal/proposal/models";

const heading = "font-medium text-muted-foreground text-xs uppercase tracking-wide";

/** Where the thread stands: a recap when it has history. Empty before BMO wrote one. */
export function Standing({ a }: { a: AssessmentView }) {
  if (!a.standing) return null;
  return (
    <section className="flex flex-col gap-1">
      <p className={heading}>Where it stands</p>
      <p className="leading-relaxed">{a.standing}</p>
    </section>
  );
}

const icons: Record<CheckState, typeof Check> = { ok: Check, no: X, open: CircleDashed };
const tones: Record<CheckState, string> = {
  ok: "text-passing",
  no: "text-attention",
  open: "text-muted-foreground",
};

/** A bug report's checks: steps, reproducible (with the code), will the reporter fix it. */
export function BugChecks({ a, detail }: { a: AssessmentView; detail: Detail }) {
  const b = a.bug;
  if (!b) return null;
  return (
    <section className="flex flex-col gap-2">
      <p className={heading}>Bug checks</p>
      <ul className="flex flex-col gap-1">
        {bugLines(b, a).map((l) => {
          const Icon = icons[l.state];
          return (
            <li key={l.label} className="flex items-start gap-2">
              <Icon className={cn("mt-0.5 size-4 shrink-0", tones[l.state])} />
              <span className="w-24 shrink-0 text-muted-foreground">{l.label}</span>
              <span className="min-w-0 flex-1">{l.answer}</span>
            </li>
          );
        })}
      </ul>
      {b.why && <p className="text-muted-foreground text-xs">{b.why}</p>}
      <EvidenceList evidence={b.evidence ?? []} repo={detail.repo} codeAt={a.codeAt} />
    </section>
  );
}

/** Each PR's light review, the one to review first on top. */
export function PRReviews({ a, detail }: { a: AssessmentView; detail: Detail }) {
  const reviews = reviewOrder(a.prReviews);
  if (reviews.length === 0) return null;
  const prs = new Map((detail.prDetails ?? []).map((p) => [p.number, p]));
  return (
    <section className="flex flex-col gap-2">
      <p className={heading}>Pull requests</p>
      {reviews.map((r) => {
        const pr = prs.get(r.number);
        return (
          <article
            key={r.number}
            className={cn(
              "flex flex-col gap-1.5 rounded-lg border bg-card p-3",
              r.first ? "border-primary/40" : "border-border",
            )}
          >
            <header className="flex items-baseline gap-2">
              <button
                type="button"
                onClick={() => pr?.url && void Browser.OpenURL(pr.url)}
                className="min-w-0 flex-1 truncate text-left font-medium hover:underline"
              >
                #{r.number} {pr?.title}
              </button>
              {r.first && (
                <span className="shrink-0 rounded bg-primary/10 px-1.5 py-0.5 text-primary text-xs">
                  Review first
                </span>
              )}
            </header>
            <p>
              <span className="text-muted-foreground">Does: </span>
              {r.does}
            </p>
            <div>
              <p className="text-muted-foreground">Check yourself:</p>
              <ul className="list-disc pl-5">
                {(r.check ?? []).map((c) => (
                  <li key={c}>{c}</li>
                ))}
              </ul>
            </div>
          </article>
        );
      })}
    </section>
  );
}

/** Quotes the model rested its judgment on; code quotes link to the line on GitHub. */
export function EvidenceList({
  evidence,
  repo,
  codeAt,
}: {
  evidence: Evidence[];
  repo: string;
  codeAt: string;
}) {
  if (evidence.length === 0) return null;
  return (
    <div className="flex flex-col gap-2">
      {evidence.map((e) => {
        const url = e.source === "code" ? evidenceURL(repo, codeAt, e.ref) : null;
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
    </div>
  );
}
