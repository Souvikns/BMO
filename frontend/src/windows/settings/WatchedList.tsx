import { Plus, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { timeAgo } from "@/lib/repos";
import type { WatchedRepo } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";

type Loaded =
  | { state: "loading" }
  | { state: "error"; message: string }
  | { state: "ready"; repos: WatchedRepo[] };

interface WatchedListProps {
  onAdd: () => void;
  onEditLabels: (fullName: string) => void;
  onEditPolicy: (fullName: string) => void;
}

/**
 * The repos BMO watches, with each one's label status. Keyboard: a adds,
 * ↑↓ or j k move, e edits labels, p edits the stale policy, ⌫ removes (then
 * ↵ to confirm, esc to keep).
 */
export function WatchedList({ onAdd, onEditLabels, onEditPolicy }: WatchedListProps) {
  const [loaded, setLoaded] = useState<Loaded>({ state: "loading" });
  const [confirming, setConfirming] = useState<string | null>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const now = useMemo(() => new Date(), []);

  const load = useCallback(async () => {
    try {
      setLoaded({ state: "ready", repos: (await Setup.WatchedRepoSummaries()) ?? [] });
    } catch (err) {
      setLoaded({ state: "error", message: err instanceof Error ? err.message : String(err) });
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function remove(fullName: string) {
    setConfirming(null);
    try {
      await Setup.RemoveWatchedRepo(fullName);
    } finally {
      await load();
    }
  }

  // The repo whose row holds keyboard focus, if any.
  function focusedRepo(): string | null {
    const row = (document.activeElement as HTMLElement | null)?.closest<HTMLElement>("[data-repo]");
    return row?.dataset.repo ?? null;
  }

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      if (confirming) {
        if (e.key === "Escape") {
          e.preventDefault();
          setConfirming(null);
        }
        if (e.key === "Enter") {
          e.preventDefault();
          void remove(confirming);
        }
        return;
      }
      const repo = focusedRepo();
      if (e.key === "a") {
        e.preventDefault();
        onAdd();
      } else if (e.key === "e" && repo) {
        e.preventDefault();
        onEditLabels(repo);
      } else if (e.key === "p" && repo) {
        e.preventDefault();
        onEditPolicy(repo);
      } else if (e.key === "Backspace" && repo) {
        e.preventDefault();
        setConfirming(repo);
      } else if (["ArrowDown", "ArrowUp", "j", "k"].includes(e.key)) {
        const rows = [
          ...(listRef.current?.querySelectorAll<HTMLElement>("[data-repo] button") ?? []),
        ];
        const firstPerRow = rows.filter((b) => b.dataset.primary === "true");
        const i = firstPerRow.findIndex((b) =>
          b.closest("[data-repo]")?.contains(document.activeElement),
        );
        const down = e.key === "ArrowDown" || e.key === "j";
        const next = firstPerRow[i === -1 ? 0 : down ? i + 1 : i - 1];
        if (next) {
          e.preventDefault();
          next.focus();
        }
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <div className="flex items-end justify-between gap-4">
        <div>
          <h2 className="font-semibold text-lg">Watched repos</h2>
          <p className="text-muted-foreground text-sm">
            BMO polls these repos and drafts triage for new items.
          </p>
        </div>
        <Button onClick={onAdd}>
          <Plus /> Add repos
          <Keycap className="border-primary-foreground/30 bg-transparent text-primary-foreground">
            a
          </Keycap>
        </Button>
      </div>

      {loaded.state === "loading" && (
        <p className="py-12 text-center text-muted-foreground text-sm">Loading…</p>
      )}
      {loaded.state === "error" && (
        <div className="flex flex-col items-center gap-3 py-12 text-center text-sm">
          <p className="text-muted-foreground">{loaded.message}</p>
          <Button variant="outline" onClick={() => void load()}>
            <RefreshCw /> Try again
          </Button>
        </div>
      )}
      {loaded.state === "ready" && loaded.repos.length === 0 && (
        <p className="py-12 text-center text-muted-foreground text-sm">
          You're not watching any repos yet.
        </p>
      )}
      {loaded.state === "ready" && loaded.repos.length > 0 && (
        <ul
          ref={listRef}
          className="min-h-0 flex-1 overflow-y-auto rounded-lg border border-border bg-card"
        >
          {loaded.repos.map((r) => (
            <li
              key={r.fullName}
              data-repo={r.fullName}
              className="flex items-center gap-3 border-border border-b px-3 py-2.5 last:border-b-0 has-focus-visible:bg-muted/60"
            >
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm">
                  <span className="text-muted-foreground">{r.fullName.split("/")[0]}/</span>
                  <span className="font-medium">{r.fullName.split("/")[1]}</span>
                </span>
                <span className="block text-muted-foreground text-xs">
                  added {timeAgo(r.addedAt, now)}
                </span>
              </span>
              {confirming === r.fullName ? (
                <>
                  <span className="text-sm">Stop watching and forget its labels?</span>
                  <Button variant="ghost" size="sm" onClick={() => setConfirming(null)}>
                    Keep <Keycap>esc</Keycap>
                  </Button>
                  <Button variant="destructive" size="sm" onClick={() => void remove(r.fullName)}>
                    Remove <Keycap>↵</Keycap>
                  </Button>
                </>
              ) : (
                <>
                  {r.learned ? (
                    <span className="text-muted-foreground text-xs tabular-nums">
                      AI may use {r.aiLabels} of {r.labels} labels
                    </span>
                  ) : (
                    <Badge variant="outline">Labels not confirmed</Badge>
                  )}
                  <Button
                    variant="outline"
                    size="sm"
                    data-primary="true"
                    onClick={() => onEditLabels(r.fullName)}
                  >
                    {r.learned ? "Edit labels" : "Confirm labels"} <Keycap>e</Keycap>
                  </Button>
                  <Button variant="outline" size="sm" onClick={() => onEditPolicy(r.fullName)}>
                    Stale policy <Keycap>p</Keycap>
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => setConfirming(r.fullName)}>
                    Remove <Keycap>⌫</Keycap>
                  </Button>
                </>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
