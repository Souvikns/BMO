import { RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";
import { RepoPicker } from "./RepoPicker";
import { useRepoChoices } from "./useRepoChoices";

interface RepoChooserProps {
  /** Label of the confirm button, e.g. "Start watching" or "Save". */
  confirmLabel: string;
  /** Runs after the choice is saved. */
  onSaved: () => void;
  /** Extra footer content on the left, e.g. a Back button. */
  footerStart?: React.ReactNode;
  /** "replace" sets the whole watched list; "add" only adds repos not yet watched. */
  mode?: "replace" | "add";
}

/**
 * The repo picker with loading, error and save handling. Shared by first run
 * and the Watched Repos window. ⌘↵ saves.
 */
export function RepoChooser({
  confirmLabel,
  onSaved,
  footerStart,
  mode = "replace",
}: RepoChooserProps) {
  const { choices, reload, setSelected } = useRepoChoices(mode);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  const count = choices.state === "ready" ? choices.selected.size : 0;

  async function save() {
    if (choices.state !== "ready" || count === 0 || saving) return;
    setSaving(true);
    setSaveError("");
    try {
      const names = [...choices.selected].sort();
      if (mode === "add") await Setup.AddWatchedRepos(names);
      else await Setup.SaveWatchedRepos(names);
      onSaved();
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  }

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === "Enter" && e.metaKey) {
        e.preventDefault();
        void save();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      {choices.state === "loading" && (
        <p className="flex-1 py-12 text-center text-muted-foreground text-sm">
          Loading your repos…
        </p>
      )}
      {choices.state === "error" && (
        <div className="flex flex-1 flex-col items-center gap-3 py-12 text-center text-sm">
          <p>Couldn't load your repos.</p>
          <p className="max-w-md text-muted-foreground">{choices.message}</p>
          <Button variant="outline" onClick={() => void reload()}>
            <RefreshCw /> Try again
          </Button>
        </div>
      )}
      {choices.state === "ready" && (
        <RepoPicker
          list={choices.list}
          viewer={choices.viewer}
          selected={choices.selected}
          onChange={setSelected}
        />
      )}

      <footer className="flex items-center gap-3">
        {footerStart}
        <span className="flex-1 text-muted-foreground text-sm">
          {saveError || (count === 0 ? "Pick at least one repo." : `${count} selected`)}
        </span>
        <Button onClick={() => void save()} disabled={count === 0 || saving}>
          {confirmLabel}
          <Keycap className="border-primary-foreground/30 bg-transparent text-primary-foreground">
            ⌘↵
          </Keycap>
        </Button>
      </footer>
    </div>
  );
}
