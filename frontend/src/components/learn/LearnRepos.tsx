import { FileText, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";
import type {
  Draft,
  Label,
} from "../../../bindings/github.com/Souvikns/BMO/internal/profile/models";
import { LabelTable } from "./LabelTable";

type Learning =
  | { state: "loading" }
  | { state: "error"; message: string }
  | { state: "ready"; draft: Draft; labels: Label[] };

interface LearnReposProps {
  /** Runs once every repo in the queue has a confirmed profile. */
  onDone: () => void;
  /** Repos to go through; defaults to every watched repo without a profile. */
  repos?: string[];
  footerStart?: React.ReactNode;
}

/**
 * Walks through each watched repo without a profile: shows what BMO learned
 * and lets the user confirm the labels. ⌘↵ saves and moves on.
 */
export function LearnRepos({ onDone, repos: only, footerStart }: LearnReposProps) {
  const [queue, setQueue] = useState<string[] | null>(null);
  const [index, setIndex] = useState(0);
  const [learning, setLearning] = useState<Learning>({ state: "loading" });
  const [saving, setSaving] = useState(false);
  const repo = queue?.[index];
  // Callers pass a new onDone each render; keep the latest without re-running effects.
  const onDoneRef = useRef(onDone);
  onDoneRef.current = onDone;

  // Read once on mount: the queue doesn't change while the user works through it.
  const onlyRef = useRef(only);
  useEffect(() => {
    const load = onlyRef.current ? Promise.resolve(onlyRef.current) : Setup.UnlearnedRepos();
    load
      .then((repos) => {
        if (!repos?.length) onDoneRef.current();
        else setQueue(repos);
      })
      .catch((err: unknown) => setLearning({ state: "error", message: String(err) }));
  }, []);

  const learn = useCallback(async (fullName: string) => {
    setLearning({ state: "loading" });
    try {
      const draft = await Setup.LearnRepo(fullName);
      setLearning({ state: "ready", draft, labels: draft.labels ?? [] });
    } catch (err) {
      setLearning({ state: "error", message: err instanceof Error ? err.message : String(err) });
    }
  }, []);

  useEffect(() => {
    if (repo) void learn(repo);
  }, [repo, learn]);

  const last = queue !== null && index === queue.length - 1;

  const save = useCallback(async () => {
    if (learning.state !== "ready" || !repo || saving) return;
    setSaving(true);
    try {
      await Setup.SaveRepoProfile(repo, learning.labels);
      if (last) onDoneRef.current();
      else setIndex((i) => i + 1);
    } catch (err) {
      setLearning({ state: "error", message: err instanceof Error ? err.message : String(err) });
    } finally {
      setSaving(false);
    }
  }, [learning, repo, saving, last]);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === "Enter" && e.metaKey) {
        e.preventDefault();
        void save();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [save]);

  const usable = learning.state === "ready" ? learning.labels.filter((l) => l.aiMayUse) : [];
  const unexplained = usable.filter((l) => !l.meaning.trim()).length;

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <div>
        <h2 className="font-semibold text-lg">
          {repo ? `Here's what I learned about ${repo}` : "Learning your repos"}
        </h2>
        <p className="text-muted-foreground text-sm">
          {queue && queue.length > 1 && `Repo ${index + 1} of ${queue.length}. `}
          {learning.state === "ready" && <Sources draft={learning.draft} />}
        </p>
      </div>

      {learning.state === "loading" && (
        <p className="flex-1 py-12 text-center text-muted-foreground text-sm">
          Reading labels, templates and recent issues…
        </p>
      )}
      {learning.state === "error" && (
        <div className="flex flex-1 flex-col items-center gap-3 py-12 text-center text-sm">
          <p>Couldn't learn {repo ?? "your repos"}.</p>
          <p className="max-w-md text-muted-foreground">{learning.message}</p>
          {repo && (
            <Button variant="outline" onClick={() => void learn(repo)}>
              <RefreshCw /> Try again
            </Button>
          )}
        </div>
      )}
      {learning.state === "ready" && (
        <div className="flex min-h-0 flex-1 gap-4">
          <LabelTable
            labels={learning.labels}
            onChange={(labels) => setLearning({ ...learning, labels })}
          />
          <Found draft={learning.draft} />
        </div>
      )}

      <footer className="flex items-center gap-3">
        {footerStart}
        <span className="flex-1 text-muted-foreground text-sm">
          {learning.state === "ready" &&
            `The AI may use ${usable.length} of ${learning.labels.length} labels.` +
              (unexplained > 0 ? ` ${unexplained} have no meaning yet.` : "")}
        </span>
        <Button onClick={() => void save()} disabled={learning.state !== "ready" || saving}>
          {last ? "Looks right — finish" : "Looks right — next repo"}
          <Keycap className="border-primary-foreground/30 bg-transparent text-primary-foreground">
            ⌘↵
          </Keycap>
        </Button>
      </footer>
    </div>
  );
}

function Sources({ draft }: { draft: Draft }) {
  const templates = draft.files.issueTemplates?.length ?? 0;
  const parts = [`${draft.labels?.length ?? 0} labels`];
  if (templates > 0) parts.push(`${templates} issue templates`);
  if (draft.files.contributing) parts.push("CONTRIBUTING.md");
  parts.push(`the last ${draft.sampled} issues`);
  return <>From {parts.join(", ")}.</>;
}

function Found({ draft }: { draft: Draft }) {
  const templates = draft.files.issueTemplates ?? [];
  return (
    <aside className="flex w-60 shrink-0 flex-col gap-3 text-sm">
      <section className="rounded-lg border border-border bg-card p-3">
        <h3 className="mb-1.5 font-medium text-xs text-muted-foreground">Contributing guide</h3>
        {draft.files.contributing ? (
          <p className="flex items-center gap-1.5 break-all">
            <FileText className="size-3.5 shrink-0 text-muted-foreground" />
            {draft.files.contributing}
          </p>
        ) : (
          <p className="text-muted-foreground">None found</p>
        )}
      </section>
      <section className="rounded-lg border border-border bg-card p-3">
        <h3 className="mb-1.5 font-medium text-xs text-muted-foreground">
          Issue templates{draft.files.templatesFrom && ` · ${draft.files.templatesFrom}`}
        </h3>
        {templates.length > 0 ? (
          <ul className="flex flex-col gap-0.5">
            {templates.map((t) => (
              <li key={t} className="truncate">
                {t}
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-muted-foreground">None found</p>
        )}
      </section>
      <p className="text-muted-foreground text-xs">
        BMO only proposes labels marked “AI may use”. Process and bot labels start switched off.
      </p>
    </aside>
  );
}
