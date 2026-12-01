import { Search, TriangleAlert } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Badge } from "@/components/ui/badge";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { groupRepos, type PickerList, timeAgo } from "@/lib/repos";
import type { Repo } from "../../../bindings/github.com/Souvikns/BMO/internal/github/models";

// Radix Select can't use "" as a value, so "every owner" gets a sentinel.
const ALL = "__all__";

interface RepoPickerProps {
  list: PickerList;
  viewer: string;
  selected: Set<string>;
  onChange: (selected: Set<string>) => void;
}

/**
 * Lets the user choose which repos BMO watches, from every repo they can
 * triage. Keyboard: / search, o picks an owner, ↑↓ or j k move, space toggles.
 */
export function RepoPicker({ list, viewer, selected, onChange }: RepoPickerProps) {
  const [query, setQuery] = useState("");
  const [owner, setOwner] = useState(""); // "" means every owner
  const [ownerMenuOpen, setOwnerMenuOpen] = useState(false);
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLFieldSetElement>(null);
  const groups = useMemo(
    () => groupRepos(list.repos, query, viewer, owner),
    [list.repos, query, viewer, owner],
  );
  // Owners in the same order as the groups, for the owner menu.
  const owners = useMemo(
    () => groupRepos(list.repos, "", viewer).map((g) => ({ name: g.owner, count: g.repos.length })),
    [list.repos, viewer],
  );
  const now = useMemo(() => new Date(), []);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (document.activeElement === searchRef.current || e.metaKey || e.ctrlKey) return;
      if (e.key === "/") {
        e.preventDefault();
        searchRef.current?.focus();
      }
      if (e.key === "o") {
        e.preventDefault();
        setOwnerMenuOpen(true);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  function toggle(fullName: string) {
    const next = new Set(selected);
    if (next.has(fullName)) next.delete(fullName);
    else next.add(fullName);
    onChange(next);
  }

  // Moves focus between checkboxes; from the search box, ↓ enters the list.
  function moveFocus(e: React.KeyboardEvent, from: "search" | "list") {
    const down = e.key === "ArrowDown" || (from === "list" && e.key === "j");
    const up = e.key === "ArrowUp" || (from === "list" && e.key === "k");
    if (!down && !up) return;
    const boxes = [...(listRef.current?.querySelectorAll<HTMLElement>('[role="checkbox"]') ?? [])];
    const i = boxes.indexOf(document.activeElement as HTMLElement);
    const next = from === "search" ? boxes[0] : boxes[down ? i + 1 : i - 1];
    if (from === "list" && up && i === 0) searchRef.current?.focus();
    if (!next) return;
    e.preventDefault();
    next.focus();
    next.scrollIntoView({ block: "nearest" });
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3">
      <div className="flex gap-2">
        <Select
          value={owner || ALL}
          onValueChange={(v) => setOwner(v === ALL ? "" : v)}
          open={ownerMenuOpen}
          onOpenChange={setOwnerMenuOpen}
        >
          <SelectTrigger className="w-52 shrink-0" aria-label="Owner">
            <SelectValue />
            <Keycap className="ml-auto">o</Keycap>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL}>All owners ({list.repos.length})</SelectItem>
            {owners.map((o) => (
              <SelectItem key={o.name} value={o.name}>
                {o.name} ({o.count})
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <div className="relative flex-1">
          <Search className="-translate-y-1/2 absolute top-1/2 left-2.5 size-4 text-muted-foreground" />
          <Input
            ref={searchRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape" && query) {
                e.stopPropagation();
                setQuery("");
              }
              moveFocus(e, "search");
            }}
            placeholder={owner ? `Search ${owner}` : `Search ${list.repos.length} repos`}
            className="pr-8 pl-8"
            aria-label="Search repos"
          />
          <Keycap className="-translate-y-1/2 absolute top-1/2 right-2">/</Keycap>
        </div>
      </div>

      {list.ssoHidden && (
        <p className="flex gap-2 rounded-lg border border-border bg-card p-3 text-muted-foreground text-sm">
          <TriangleAlert className="mt-0.5 size-4 shrink-0 text-duplicate" />
          <span>
            Some organisation repos are hidden because your gh login isn't authorized for their
            single sign-on. Run <code className="font-mono">gh auth refresh</code>, authorize the
            organisations, then reload.
          </span>
        </p>
      )}

      <fieldset
        ref={listRef}
        onKeyDown={(e) => moveFocus(e, "list")}
        className="min-h-0 flex-1 overflow-y-auto rounded-lg border border-border bg-card"
      >
        <legend className="sr-only">Repos to watch</legend>
        {groups.length === 0 && (
          <p className="p-6 text-center text-muted-foreground text-sm">
            {list.repos.length === 0
              ? "No repos where you can triage or more."
              : `No repos match “${query}”${owner ? ` in ${owner}` : ""}.`}
          </p>
        )}
        {groups.map((g) => (
          <section key={g.owner}>
            <h3 className="sticky top-0 z-10 flex justify-between border-border border-b bg-muted px-3 py-1.5 font-medium text-muted-foreground text-xs">
              <span>{g.owner}</span>
              <span>
                {g.repos.filter((r) => selected.has(r.fullName)).length} of {g.repos.length}{" "}
                selected
              </span>
            </h3>
            <ul>
              {g.repos.map((r) => (
                <RepoRow
                  key={r.fullName}
                  repo={r}
                  checked={selected.has(r.fullName)}
                  onToggle={() => toggle(r.fullName)}
                  now={now}
                />
              ))}
            </ul>
          </section>
        ))}
      </fieldset>
    </div>
  );
}

function RepoRow({
  repo,
  checked,
  onToggle,
  now,
}: {
  repo: Repo;
  checked: boolean;
  onToggle: () => void;
  now: Date;
}) {
  const id = `repo-${repo.fullName}`;
  return (
    <li className="border-border border-b last:border-b-0 has-focus-visible:bg-muted/60">
      <label htmlFor={id} className="flex cursor-default items-start gap-3 px-3 py-2.5">
        <Checkbox id={id} checked={checked} onCheckedChange={onToggle} className="mt-0.5" />
        <span className="min-w-0 flex-1">
          <span className="flex items-center gap-2">
            <span className="truncate text-sm">
              <span className="text-muted-foreground">{repo.owner}/</span>
              <span className="font-medium">{repo.name}</span>
            </span>
            {repo.private && <Badge variant="outline">Private</Badge>}
            {repo.fork && <Badge variant="outline">Fork</Badge>}
          </span>
          {repo.description && (
            <span className="block truncate text-muted-foreground text-xs">{repo.description}</span>
          )}
        </span>
        <span className="shrink-0 text-right text-muted-foreground text-xs tabular-nums">
          <span className="block">{repo.openIssues} open</span>
          <span className="block">pushed {timeAgo(repo.pushedAt, now)}</span>
        </span>
      </label>
    </li>
  );
}
