import { Lock } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { decisionsText } from "@/lib/settings";
import type { TrustRow } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import * as Settings from "../../../bindings/github.com/Souvikns/BMO/internal/app/settings";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";
import { field, Heading, message } from "./shared";

/**
 * Settings → Rules: per repo and per kind of action, whether BMO suggests it,
 * and how you've decided its suggestions so far. Auto is shown locked: only
 * labels can earn it, and turning it on comes in a later version.
 */
export function RulesTab() {
  const [repos, setRepos] = useState<string[]>([]);
  const [repo, setRepo] = useState("");
  const [rows, setRows] = useState<TrustRow[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    Setup.WatchedRepos()
      .then((r) => {
        setRepos(r ?? []);
        setRepo((cur) => cur || (r ?? [])[0] || "");
      })
      .catch((err: unknown) => setError(message(err)));
  }, []);

  const load = useCallback(async () => {
    if (!repo) return;
    try {
      setRows((await Settings.Trust(repo)) ?? []);
      setError("");
    } catch (err) {
      setError(message(err));
    }
  }, [repo]);
  useEffect(() => {
    void load();
  }, [load]);

  async function setMode(action: string, mode: string) {
    try {
      await Settings.SetActionMode(repo, action, mode);
      await load();
    } catch (err) {
      setError(message(err));
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <Heading title="Rules">
        Trust is earned per action, per repo. Everything starts at Suggest. Off means BMO stops
        suggesting that kind of action; your own rules still apply. Changes apply the next time BMO
        reads a thread.
      </Heading>
      {repos.length > 1 && (
        <label className="flex items-center gap-2 text-sm">
          Repo
          <select className={field} value={repo} onChange={(e) => setRepo(e.target.value)}>
            {repos.map((r) => (
              <option key={r} value={r}>
                {r}
              </option>
            ))}
          </select>
        </label>
      )}
      {repos.length === 0 && !error && (
        <p className="text-muted-foreground text-sm">You're not watching any repos yet.</p>
      )}
      {rows.length > 0 && (
        <table className="w-full overflow-hidden rounded-lg border border-border bg-card text-sm">
          <thead className="text-left text-muted-foreground text-xs">
            <tr className="border-border border-b">
              <th className="px-3 py-2 font-normal">Action</th>
              <th className="px-3 py-2 font-normal">BMO</th>
              <th className="px-3 py-2 font-normal">Your decisions</th>
              <th className="px-3 py-2 font-normal">Auto</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.action} className="border-border border-b last:border-b-0">
                <td className="px-3 py-2.5">{r.name}</td>
                <td className="px-3 py-2.5">
                  <div className="inline-flex rounded-md border border-border p-0.5">
                    {(["off", "suggest"] as const).map((m) => (
                      <Button
                        key={m}
                        size="xs"
                        variant={r.mode === m ? "secondary" : "ghost"}
                        aria-pressed={r.mode === m}
                        onClick={() => r.mode !== m && void setMode(r.action, m)}
                      >
                        {m === "off" ? "Off" : "Suggest"}
                      </Button>
                    ))}
                  </div>
                </td>
                <td className="px-3 py-2.5 text-muted-foreground tabular-nums">
                  {decisionsText(r)}
                </td>
                <td className="px-3 py-2.5 text-muted-foreground text-xs">
                  <span className="inline-flex items-center gap-1">
                    {!r.eligible && <Lock className="size-3" />}
                    {r.note}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {error && <p className="text-destructive text-sm">{error}</p>}
    </div>
  );
}
