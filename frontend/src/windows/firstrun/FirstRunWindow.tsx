import { Check } from "lucide-react";
import { useState } from "react";
import { Keycap } from "@/components/Keycap";
import { LearnRepos } from "@/components/learn/LearnRepos";
import { RepoChooser } from "@/components/repo-picker/RepoChooser";
import { Button } from "@/components/ui/button";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";
import { type CheckResult, CheckStep } from "./CheckStep";

const steps = ["Engine", "GitHub", "Repos", "Labels"] as const;

async function checkEngine(): Promise<CheckResult> {
  const s = await Setup.CheckEngine();
  return {
    ok: s.ok,
    summary: `OpenCode ${s.version} at ${s.path}`,
    problem: s.problem,
    fix: s.fix,
  };
}

async function checkGitHub(): Promise<CheckResult> {
  const s = await Setup.CheckGitHub();
  return {
    ok: s.ok,
    summary: `Using your gh login as @${s.login}`,
    problem: s.problem,
    fix: s.fix,
  };
}

/**
 * First run: check the engine, check the gh login, pick repos, then confirm
 * each repo's labels (docs/ux-spec.md §6.2).
 */
export function FirstRunWindow() {
  const [step, setStep] = useState(0);
  const back = () => setStep((s) => Math.max(0, s - 1));
  const next = () => setStep((s) => Math.min(steps.length - 1, s + 1));

  return (
    <main className="flex h-screen flex-col gap-6 px-6 pb-6">
      <div className="titlebar -mx-6 -mb-6 h-9 shrink-0" />
      <Stepper current={step} />
      {step === 0 && (
        <CheckStep
          title="Check the engine"
          intro="BMO drafts triage with an open model through OpenCode, installed on your Mac."
          check={checkEngine}
          onContinue={next}
        />
      )}
      {step === 1 && (
        <CheckStep
          title="Check GitHub"
          intro="BMO reuses your GitHub CLI login. It asks gh for the token when it needs it and never stores it."
          check={checkGitHub}
          onBack={back}
          onContinue={next}
        />
      )}
      {step === 2 && (
        <>
          <div>
            <h2 className="font-semibold text-lg">Pick repos to watch</h2>
            <p className="text-muted-foreground text-sm">
              Repos from your account and organisations where you can triage. Nothing is picked for
              you.
            </p>
          </div>
          <RepoChooser
            confirmLabel="Continue"
            onSaved={next}
            footerStart={
              <Button variant="ghost" onClick={back}>
                Back
              </Button>
            }
          />
        </>
      )}
      {step === 3 && (
        <LearnRepos
          onDone={() => void Setup.Finish()}
          footerStart={
            <Button variant="ghost" onClick={back}>
              Back
            </Button>
          }
        />
      )}
    </main>
  );
}

function Stepper({ current }: { current: number }) {
  return (
    <ol className="flex items-center gap-4 border-border border-b pb-4 text-sm">
      {steps.map((label, i) => (
        <li
          key={label}
          className={i === current ? "font-medium text-foreground" : "text-muted-foreground"}
        >
          {i < current ? (
            <Check className="mr-1 inline size-4 text-primary" />
          ) : (
            <Keycap className="mr-1.5">{i + 1}</Keycap>
          )}
          {label}
        </li>
      ))}
    </ol>
  );
}
