import { cn } from "cn";
import { Pencil, Plus, Trash2, X } from "lucide-react";
import { useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import {
  type BoardFilter,
  conditionText,
  filterCards,
  SORTS,
  type Sort,
  sortCards,
  VIEWS,
} from "@/lib/board";
import * as Board from "../../../bindings/github.com/Souvikns/BMO/internal/app/board";
import type { Card } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Column } from "../../../bindings/github.com/Souvikns/BMO/internal/board/models";
import { Label } from "./bits";
import { CardView } from "./CardView";
import { type CardKey, message, moveCard, refresh, useData, useRepos, useUI } from "./store";

/** The board: filters and sorts above, one lane per column, drag to move. */
export function BoardView() {
  const overview = useData((s) => s.overview);
  const cards = useData((s) => s.cards);
  const filter = useUI((s) => s.filter);
  const sort = useUI((s) => s.sort);
  const shown = useMemo(() => sortCards(filterCards(cards, filter), sort), [cards, filter, sort]);
  const columns = (overview?.columns ?? []).filter((c) => filter.showDone || c.id !== "done");
  const now = new Date();

  if (overview && (overview.repos ?? []).length === 0) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-2 text-sm">
        <p className="font-medium">No repos watched yet</p>
        <Button size="sm" onClick={() => void Board.OpenSettings()}>
          Choose repos
        </Button>
      </div>
    );
  }
  return (
    <div className="flex h-full flex-col">
      <Toolbar cards={cards} />
      <div className="flex min-h-0 flex-1 gap-3 overflow-x-auto p-4">
        {columns.map((col) => (
          <Lane key={col.id} col={col} cards={shown.filter((c) => c.column === col.id)} now={now} />
        ))}
        <button
          type="button"
          onClick={() => useUI.setState({ dialog: { kind: "column", id: "" } })}
          className="flex h-10 w-44 shrink-0 items-center justify-center gap-1 rounded-lg border border-border border-dashed text-muted-foreground text-sm hover:bg-muted"
        >
          <Plus className="size-4" /> Add column
        </button>
      </div>
    </div>
  );
}

const select = "h-7 rounded-md border border-border bg-card px-2 text-sm";

function Toolbar({ cards }: { cards: Card[] }) {
  const repos = useRepos();
  const filter = useUI((s) => s.filter);
  const sort = useUI((s) => s.sort);
  const set = (f: Partial<BoardFilter>) => useUI.setState({ filter: { ...filter, ...f } });
  const labels = useMemo(
    () => [...new Set(cards.flatMap((c) => c.labels ?? []))].sort((a, b) => a.localeCompare(b)),
    [cards],
  );
  return (
    <div className="flex flex-wrap items-center gap-2 border-border border-b px-4 py-2 text-sm">
      <select
        aria-label="Repo"
        className={select}
        value={filter.repo}
        onChange={(e) => set({ repo: e.target.value })}
      >
        <option value="">All repos</option>
        {repos.map((r) => (
          <option key={r} value={r}>
            {r}
          </option>
        ))}
      </select>
      <select
        aria-label="Sort"
        className={select}
        value={sort}
        onChange={(e) => useUI.setState({ sort: e.target.value as Sort })}
      >
        {SORTS.map((s) => (
          <option key={s.id} value={s.id}>
            Sort: {s.label}
          </option>
        ))}
      </select>
      <select
        aria-label="Saved view"
        className={select}
        value={filter.view}
        onChange={(e) => set({ view: e.target.value })}
      >
        <option value="">All cards</option>
        {VIEWS.map((v) => (
          <option key={v.id} value={v.id}>
            {v.label}
          </option>
        ))}
      </select>
      <span className="ml-2 text-muted-foreground text-xs uppercase tracking-wide">Labels</span>
      {filter.labels.map((l) => (
        <button
          key={l}
          type="button"
          aria-label={`Stop filtering by ${l}`}
          onClick={() => set({ labels: filter.labels.filter((x) => x !== l) })}
          className="flex items-center gap-0.5"
        >
          <Label repo={filter.repo} name={l} />
          <X className="size-3 text-muted-foreground" />
        </button>
      ))}
      <select
        aria-label="Add a label filter"
        className={cn(select, "text-muted-foreground")}
        value=""
        onChange={(e) => e.target.value && set({ labels: [...filter.labels, e.target.value] })}
      >
        <option value="">+ label</option>
        {labels
          .filter((l) => !filter.labels.includes(l))
          .map((l) => (
            <option key={l} value={l}>
              {l}
            </option>
          ))}
      </select>
      {filter.labels.length > 1 && <span className="text-muted-foreground text-xs">match any</span>}
      <span className="flex-1" />
      <label className="flex items-center gap-1.5 text-muted-foreground">
        <input
          type="checkbox"
          checked={filter.showDone}
          onChange={(e) => set({ showDone: e.target.checked })}
        />
        Show Done
      </label>
      <Button
        size="xs"
        variant="outline"
        disabled={repos.length === 0}
        onClick={() =>
          useUI.setState({ dialog: { kind: "rules", repo: filter.repo || repos[0] || "" } })
        }
      >
        Your rules
      </Button>
    </div>
  );
}

