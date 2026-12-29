import { Browser } from "@wailsio/runtime";
import { useEffect } from "react";
import { editableText } from "@/lib/proposals";
import { type QueueAction, queueKey } from "@/lib/queue-keys";
import {
  approveAndNext,
  dismiss,
  moveCursor,
  openSuggestions,
  select,
  shownQueue,
  skip,
  undoLast,
  useData,
  useUI,
} from "./store";

/** Binds the queue's keys (docs/specs/2026-12-29-queue-design.md §3) while the queue is shown. */
export function useQueueKeys(): void {
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const t = e.target;
      const typing =
        t instanceof HTMLInputElement ||
        t instanceof HTMLTextAreaElement ||
        t instanceof HTMLSelectElement;
      const { focus, expanded, search, help } = useUI.getState();
      const action = queueKey(
        { key: e.key, meta: e.metaKey || e.ctrlKey, alt: e.altKey, typing },
        { focus, expanded, search, help },
      );
      if (!action) return;
      e.preventDefault();
      if (typing && t instanceof HTMLElement) t.blur();
      run(action);
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}

function run(a: QueueAction): void {
  const ui = useUI.getState();
  const detail = useData.getState().detail;
  const current = () =>
    ui.open
      ? shownQueue().find((i) => i.repo === ui.open?.repo && i.anchor === ui.open.anchor)
      : undefined;
  switch (a.kind) {
    case "move":
      moveCursor(a.delta);
      return;
    case "toggle":
      if (!ui.open) select(shownQueue()[0] ?? null, true);
      else useUI.setState({ expanded: !ui.expanded });
      return;
    case "focus":
      if (!ui.open) select(shownQueue()[0] ?? null);
      useUI.setState({ focus: true, expanded: false, help: false });
      return;
    case "back":
      if (ui.help) useUI.setState({ help: false });
      else if (ui.hinting || ui.editing !== null) useUI.setState({ hinting: false, editing: null });
      else if (ui.focus) useUI.setState({ focus: false, expanded: true });
      return;
    case "collapse":
      if (ui.hinting || ui.editing !== null) useUI.setState({ hinting: false, editing: null });
      else useUI.setState({ expanded: false });
      return;
    case "clearSearch":
      useUI.setState({ search: "" });
      return;
    case "tick": {
      const p = openSuggestions(detail).filter((s) => s.decision === "pending")[a.n - 1];
      if (p) useUI.setState((s) => ({ unticked: { ...s.unticked, [p.id]: !s.unticked[p.id] } }));
      return;
    }
    case "approve":
      void approveAndNext();
      return;
    case "edit": {
      const p = openSuggestions(detail).find(
        (s) => s.decision === "pending" && editableText(s.edited ?? s.action),
      );
      const text = p && editableText(p.edited ?? p.action);
      if (p && text)
        useUI.setState({ editing: p.id, draft: text.value, expanded: !ui.focus || ui.expanded });
      else useUI.setState({ notice: "No reply to edit here." });
      return;
    }
    case "skip":
      skip();
      return;
    case "dismiss": {
      const item = current();
      if (item) void dismiss({ repo: item.repo, anchor: item.anchor });
      return;
    }
    case "open": {
      const url = current()?.url;
      if (url) void Browser.OpenURL(url);
      return;
    }
    case "hint":
      if (ui.open) useUI.setState({ hinting: true, expanded: !ui.focus || ui.expanded });
      return;
    case "undo":
      void undoLast();
      return;
    case "search":
      document.getElementById("queue-search")?.focus();
      return;
    case "help":
      useUI.setState({ help: !ui.help });
      return;
  }
}
