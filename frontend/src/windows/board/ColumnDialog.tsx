import { Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { FIELDS } from "@/lib/board";
import * as Board from "../../../bindings/github.com/Souvikns/BMO/internal/app/board";
import type { CardRef } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type {
  Column,
  Condition,
} from "../../../bindings/github.com/Souvikns/BMO/internal/board/models";
import { Dialog, field } from "./Dialog";
import { message, refresh, useColumns, useUI } from "./store";

const close = () => useUI.setState({ dialog: null });

/** New column (id "") or edit one of yours: name, conditions, auto or manual, place, limit, live preview. */
export function ColumnDialog({ id }: { id: string }) {
  const columns = useColumns();
  const existing = columns.find((c) => c.id === id);
  const [col, setCol] = useState<Column>(
    existing ?? {
      id: "",
      name: "",
      who: "you",
      hint: "",
      custom: true,
      after: columns.filter((c) => c.id !== "done").pop()?.id ?? "inbox",
      conditions: [],
      auto: true,
      limit: 0,
    },
  );
  const [preview, setPreview] = useState<CardRef[] | null>(null);
  const [error, setError] = useState("");
  const conds = col.conditions ?? [];
  const setConds = (cs: Condition[]) => setCol({ ...col, conditions: cs });

  // Keyed on the text so a fresh array with the same conditions doesn't refetch.
  const condsKey = JSON.stringify(conds);
  useEffect(() => {
    const cs = JSON.parse(condsKey) as Condition[];
    if (cs.length === 0) {
      setPreview(null);
      return;
    }
    let live = true;
    Board.PreviewColumn(cs)
      .then((refs) => {
        if (!live) return;
        setPreview(refs ?? []);
        setError("");
      })
      .catch((err: unknown) => {
        if (live) setError(message(err));
      });
    return () => {
      live = false;
    };
  }, [condsKey]);

  const save = async () => {
    try {
      await Board.SaveColumn(col);
      close();
      await refresh();
    } catch (err) {
      setError(message(err));
    }
  };

  return (
    <Dialog title={existing ? `Edit ${existing.name}` : "New column"} onClose={close}>
      <label className="flex flex-col gap-1 text-sm">
        Name
        <input
          className={field}
          value={col.name}
          maxLength={40}
          onChange={(e) => setCol({ ...col, name: e.target.value })}
          placeholder="Docs sprint"
        />
      </label>
      <div className="flex flex-col gap-2 text-sm">
        <p>Cards land here when</p>
        {conds.map((c, i) => (
          <ConditionRow
            // biome-ignore lint/suspicious/noArrayIndexKey: rows have no identity of their own
            key={i}
            c={c}
            onChange={(next) => setConds(conds.map((x, j) => (j === i ? next : x)))}
            onRemove={() => setConds(conds.filter((_, j) => j !== i))}
          />
        ))}
        <button
          type="button"
          className="self-start text-primary text-sm hover:underline"
          onClick={() => setConds([...conds, { field: "label", op: "has", value: "" }])}
        >
          + Add condition{conds.length > 0 && " (all must hold)"}
        </button>
      </div>
      <fieldset className="flex flex-col gap-1.5 text-sm">
        <label className="flex items-center gap-2">
          <input type="radio" checked={col.auto} onChange={() => setCol({ ...col, auto: true })} />
          Let BMO move matching cards here
        </label>
        <label className="flex items-center gap-2">
          <input
            type="radio"
            checked={!col.auto}
            onChange={() => setCol({ ...col, auto: false })}
          />
          Manual: cards only move when you drag them; matching cards say so
        </label>
      </fieldset>
      <div className="grid grid-cols-[1fr_120px] gap-3 text-sm">
        <label className="flex flex-col gap-1">
          Place after
          <select
            className={field}
            value={col.after}
            onChange={(e) => setCol({ ...col, after: e.target.value })}
          >
            {columns
              .filter((c) => c.id !== col.id)
              .map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
          </select>
        </label>
        <label className="flex flex-col gap-1">
          Card limit
          <input
            className={field}
            type="number"
            min={0}
            value={col.limit || ""}
            placeholder="none"
            onChange={(e) => setCol({ ...col, limit: Number(e.target.value) || 0 })}
          />
        </label>
      </div>
      {preview && (
        <p className="rounded-lg bg-muted/60 p-3 text-sm">
          {preview.length === 0
            ? "No open cards match right now."
            : `${preview.length} open ${preview.length === 1 ? "card matches" : "cards match"} right now: ${preview
                .slice(0, 6)
                .map((r) => `${r.repo.split("/")[1]} #${r.anchor}`)
                .join(", ")}${preview.length > 6 ? "…" : ""}`}
        </p>
      )}
      {error && <p className="text-destructive text-sm">{error}</p>}
      <div className="flex justify-end gap-2">
        <Button variant="outline" onClick={close}>
          Cancel
        </Button>
        <Button onClick={() => void save()}>{existing ? "Save column" : "Create column"}</Button>
      </div>
    </Dialog>
  );
}

function ConditionRow({
  c,
  onChange,
  onRemove,
}: {
  c: Condition;
  onChange: (c: Condition) => void;
  onRemove: () => void;
}) {
  const f = FIELDS.find((x) => x.id === c.field) ?? FIELDS[0];
  const needsValue = c.op !== "none" && c.op !== "any";
  return (
    <div className="flex gap-2">
      <select
        aria-label="Field"
        className={field}
        value={c.field}
        onChange={(e) => {
          const next = FIELDS.find((x) => x.id === e.target.value);
          if (!next) return;
          onChange({
            field: next.id,
            op: next.ops[0]?.id ?? "is",
            value: next.values?.[0]?.id ?? "",
          });
        }}
      >
        {FIELDS.map((x) => (
          <option key={x.id} value={x.id}>
            {x.label}
          </option>
        ))}
      </select>
      <select
        aria-label="Test"
        className={field}
        value={c.op}
        onChange={(e) => onChange({ ...c, op: e.target.value })}
      >
        {f?.ops.map((o) => (
          <option key={o.id} value={o.id}>
            {o.label}
          </option>
        ))}
      </select>
      {needsValue &&
        (f?.values ? (
          <select
            aria-label="Value"
            className={`${field} flex-1`}
            value={c.value}
            onChange={(e) => onChange({ ...c, value: e.target.value })}
          >
            {f.values.map((v) => (
              <option key={v.id} value={v.id}>
                {v.label}
              </option>
            ))}
          </select>
        ) : (
          <input
            aria-label="Value"
            className={`${field} min-w-0 flex-1`}
            type={f?.number ? "number" : "text"}
            value={c.value}
            placeholder={c.field === "rule" ? "R3" : c.field === "repo" ? "owner/name" : ""}
            onChange={(e) => onChange({ ...c, value: e.target.value })}
          />
        ))}
      <Button size="icon-sm" variant="ghost" aria-label="Remove condition" onClick={onRemove}>
        <Trash2 />
      </Button>
    </div>
  );
}
