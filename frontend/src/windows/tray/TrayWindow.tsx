import { Events } from "@wailsio/runtime";
import { cn } from "cn";
import { type ReactNode, useCallback, useEffect, useState } from "react";
import { headline, syncLine } from "@/lib/tray";
import { UPDATE_SHOW } from "@/lib/update";
import type { TraySummary } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import * as Tray from "../../../bindings/github.com/Souvikns/BMO/internal/app/tray";
import * as Updates from "../../../bindings/github.com/Souvikns/BMO/internal/app/updates";

// Must match app.EventBoardChanged in Go.
const BOARD_CHANGED = "board:changed";

/**
 * The menu bar popover (docs/ux-spec.md §6.1): answers "do I need to look?"
 * in one second. Every row opens the board on that column or repo.
 */
export function TrayWindow() {
  const [summary, setSummary] = useState<TraySummary | null>(null);
  const [error, setError] = useState("");
  const [update, setUpdate] = useState("");
  const [now, setNow] = useState(() => new Date());

  const load = useCallback(async () => {
    try {
      setSummary(await Tray.Summary());
      setError("");
      setUpdate((await Updates.Latest())?.version ?? "");
    } catch (e) {
      setError(String(e));
    }
    setNow(new Date());
  }, []);

  useEffect(() => {
    void load();
    const off = Events.On(BOARD_CHANGED, () => void load());
    // The popover is shown again and again without reloading: refresh on show.
    const onFocus = () => void load();
    window.addEventListener("focus", onFocus);
    return () => {
      off();
      window.removeEventListener("focus", onFocus);
    };
  }, [load]);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.metaKey && e.key === "r") {
        e.preventDefault();
        void Tray.SyncNow();
      } else if (e.metaKey && e.key === ",") {
        e.preventDefault();
        void Tray.OpenSettings();
      } else if (e.metaKey && e.key === "q") {
        e.preventDefault();
        void Tray.Quit();
      } else if (e.key === "Enter") {
        e.preventDefault();
        void Tray.OpenBoard("", "");
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const problem = error || summary?.status.error;

  return (
    <main className="flex h-screen select-none flex-col bg-popover/90 text-popover-foreground text-sm">
      <section className="px-4 pt-4 pb-2">
        <p className="font-semibold text-base">{summary ? headline(summary.needYou) : "BMO"}</p>
        <p className="text-muted-foreground text-xs">
          {summary ? syncLine(summary.status, now) : "Loading…"}
        </p>
        {problem && (
          <p className="mt-1 truncate text-destructive text-xs" title={problem}>
            Problem: {problem}
          </p>
        )}
      </section>

      {summary && (
        <section className="px-2 pb-2">
          {(summary.views ?? []).map((v) => (
            <Row key={v.column} onClick={() => void Tray.OpenBoard("", v.column)} count={v.count}>
              {v.name}
            </Row>
          ))}
          <Row muted onClick={() => void Tray.OpenBoard("", "waiting")} count={summary.waiting}>
            Waiting on author
          </Row>
          {update && (
            <button
              type="button"
              onClick={() => {
                void Events.Emit(UPDATE_SHOW);
                void Tray.OpenBoard("", "");
              }}
              className="flex w-full items-center justify-between gap-3 rounded-md px-2 py-1 text-left font-medium text-primary hover:bg-accent"
            >
              <span>Update ready: BMO {update}</span>
              <span className="text-xs">Install…</span>
            </button>
          )}
          {summary.rogue > 0 && (
            <Row attention onClick={() => void Tray.OpenBoard("", "")} count={summary.rogue}>
              Rogue PRs (no linked issue)
            </Row>
          )}
        </section>
      )}

      {summary && (summary.repos ?? []).length > 0 && (
        <section className="min-h-0 flex-1 overflow-y-auto border-border border-t px-2 py-2">
          <p className="px-2 pb-1 font-medium text-[11px] text-muted-foreground uppercase tracking-wide">
            Repos
          </p>
          {(summary.repos ?? []).map((r) => (
            <Row
              key={r.repo}
              onClick={() => void Tray.OpenBoard(r.repo, "")}
              count={r.needYou}
              zero="all caught up"
            >
              {r.repo}
            </Row>
          ))}
        </section>
      )}

      <nav className="mt-auto border-border border-t px-2 py-2">
        <Action onClick={() => void Tray.OpenBoard("", "")} keys="↵">
          Open Board
        </Action>
        <Action
          onClick={() => void Tray.SyncNow()}
          keys="⌘R"
          disabled={summary?.status.syncing ?? false}
        >
          Sync now
        </Action>
        <Action onClick={() => void Tray.OpenSettings()} keys="⌘,">
          Settings
        </Action>
        <Action onClick={() => void Tray.Quit()} keys="⌘Q">
          Quit BMO
        </Action>
      </nav>
    </main>
  );
}

function Row(props: {
  children: ReactNode;
  count: number;
  onClick: () => void;
  muted?: boolean;
  attention?: boolean;
  zero?: string;
}) {
  return (
    <button
      type="button"
      onClick={props.onClick}
      className={cn(
        "flex w-full items-center justify-between gap-3 rounded-md px-2 py-1 text-left hover:bg-accent",
        props.muted && "text-muted-foreground",
      )}
    >
      <span className="min-w-0 truncate">{props.children}</span>
      <span
        className={cn(
          "shrink-0 tabular-nums",
          props.attention && "font-medium text-attention",
          props.count === 0 && "text-muted-foreground",
        )}
      >
        {props.count === 0 && props.zero ? props.zero : props.count}
      </span>
    </button>
  );
}

function Action(props: {
  children: ReactNode;
  keys: string;
  onClick: () => void;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      onClick={props.onClick}
      disabled={props.disabled}
      className="flex w-full items-center justify-between rounded-md px-2 py-1 text-left hover:bg-accent disabled:opacity-50"
    >
      <span>{props.children}</span>
      <span className="text-muted-foreground text-xs">{props.keys}</span>
    </button>
  );
}
