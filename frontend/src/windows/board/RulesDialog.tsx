import { Trash2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import * as Board from "../../../bindings/github.com/Souvikns/BMO/internal/app/board";
import type { RepoRules } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Rule } from "../../../bindings/github.com/Souvikns/BMO/internal/store/models";
import { Label } from "./bits";
import { Dialog, field } from "./Dialog";
import { message, refresh, useColumns, useData, useRepos, useUI } from "./store";

const close = () => useUI.setState({ dialog: null });

/**
 * A repo's rules: a plain-language condition BMO checks when it reads a
 * thread, and what to suggest when it matches. Labels and comments are
 * suggestions you approve; a column move is board-only and happens at once.
 */
export function RulesDialog({ repo }: { repo: string }) {
  const repos = useRepos();
  const [data, setData] = useState<RepoRules | null>(null);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<Rule | null>(null);

  const load = useCallback(async () => {
    try {
      setData(await Board.Rules(repo));
      setError("");
    } catch (err) {
      setError(message(err));
    }
  }, [repo]);
  useEffect(() => {
    void load();
  }, [load]);

  const remove = async (id: number) => {
    try {
      await Board.DeleteRule(id);
      await load();
    } catch (err) {
      setError(message(err));
    }
  };
  const setNudge = async (days: number) => {
    try {
      await Board.SetNudgeDays(repo, days);
      await load();
      await refresh();
    } catch (err) {
      setError(message(err));
    }
  };

  return (
    <Dialog title="Your rules" onClose={close}>
      <div className="flex items-center gap-2 text-sm">
        Repo
        <select
          className={field}
          value={repo}
          onChange={(e) => useUI.setState({ dialog: { kind: "rules", repo: e.target.value } })}
        >
          {repos.map((r) => (
            <option key={r} value={r}>
              {r}
            </option>
          ))}
        </select>
      </div>
      <p className="text-muted-foreground text-sm">
        BMO checks these when it reads a thread, at no extra cost. A rule only says it matched: the
        labels and comment are yours, and still need your approval.
      </p>
      {data && (data.rules ?? []).length === 0 && !editing && (
        <p className="text-sm">No rules yet.</p>
      )}
      <ul className="flex flex-col gap-2">
        {(data?.rules ?? []).map((r) => (
          <li
            key={r.id}
            className="flex items-start gap-2 rounded-lg border border-border p-3 text-sm"
          >
            <span className="rounded bg-muted px-1 font-mono text-xs">R{r.id}</span>
            <span className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span>When it {r.condition}</span>
              <span className="text-muted-foreground text-xs">
                {actionsText(r, useData.getState().overview?.columns ?? [])}
              </span>
            </span>
            <Button size="xs" variant="ghost" onClick={() => setEditing(r)}>
              Edit
            </Button>
            <Button
              size="icon-xs"
              variant="ghost"
              aria-label="Delete rule"
              onClick={() => void remove(r.id)}
            >
              <Trash2 />
            </Button>
          </li>
        ))}
      </ul>
      {editing ? (
        <RuleForm
          rule={editing}
          labels={data?.labels ?? []}
          onDone={async () => {
            setEditing(null);
            await load();
          }}
        />
      ) : (
        <Button
          variant="outline"
          className="self-start"
          onClick={() =>
            setEditing({
              id: 0,
              repo,
              condition: "",
              addLabels: [],
              removeLabels: [],
              comment: "",
              column: "",
            })
          }
        >
          + New rule
        </Button>
      )}
      {data && (
        <label className="flex items-center gap-2 border-border border-t pt-4 text-sm">
          Suggest a nudge after
          <input
            className={`${field} w-16`}
            type="number"
            min={0}
            max={365}
            defaultValue={data.nudgeDays}
            key={`${repo}-${data.nudgeDays}`}
            onBlur={(e) =>
              Number(e.target.value) !== data.nudgeDays &&
              void setNudge(Number(e.target.value) || 0)
            }
          />
          days waiting on the author, and a kind close after twice that. 0 turns it off.
        </label>
      )}
      {error && <p className="text-destructive text-sm">{error}</p>}
    </Dialog>
  );
}

