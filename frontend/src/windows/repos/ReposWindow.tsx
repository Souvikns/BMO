import { Window } from "@wailsio/runtime";
import { useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { LearnRepos } from "@/components/learn/LearnRepos";
import { RepoChooser } from "@/components/repo-picker/RepoChooser";
import { Button } from "@/components/ui/button";
import { WatchedList } from "./WatchedList";

type Phase =
  | { kind: "list" }
  | { kind: "add" }
  // repos: the ones to go through; undefined means every repo without confirmed labels.
  | { kind: "labels"; repos?: string[] };

/**
 * Watched Repos, opened from the tray: see what BMO watches, add repos (then
 * confirm their labels), edit labels or remove a repo. Esc goes back, then closes.
 */
export function ReposWindow() {
  const [phase, setPhase] = useState<Phase>({ kind: "list" });
  const toList = () => setPhase({ kind: "list" });

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      // Esc inside a text field shouldn't throw away the user's edits.
      if ((e.target as HTMLElement).tagName === "INPUT" && phase.kind === "labels") return;
      if (phase.kind === "list") void Window.Close();
      else setPhase({ kind: "list" });
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [phase]);

  const back = (
    <Button variant="ghost" onClick={toList}>
      Back <Keycap>esc</Keycap>
    </Button>
  );

  return (
    <main className="flex h-screen flex-col gap-6 px-6 pb-6">
      <div className="titlebar -mx-6 -mb-6 h-9 shrink-0" />
      {phase.kind === "list" && (
        <WatchedList
          onAdd={() => setPhase({ kind: "add" })}
          onEditLabels={(repo) => setPhase({ kind: "labels", repos: [repo] })}
        />
      )}
      {phase.kind === "add" && (
        <>
          <div>
            <h2 className="font-semibold text-lg">Add repos</h2>
            <p className="text-muted-foreground text-sm">
              Repos you can triage that BMO isn't watching yet.
            </p>
          </div>
          <RepoChooser
            mode="add"
            confirmLabel="Add and confirm labels"
            onSaved={() => setPhase({ kind: "labels" })}
            footerStart={back}
          />
        </>
      )}
      {phase.kind === "labels" && (
        <LearnRepos repos={phase.repos} onDone={toList} footerStart={back} />
      )}
    </main>
  );
}
