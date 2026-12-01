import { useCallback, useEffect, useState } from "react";
import type { PickerList } from "@/lib/repos";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";

/** What the repo picker needs from Go: the repos, the current choice and the viewer. */
export type RepoChoices =
  | { state: "loading" }
  | { state: "error"; message: string }
  | { state: "ready"; list: PickerList; selected: Set<string>; viewer: string };

/** Loads the repos the user can triage and the ones already watched. */
export function useRepoChoices() {
  const [choices, setChoices] = useState<RepoChoices>({ state: "loading" });

  const load = useCallback(async () => {
    setChoices({ state: "loading" });
    try {
      const [list, watched, gh] = await Promise.all([
        Setup.ListRepos(),
        Setup.WatchedRepos(),
        Setup.CheckGitHub(),
      ]);
      setChoices({
        state: "ready",
        list: { repos: list.repos ?? [], ssoHidden: list.ssoHidden },
        selected: new Set(watched ?? []),
        viewer: gh.login,
      });
    } catch (err) {
      setChoices({ state: "error", message: err instanceof Error ? err.message : String(err) });
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const setSelected = useCallback((selected: Set<string>) => {
    setChoices((c) => (c.state === "ready" ? { ...c, selected } : c));
  }, []);

  return { choices, reload: load, setSelected };
}
