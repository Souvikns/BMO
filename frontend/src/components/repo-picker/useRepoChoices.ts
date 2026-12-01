import { useCallback, useEffect, useState } from "react";
import type { PickerList } from "@/lib/repos";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";

/** What the repo picker needs from Go: the repos, the current choice and the viewer. */
export type RepoChoices =
  | { state: "loading" }
  | { state: "error"; message: string }
  | { state: "ready"; list: PickerList; selected: Set<string>; viewer: string };

/**
 * Loads the repos the user can triage and the ones already watched. In "add"
 * mode, watched repos are left out and nothing starts selected.
 */
export function useRepoChoices(mode: "replace" | "add") {
  const [choices, setChoices] = useState<RepoChoices>({ state: "loading" });

  const load = useCallback(async () => {
    setChoices({ state: "loading" });
    try {
      const [list, watched, gh] = await Promise.all([
        Setup.ListRepos(),
        Setup.WatchedRepos(),
        Setup.CheckGitHub(),
      ]);
      const watchedSet = new Set(watched ?? []);
      const repos = list.repos ?? [];
      setChoices({
        state: "ready",
        list: {
          repos: mode === "add" ? repos.filter((r) => !watchedSet.has(r.fullName)) : repos,
          ssoHidden: list.ssoHidden,
        },
        selected: mode === "add" ? new Set() : watchedSet,
        viewer: gh.login,
      });
    } catch (err) {
      setChoices({ state: "error", message: err instanceof Error ? err.message : String(err) });
    }
  }, [mode]);

  useEffect(() => {
    void load();
  }, [load]);

  const setSelected = useCallback((selected: Set<string>) => {
    setChoices((c) => (c.state === "ready" ? { ...c, selected } : c));
  }, []);

  return { choices, reload: load, setSelected };
}
