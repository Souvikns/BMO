import { Window } from "@wailsio/runtime";
import { useEffect } from "react";
import { Keycap } from "@/components/Keycap";
import { RepoChooser } from "@/components/repo-picker/RepoChooser";
import { Button } from "@/components/ui/button";

function close() {
  void Window.Close();
}

/** Watched Repos, opened from the tray: change which repos BMO watches. Esc closes. */
export function ReposWindow() {
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape" && !e.defaultPrevented) close();
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    <main className="flex h-screen flex-col gap-6 p-6">
      <div>
        <h2 className="font-semibold text-lg">Watched repos</h2>
        <p className="text-muted-foreground text-sm">
          BMO polls these repos and drafts triage for new items.
        </p>
      </div>
      <RepoChooser
        confirmLabel="Save"
        onSaved={close}
        footerStart={
          <Button variant="ghost" onClick={close}>
            Cancel <Keycap>esc</Keycap>
          </Button>
        }
      />
    </main>
  );
}
