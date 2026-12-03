import { CircleCheck, CircleX, LoaderCircle } from "lucide-react";
import { useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import { type Draft, toDraft } from "@/lib/settings";
import type { ModelTest } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import * as Settings from "../../../bindings/github.com/Souvikns/BMO/internal/app/settings";
import { useGeneral } from "./general";
import { field, Heading, Row } from "./shared";

const fields = [
  "quickModel",
  "deepModel",
  "claudeQuickModel",
  "claudeDeepModel",
  "quickCap",
  "deepCap",
  "quickTimeoutSec",
  "deepTimeoutSec",
] as const;

/**
 * Settings → Model: which models the quick pass and deep looks use, their
 * daily caps and timeouts. A blank field uses the default shown in it. ↵ saves.
 */
export function ModelTab() {
  const { general, error, save } = useGeneral();
  const [draft, setDraft] = useState<Pick<Draft, (typeof fields)[number]> | null>(null);
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    if (general) setDraft(toDraft(general.saved));
  }, [general]);

  if (!general || !draft) return <Heading title="Model" />;
  const d = toDraft(general.defaults);
  const claude = (general.saved.engine || general.defaults.engine) === "claude";
  const quick = claude ? "claudeQuickModel" : "quickModel";
  const deep = claude ? "claudeDeepModel" : "deepModel";
  const input = (k: (typeof fields)[number], className: string, type = "number") => (
    <input
      className={`${field} ${className}`}
      type={type}
      value={draft[k]}
      placeholder={d[k]}
      onChange={(e) => {
        setSaved(false);
        setDraft({ ...draft, [k]: e.target.value });
      }}
    />
  );

  return (
    <form
      className="flex min-h-0 flex-1 flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        void save(draft).then(setSaved);
      }}
    >
      <Heading title="Model">
        BMO runs these through {claude ? "Claude Code" : "OpenCode"}, chosen in Engine. The quick
        pass reads every new or changed thread; a deep look reads the code and diffs when you ask.
        Blank fields use the default shown. Changes apply from the next model call.
      </Heading>
      <div className="rounded-lg border border-border bg-card px-4">
        <Row
          label="Quick pass model"
          hint={
            claude ? "A Claude model id or alias" : "provider/model, as opencode models lists it"
          }
        >
          {input(quick, "w-80", "text")}
          <TestButton key={draft[quick]} model={draft[quick] || d[quick]} />
        </Row>
        <Row label="Deep look model">
          {input(deep, "w-80", "text")}
          <TestButton key={draft[deep]} model={draft[deep] || d[deep]} />
        </Row>
        <Row label="Daily cap" hint="Model calls per repo per day, retries included">
          {input("quickCap", "w-24")} quick
          {input("deepCap", "w-24")} deep
        </Row>
        <Row
          label="Timeout"
          hint="A run that takes longer is saved as failed and tried again later"
        >
          {input("quickTimeoutSec", "w-24")} s quick
          {input("deepTimeoutSec", "w-24")} s deep
        </Row>
      </div>
      {error && <p className="text-destructive text-sm">{error}</p>}
      <footer className="mt-auto flex items-center justify-end gap-3">
        {saved && <span className="text-muted-foreground text-sm">Saved</span>}
        <Button type="submit">
          Save
          <Keycap className="border-primary-foreground/30 bg-transparent text-primary-foreground">
            ↵
          </Keycap>
        </Button>
      </footer>
    </form>
  );
}

/** Sends the model one tiny call, with no issue text, and shows whether it answered. Keyed by model, so a new name starts fresh. */
function TestButton({ model }: { model: string }) {
  const [state, setState] = useState<"idle" | "running" | ModelTest>("idle");
  return (
    <>
      <Button
        type="button"
        size="sm"
        variant="outline"
        disabled={state === "running"}
        onClick={() => {
          setState("running");
          void Settings.TestModel(model).then(setState);
        }}
      >
        Test
      </Button>
      {state === "running" && (
        <LoaderCircle className="size-4 animate-spin text-muted-foreground" />
      )}
      {typeof state === "object" && (
        <span className="inline-flex items-center gap-1 text-xs">
          {state.ok ? (
            <>
              <CircleCheck className="size-3.5 text-primary" /> Answered in{" "}
              {state.seconds.toFixed(1)} s
            </>
          ) : (
            <>
              <CircleX className="size-3.5 text-destructive" /> {state.problem}
            </>
          )}
        </span>
      )}
    </>
  );
}
