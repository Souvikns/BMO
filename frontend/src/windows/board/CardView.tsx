import { cn } from "cn";
import { effortLabel } from "@/lib/board";
import { shortAge } from "@/lib/format";
import type { Card } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { CI, Label } from "./bits";
import { openCard, useColumns } from "./store";

/** One card: enough to decide whether to open it now. It shows no suggestions. */
export function CardView({ card, now }: { card: Card; now: Date }) {
  const columns = useColumns();
  const suggest = (card.suggest ?? [])
    .map((id) => columns.find((c) => c.id === id)?.name)
    .filter(Boolean);
  const kind = card.rogue ? "rogue PR" : card.kind === "pr" ? "PR" : "issue";
  return (
    <button
      type="button"
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData(
          "text/plain",
          JSON.stringify({ repo: card.repo, anchor: card.anchor }),
        );
        e.dataTransfer.effectAllowed = "move";
      }}
      onClick={() => openCard({ repo: card.repo, anchor: card.anchor })}
      className={cn(
        "flex w-full flex-col gap-1.5 rounded-lg border border-border border-l-[3px] bg-card p-3 text-left shadow-xs hover:border-primary/40",
        card.rogue ? "border-l-attention" : "border-l-transparent",
        card.reading === "reading" && "border-dashed",
      )}
    >
      <span className="truncate text-muted-foreground text-xs">
        {card.repo.split("/")[1]} #{card.anchor} · {kind} · {shortAge(card.createdAt, now)}
        {card.authorKind === "first-timer" && " · first-timer"}
        {card.authorKind === "bot" && " · bot"}
      </span>
      <span className="line-clamp-2 font-medium text-sm leading-snug">{card.title}</span>
      {(card.labels ?? []).length > 0 && (
        <span className="flex flex-wrap gap-1">
          {(card.labels ?? []).map((l) => (
            <Label key={l} repo={card.repo} name={l} />
          ))}
        </span>
      )}
      <Note card={card} />
      {(card.prs ?? []).map((p) => (
        <span key={p.number} className="flex items-center gap-1.5 text-muted-foreground text-xs">
          <span aria-hidden>↳</span> PR #{p.number}
          {p.draft && " · draft"} · <CI state={p.ci} />
          {p.conflicts && <span className="text-attention">· conflicts</span>}
          {(p.additions > 0 || p.deletions > 0) && (
            <span className="tabular-nums">
              · +{p.additions} −{p.deletions}
            </span>
          )}
        </span>
      ))}
      <Badges card={card} now={now} suggest={suggest as string[]} />
    </button>
  );
}

function Note({ card }: { card: Card }) {
  switch (card.reading) {
    case "reading":
      return <span className="text-muted-foreground text-xs italic">BMO is reading…</span>;
    case "unreadable":
      return <span className="text-attention text-xs">AI couldn't read this</span>;
    case "tool_use":
      return (
        <span className="text-security text-xs">Security flag: the model tried to use a tool</span>
      );
  }
  return card.note ? (
    <span className="text-muted-foreground text-xs leading-snug">{card.note}</span>
  ) : null;
}

function Badges({ card, now, suggest }: { card: Card; now: Date; suggest: string[] }) {
  const b: { text: string; attention?: boolean; title?: string }[] = [];
  if (card.effort) b.push({ text: `~${effortLabel(card.effort.level)}`, title: card.effort.why });
  if (card.pending > 0) b.push({ text: `${card.pending} to approve`, attention: true });
  if (card.needsDecision) b.push({ text: "needs a decision" });
  if ((card.prs ?? []).length > 1) b.push({ text: `${card.prs?.length} PRs`, attention: true });
  if (card.waiting)
    b.push({
      text: `@${card.waiting.who} waiting ${shortAge(card.waiting.since, now)}`,
      attention: true,
    });
  if (card.nudgeIn !== null && card.nudgeIn !== undefined)
    b.push({
      text: card.nudgeIn > 0 ? `Nudge in ${card.nudgeIn} d` : "Nudge due",
      attention: card.nudgeIn === 0,
    });
  if (card.stalled) b.push({ text: `stalled ${card.idleDays} d`, attention: true });
  if (card.moved) b.push({ text: "moved by you", title: "Stays here until the thread changes" });
  for (const s of suggest)
    b.push({
      text: `matches ${s}`,
      title: "This column is manual: drag the card there if you want",
    });
  if (b.length === 0) return null;
  return (
    <span className="flex flex-wrap gap-1">
      {b.map((x) => (
        <span
          key={x.text}
          title={x.title}
          className={cn(
            "rounded-full px-1.5 py-px text-[11px]",
            x.attention ? "bg-attention-soft text-attention" : "bg-muted text-muted-foreground",
          )}
        >
          {x.text}
        </span>
      ))}
    </span>
  );
}