function actionsText(r: Rule, columns: { id: string; name: string }[]): string {
  const parts = [
    ...(r.addLabels ?? []).map((l) => `add ${l}`),
    ...(r.removeLabels ?? []).map((l) => `remove ${l}`),
    r.comment && "comment from your template",
    r.column && `move to ${columns.find((c) => c.id === r.column)?.name ?? r.column}`,
  ].filter(Boolean);
  return `Suggest: ${parts.join(" · ")}`;
}

function RuleForm({
  rule,
  labels,
  onDone,
}: {
  rule: Rule;
  labels: string[];
  onDone: () => Promise<void>;
}) {
  const columns = useColumns();
  const [r, setR] = useState<Rule>(rule);
  const [error, setError] = useState("");
  const toggle = (key: "addLabels" | "removeLabels", l: string) => {
    const list = r[key] ?? [];
    setR({ ...r, [key]: list.includes(l) ? list.filter((x) => x !== l) : [...list, l] });
  };
  const save = async () => {
    try {
      await Board.SaveRule(r);
      await onDone();
      await refresh();
    } catch (err) {
      setError(message(err));
    }
  };
  return (
    <div className="flex flex-col gap-3 rounded-lg border border-primary/30 p-3 text-sm">
      <label className="flex flex-col gap-1">
        When the thread…
        <input
          className={field}
          value={r.condition}
          maxLength={300}
          placeholder="reads like a parser bug"
          onChange={(e) => setR({ ...r, condition: e.target.value })}
        />
      </label>
      <LabelPicker
        repo={r.repo}
        title="Add labels"
        labels={labels}
        chosen={r.addLabels ?? []}
        onToggle={(l) => toggle("addLabels", l)}
      />
      <LabelPicker
        repo={r.repo}
        title="Remove labels"
        labels={labels}
        chosen={r.removeLabels ?? []}
        onToggle={(l) => toggle("removeLabels", l)}
      />
      <label className="flex flex-col gap-1">
        Comment (posted as you write it, once you approve)
        <textarea
          className="min-h-20 rounded-md border border-border bg-background p-2 text-sm"
          value={r.comment}
          placeholder="cc @fmvilas, this looks like a parser issue"
          onChange={(e) => setR({ ...r, comment: e.target.value })}
        />
      </label>
      <label className="flex flex-col gap-1">
        Move the card to (board only, happens at once)
        <select
          className={field}
          value={r.column}
          onChange={(e) => setR({ ...r, column: e.target.value })}
        >
          <option value="">Don't move it</option>
          {columns
            .filter((c) => c.id !== "done")
            .map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
        </select>
      </label>
      {error && <p className="text-destructive">{error}</p>}
      <div className="flex justify-end gap-2">
        <Button variant="ghost" onClick={() => void onDone()}>
          Cancel
        </Button>
        <Button onClick={() => void save()}>Save rule</Button>
      </div>
    </div>
  );
}

function LabelPicker({
  title,
  repo,
  labels,
  chosen,
  onToggle,
}: {
  title: string;
  repo: string;
  labels: string[];
  chosen: string[];
  onToggle: (l: string) => void;
}) {
  return (
    <div className="flex flex-col gap-1">
      {title}
      {labels.length === 0 ? (
        <span className="text-muted-foreground text-xs">
          BMO hasn't learned this repo's labels yet.
        </span>
      ) : (
        <span className="flex flex-wrap gap-1">
          {labels.map((l) => (
            <button
              key={l}
              type="button"
              aria-pressed={chosen.includes(l)}
              onClick={() => onToggle(l)}
              className={
                chosen.includes(l)
                  ? "rounded-full ring-2 ring-primary ring-offset-1"
                  : "rounded-full opacity-60 hover:opacity-100"
              }
            >
              <Label repo={repo} name={l} />
            </button>
          ))}
        </span>
      )}
    </div>
  );
}
