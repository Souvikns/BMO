import { useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { LearnRepos } from "@/components/learn/LearnRepos";
import { RepoChooser } from "@/components/repo-picker/RepoChooser";
import { Button } from "@/components/ui/button";
import { StalePolicyForm } from "./StalePolicyForm";
import { WatchedList } from "./WatchedList";

type Phase =
  | { kind: "list" }
  | { kind: "add" }
  // repos: the ones to go through; undefined means every repo without confirmed labels.
  | { kind: "labels"; repos?: string[] }
  | { kind: "policy"; repo: string };

/**
 * Settings → Repos: see what BMO watches, add repos (then confirm their
 * labels), edit a repo's labels or stale policy, or remove it. Esc goes back
 * to the list; on the list, the window closes it.
 */
export function ReposTab() {
  const [phase, setPhase] = useState<Phase>({ kind: "list" });
  const toList = () => setPhase({ kind: "list" });

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key !== "Escape" || e.defaultPrevented || phase.kind === "list") return;
      // Esc inside a text field shouldn't throw away the user's edits.
      if ((e.target as HTMLElement).tagName === "INPUT" && phase.kind !== "add") return;
      e.preventDefault();
      setPhase({ kind: "list" });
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
    <div className="flex min-h-0 flex-1 flex-col gap-6">
      {phase.kind === "list" && (
        <WatchedList
          onAdd={() => setPhase({ kind: "add" })}
          onEditLabels={(repo) => setPhase({ kind: "labels", repos: [repo] })}
          onEditPolicy={(repo) => setPhase({ kind: "policy", repo })}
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
      {phase.kind === "policy" && (
        <StalePolicyForm repo={phase.repo} onDone={toList} footerStart={back} />
      )}
    </div>
  );
}
