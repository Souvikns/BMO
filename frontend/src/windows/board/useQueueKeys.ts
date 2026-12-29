import { Browser } from "@wailsio/runtime";
import { useEffect } from "react";
import { paneTabsFor, stepTab } from "@/lib/pane-tabs";
import { editableText } from "@/lib/proposals";
import { type QueueAction, queueKey } from "@/lib/queue-keys";
import {
  approveAndNext,
  dismiss,
  moveCursor,
  openSuggestions,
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
      const { search, help, hinting, editing, review } = useUI.getState();
      const action = queueKey(
        { key: e.key, meta: e.metaKey || e.ctrlKey, alt: e.altKey, typing },
        { search, help, writing: hinting || editing !== null, review },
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
    case "tab":
      if (detail) useUI.setState({ paneTab: stepTab(paneTabsFor(detail), ui.paneTab, a.delta) });
      return;
    case "back":
      if (ui.help) useUI.setState({ help: false });
      else useUI.setState({ hinting: false, editing: null });
      return;
    case "clearSearch":
      useUI.setState({ search: "" });
      return;
    case "tick": {
      const p = openSuggestions(detail).filter((s) => s.decision === "pending")[a.n - 1];
      // Ticking shows the suggestions, so the tick is never blind.
      if (p)
        useUI.setState((s) => ({
          unticked: { ...s.unticked, [p.id]: !s.unticked[p.id] },
          paneTab: "triage",
        }));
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
      // The reply is edited where the suggestions are.
      if (p && text) useUI.setState({ editing: p.id, draft: text.value, paneTab: "triage" });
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
      if (ui.open) useUI.setState({ hinting: true });
      return;
    case "undo":
      void undoLast();
      return;
    case "search":
      document.getElementById("queue-search")?.focus();
      return;
    case "review":
      useUI.setState({ review: true });
      return;
    case "help":
      useUI.setState({ help: !ui.help });
      return;
  }
}
