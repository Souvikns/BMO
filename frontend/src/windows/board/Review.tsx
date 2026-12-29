import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import { CheckCheck, CircleDot, GitPullRequest, Send } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { actionTitle, editableText, withText } from "@/lib/proposals";
import { sendableIDs, stagedCount } from "@/lib/review";
import type {
  StagedChange,
  StagedThread,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { editStaged, sendAll, unstage, useData, useUI } from "./store";

/** The floating count of approved changes, bottom right; opens the review. */
export function ReviewPill() {
  const staged = useData((s) => s.staged);
  const open = useUI((s) => s.review);
  const n = stagedCount(staged);
  if (n === 0 || open) return null;
  return (
    <button
      type="button"
      onClick={() => useUI.setState({ review: true })}
      className="fixed right-6 bottom-20 z-10 flex items-center gap-2 rounded-full bg-passing py-2.5 pr-4 pl-3 font-medium text-background text-sm shadow-lg hover:brightness-110"
    >
      <span className="flex size-6 items-center justify-center rounded-full bg-background/20 font-semibold text-xs tabular-nums">
        {n}
      </span>
      {n === 1 ? "change approved" : "changes approved"}
      <span className="opacity-80">· Review</span>
      <kbd className="rounded bg-background/20 px-1.5 text-[10px]">R</kbd>
    </button>
  );
}

/**
 * The last look before GitHub (docs/specs/2026-12-30-approve-review-design.md):
 * every approved change by thread, to drop or edit, then Send all.
 */
export function ReviewOverlay() {
  const open = useUI((s) => s.review);
  const staged = useData((s) => s.staged);
  const dryRun = useData((s) => s.overview?.dryRun ?? true);
  const [sending, setSending] = useState(false);
  const sendable = sendableIDs(staged).length;

  useEffect(() => {
    if (!open) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape" && !e.defaultPrevented) {
        e.preventDefault();
        useUI.setState({ review: false });
      } else if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
        e.preventDefault();
        void go();
      }
    }
    async function go() {
      setSending(true);
      await sendAll();
      setSending(false);
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  if (!open) return null;
  return (
    <div className="fixed inset-0 z-30 flex items-center justify-center bg-foreground/30 p-8">
      <div className="flex h-full max-h-[52rem] w-full max-w-4xl flex-col overflow-hidden rounded-xl border border-border bg-background shadow-2xl">
        <header className="flex items-center gap-3 border-border border-b px-6 py-4">
          <CheckCheck className="size-5 text-passing" />
          <div className="flex flex-col">
            <h2 className="font-semibold text-lg">Review before sending</h2>
            <p className="text-muted-foreground text-xs">
              Nothing has reached GitHub yet. Drop or edit anything, then Send all.
            </p>
          </div>
          <span className="flex-1" />
          <Button variant="ghost" size="sm" onClick={() => useUI.setState({ review: false })}>
            Close <span className="ml-1 text-[10px] opacity-60">Esc</span>
          </Button>
        </header>
        <div className="min-h-0 flex-1 overflow-y-auto bg-muted/40 px-6 py-5">
          {staged.length === 0 ? (
            <p className="py-16 text-center text-muted-foreground text-sm">
              Nothing approved. A in the queue approves a thread's ticked suggestions.
            </p>
          ) : (
            <ul className="flex flex-col gap-4">
              {staged.map((t) => (
                <ThreadCard key={`${t.repo}#${t.anchor}`} t={t} />
              ))}
            </ul>
          )}
        </div>
        <footer className="flex items-center gap-3 border-border border-t px-6 py-3">
          <p className="text-muted-foreground text-xs">
            Each change still waits 10 s and can be undone from its thread.
            {dryRun && " Dry run: logged, not sent."}
          </p>
          <span className="flex-1" />
          <Button disabled={sendable === 0 || sending} onClick={() => void sendAll()}>
            <Send className="size-4" />
            Send all {sendable > 0 && sendable}
            <span className="ml-1 text-[10px] opacity-60">⌘⏎</span>
          </Button>
        </footer>
      </div>
    </div>
  );
}

function ThreadCard({ t }: { t: StagedThread }) {
  const changes = t.changes ?? [];
  const Icon = t.kind === "pr" ? GitPullRequest : CircleDot;
  return (
    <li
      className={cn(
        "flex flex-col rounded-lg border bg-card shadow-xs",
        t.stale ? "border-attention/50" : "border-border",
      )}
    >
      <header className="flex items-center gap-2 border-border border-b px-4 py-2.5">
        <Icon className="size-4 shrink-0 text-muted-foreground" />
        <button
          type="button"
          onClick={() => t.url && void Browser.OpenURL(t.url)}
          className="min-w-0 flex-1 truncate text-left font-medium text-sm hover:underline"
        >
          {t.title || "(thread no longer synced)"}
        </button>
        <span className="shrink-0 text-muted-foreground text-xs tabular-nums">
          {t.repo} #{t.anchor}
        </span>
        <Button size="xs" variant="ghost" onClick={() => void unstage(changes.map((c) => c.id))}>
          Drop all
        </Button>
      </header>
      {t.stale && (
        <p className="border-border border-b bg-attention/10 px-4 py-2 text-attention text-xs">
          Changed since you approved it: Send all leaves it out. BMO reads it again and puts fresh
          suggestions in the queue.
        </p>
      )}
      <ul className="flex flex-col divide-y divide-border">
        {changes.map((c) => (
          <ChangeRow key={c.id} c={c} />
        ))}
      </ul>
    </li>
  );
}

function ChangeRow({ c }: { c: StagedChange }) {
  const text = editableText(c.action);
  const [draft, setDraft] = useState<string | null>(null);
  return (
    <li className="flex flex-col gap-2 px-4 py-3 text-sm">
      <div className="flex items-center gap-2">
        <span className="min-w-0 flex-1 font-medium">{actionTitle(c.action)}</span>
        {c.edited && <span className="text-muted-foreground text-xs">edited</span>}
        {text && draft === null && (
          <Button size="xs" variant="ghost" onClick={() => setDraft(text.value)}>
            Edit
          </Button>
        )}
        <Button size="xs" variant="ghost" onClick={() => void unstage([c.id])}>
          Drop
        </Button>
      </div>
      {text &&
        (draft === null ? (
          <blockquote className="whitespace-pre-wrap rounded-md border border-border bg-muted/50 px-3 py-2 text-sm">
            {text.value}
          </blockquote>
        ) : (
          <div className="flex flex-col gap-2">
            <textarea
              // biome-ignore lint/a11y/noAutofocus: the user just pressed Edit
              autoFocus
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                // Esc cancels the edit, not the review.
                if (e.key === "Escape") {
                  e.preventDefault();
                  setDraft(null);
                }
              }}
              rows={Math.min(12, Math.max(3, draft.split("\n").length + 1))}
              className="w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
            />
            <div className="flex gap-2">
              <Button
                size="xs"
                disabled={!draft.trim()}
                onClick={() => {
                  void editStaged(c.id, withText(c.action, draft));
                  setDraft(null);
                }}
              >
                Save
              </Button>
              <Button size="xs" variant="ghost" onClick={() => setDraft(null)}>
                Cancel
              </Button>
            </div>
          </div>
        ))}
    </li>
  );
}
