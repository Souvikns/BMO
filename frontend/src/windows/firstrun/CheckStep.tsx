import { CircleCheck, CircleX, LoaderCircle, RefreshCw, TriangleAlert } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { CopyCommand } from "@/components/CopyCommand";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";

/** The outcome of a setup check. A warning is a problem that doesn't block. */
export interface CheckResult {
  ok: boolean;
  summary: string;
  problem: string;
  fix: string;
}

interface CheckStepProps {
  title: string;
  intro: string;
  check: () => Promise<CheckResult>;
  onBack?: () => void;
  onContinue: () => void;
}

/** A first-run step that checks something and shows how to fix it. r re-checks, ↵ continues. */
export function CheckStep({ title, intro, check, onBack, onContinue }: CheckStepProps) {
  const [result, setResult] = useState<CheckResult | null>(null);

  const run = useCallback(async () => {
    setResult(null);
    try {
      setResult(await check());
    } catch (err) {
      setResult({
        ok: false,
        summary: "",
        problem: err instanceof Error ? err.message : String(err),
        fix: "",
      });
    }
  }, [check]);

  useEffect(() => {
    void run();
  }, [run]);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      if (e.key === "r" && result) void run();
      if (e.key === "Enter" && result?.ok) onContinue();
      if (e.key === "Escape" && onBack) onBack();
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [result, run, onContinue, onBack]);

  return (
    <div className="flex flex-1 flex-col gap-6">
      <div>
        <h2 className="font-semibold text-lg">{title}</h2>
        <p className="text-muted-foreground text-sm">{intro}</p>
      </div>

      <div className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4">
        {!result && (
          <p className="flex items-center gap-2 text-muted-foreground text-sm">
            <LoaderCircle className="size-4 animate-spin" /> Checking…
          </p>
        )}
        {result?.ok && (
          <p className="flex items-center gap-2 text-sm">
            <CircleCheck className="size-4 text-primary" /> {result.summary}
          </p>
        )}
        {result?.problem && (
          <p className="flex items-center gap-2 text-sm">
            {result.ok ? (
              <TriangleAlert className="size-4 shrink-0 text-duplicate" />
            ) : (
              <CircleX className="size-4 shrink-0 text-muted-foreground" />
            )}
            {result.problem}
          </p>
        )}
        {result?.fix && (
          <div className="flex flex-col gap-2">
            <p className="text-muted-foreground text-xs">Run this in Terminal, then check again:</p>
            <CopyCommand command={result.fix} />
          </div>
        )}
      </div>

      <footer className="mt-auto flex items-center gap-3">
        {onBack && (
          <Button variant="ghost" onClick={onBack}>
            Back <Keycap>esc</Keycap>
          </Button>
        )}
        <span className="flex-1" />
        <Button variant="outline" onClick={() => void run()} disabled={!result}>
          <RefreshCw /> Check again <Keycap>r</Keycap>
        </Button>
        <Button onClick={onContinue} disabled={!result?.ok}>
          Continue
          <Keycap className="border-primary-foreground/30 bg-transparent text-primary-foreground">
            ↵
          </Keycap>
        </Button>
      </footer>
    </div>
  );
}
