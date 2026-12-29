import { cn } from "cn";
import {
  CircleDot,
  Clock3,
  GitPullRequest,
  Inbox,
  type LucideIcon,
  Mountain,
  RefreshCw,
  Scale,
  Timer,
  Zap,
} from "lucide-react";
import { useEffect, useRef } from "react";
import { effortLabel } from "@/lib/board";
import { shortAge } from "@/lib/format";
import { effortLook } from "@/lib/kinds";
import { progress, type Section, same, shortRef } from "@/lib/queue";
import type { QueueItem } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { select, useUI } from "./store";

const EFFORT_ICONS: Record<string, LucideIcon> = {
  "2m": Zap,
  "15m": Timer,
  "1h": Clock3,
  big: Mountain,
  unread: Inbox,
};

/** The queue's left column: progress, then each group's threads, two lines each, like a mail list. */
export function QueueRail({ shown, groups }: { shown: QueueItem[]; groups: Section[] }) {
  const open = useUI((s) => s.open);
  return (
    <nav className="flex w-[360px] shrink-0 flex-col border-border border-r bg-background">
      <p className="border-border border-b px-4 py-2 text-muted-foreground text-xs">
        {progress(shown, open)}
      </p>
      <div className="min-h-0 flex-1 overflow-y-auto pb-2">
        {groups.map((g) => {
          const Icon = EFFORT_ICONS[g.id] ?? Inbox;
          const look = effortLook(g.id);
          return (
            <section key={g.id} aria-label={g.label} className="mt-3 first:mt-0">
              <h2 className="sticky top-0 z-10 bg-background px-2 pt-2 pb-1.5">
                <span
                  className={cn(
                    "flex items-center gap-2 rounded-md border-current border-l-4 px-2.5 py-1.5 font-semibold text-xs uppercase tracking-wide",
                    look.tint,
                    look.text,
                  )}
                >
                  <Icon className="size-4" />
                  {g.label}
                  <span className="ml-auto rounded-full bg-background px-2 py-0.5 font-medium text-[11px] tabular-nums">
                    {g.items.length}
                  </span>
                </span>
              </h2>
              <ul>
                {g.items.map((i) => (
                  <RailRow key={`${i.repo}#${i.anchor}`} item={i} />
                ))}
              </ul>
            </section>
          );
        })}
      </div>
    </nav>
  );
}

function RailRow({ item }: { item: QueueItem }) {
  const row = `${item.repo}#${item.anchor}`;
  const selected = useUI((s) => same(s.open, item));
  const approved = useUI((s) => !!s.approved[row]);
  const seen = useUI((s) => !!s.seen[row]);
  const ref = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (selected) ref.current?.scrollIntoView({ block: "nearest" });
  }, [selected]);
  const KindIcon = item.rogue ? GitPullRequest : CircleDot;
  const changed = item.reading === "reading" && item.group !== "unread";
  const prs = (item.prs ?? []).length;
  return (
    <li ref={ref} className="scroll-mt-14 px-2">
      <button
        type="button"
        onClick={() => select(item)}
        aria-current={selected || undefined}
        className={cn(
          "flex w-full items-start gap-2.5 rounded-md border-l-2 px-2.5 py-2 text-left",
          selected ? "border-primary bg-primary/10" : "border-transparent hover:bg-muted",
          approved && "opacity-50",
        )}
      >
        <span
          title={item.rogue ? "Rogue PR: a pull request with no issue" : "Issue"}
          className={cn(
            "mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full",
            item.rogue ? "bg-attention/12 text-attention" : "bg-muted text-muted-foreground",
          )}
        >
          <KindIcon className="size-4" />
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="flex items-start gap-2">
            <span
              className={cn(
                "line-clamp-2 min-w-0 flex-1 text-sm leading-snug",
                !seen && !approved && "font-semibold",
              )}
            >
              {item.title}
            </span>
            <EffortChip level={item.effort?.level ?? ""} />
          </span>
          <span className="flex items-center gap-2 text-muted-foreground text-xs">
            <span className="tabular-nums">
              {shortRef(item)} · {shortAge(item.createdAt, new Date())}
            </span>
            {prs > 0 && (
              <span
                className="flex items-center gap-0.5"
                title={`${prs} linked PR${prs > 1 ? "s" : ""}`}
              >
                <GitPullRequest className="size-3" />
                {prs}
              </span>
            )}
            {item.rogue && <span className="text-attention">rogue PR</span>}
            {item.needsDecision && (
              <span className="flex items-center gap-0.5" title="Needs a yes/no or a design">
                <Scale className="size-3" />
                decision
              </span>
            )}
            <span className="flex-1" />
            {approved ? (
              <span>Approved · U undoes</span>
            ) : changed ? (
              <span
                className="flex items-center gap-0.5 text-attention"
                title="Changed, re-reading"
              >
                <RefreshCw className="size-3" />
                re-reading
              </span>
            ) : null}
          </span>
        </span>
      </button>
    </li>
  );
}

/** How long the thread takes you, with its icon and colour; nothing before BMO has read it. */
function EffortChip({ level }: { level: string }) {
  if (!level) return null;
  const Icon = EFFORT_ICONS[level] ?? Clock3;
  const look = effortLook(level);
  return (
    <span
      title={`About ${effortLabel(level)} of your time`}
      className={cn(
        "flex shrink-0 items-center gap-0.5 rounded-full px-1.5 py-0.5 font-medium text-[11px] tabular-nums",
        look.tint,
        look.text,
      )}
    >
      <Icon className="size-3" />
      {effortLabel(level)}
    </span>
  );
}