function Lane({ col, cards, now }: { col: Column; cards: Card[]; now: Date }) {
  const [over, setOver] = useState(false);
  const full = col.limit > 0 && cards.length > col.limit;
  const onDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setOver(false);
    try {
      const key = JSON.parse(e.dataTransfer.getData("text/plain")) as CardKey;
      void moveCard(key, col.id);
    } catch {
      // not a card
    }
  };
  return (
    <section
      aria-label={col.name}
      data-column={col.id}
      onDragOver={(e) => {
        e.preventDefault();
        setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={onDrop}
      className={cn(
        "flex w-72 shrink-0 flex-col rounded-lg bg-muted/40",
        over && "ring-2 ring-primary/40",
        col.custom && "bg-primary/[0.03]",
      )}
    >
      <header className="group flex flex-col gap-0.5 px-3 pt-3 pb-2">
        <div className="flex items-center gap-2">
          <span className="truncate font-semibold text-sm">
            {col.name}
            {col.custom && <span className="font-normal text-muted-foreground"> (yours)</span>}
          </span>
          <span
            className={cn(
              "text-xs tabular-nums",
              full ? "font-medium text-attention" : "text-muted-foreground",
            )}
          >
            {cards.length}
            {col.limit > 0 && ` / ${col.limit}`}
          </span>
          <span className="flex-1" />
          {col.custom && <ColumnMenu col={col} />}
        </div>
        <p className="line-clamp-2 text-muted-foreground text-xs">
          {col.custom
            ? `${col.auto ? "BMO moves cards here" : "Suggested"}: ${conditionText(col.conditions)}`
            : col.hint}
        </p>
      </header>
      <div className="flex min-h-16 flex-1 flex-col gap-2 overflow-y-auto px-2 pb-3">
        {cards.map((c) => (
          <CardView key={`${c.repo}#${c.anchor}`} card={c} now={now} />
        ))}
      </div>
    </section>
  );
}

function ColumnMenu({ col }: { col: Column }) {
  const remove = async () => {
    try {
      await Board.DeleteColumn(col.id);
    } catch (err) {
      useData.setState({ error: message(err) });
    }
    await refresh();
  };
  return (
    <span className="flex gap-0.5 opacity-0 group-hover:opacity-100">
      <Button
        size="icon-xs"
        variant="ghost"
        aria-label={`Edit ${col.name}`}
        onClick={() => useUI.setState({ dialog: { kind: "column", id: col.id } })}
      >
        <Pencil />
      </Button>
      <Button
        size="icon-xs"
        variant="ghost"
        aria-label={`Delete ${col.name}`}
        onClick={() => void remove()}
      >
        <Trash2 />
      </Button>
    </span>
  );
}
