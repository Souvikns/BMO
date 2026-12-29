import { CircleCheck, CircleX, LoaderCircle, RefreshCw, TriangleAlert } from "lucide-react";
import { type ReactNode, useCallback, useEffect, useState } from "react";
import { CopyCommand } from "@/components/CopyCommand";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import type { GitHubStatus } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";
import { Heading, message, Row } from "./shared";

/** Settings → Account: the gh login BMO uses. BMO never stores the token. */
export function AccountTab() {
  return (
    <Status<GitHubStatus>
      title="Account"
      intro="BMO reuses your GitHub CLI login and asks gh for the token when it needs it; it never stores it. To switch accounts or sign out, use gh."
      check={Setup.CheckGitHub}
      rows={(s) => (
        <>
          <Row label="Signed in as">{s.login ? `@${s.login}` : "Not signed in"}</Row>
          <Row label="Token scopes">{(s.scopes ?? []).join(", ") || "None"}</Row>
        </>
      )}
    />
  );
}

interface StatusProps<T extends { ok: boolean; problem: string; fix: string }> {
  title: string;
  intro: string;
  check: () => Promise<T>;
  rows: (s: T) => ReactNode;
}

/** A tab that runs a check, shows what it found and how to fix a problem. r checks again. */
function Status<T extends { ok: boolean; problem: string; fix: string }>({
  title,
  intro,
  check,
  rows,
}: StatusProps<T>) {
  const [result, setResult] = useState<T | null>(null);
  const [error, setError] = useState("");
  const run = useCallback(async () => {
    setResult(null);
    try {
      setResult(await check());
      setError("");
    } catch (err) {
      setError(message(err));
    }
  }, [check]);
  useEffect(() => {
    void run();
  }, [run]);
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.metaKey || e.ctrlKey || e.altKey || (e.target as HTMLElement).tagName === "INPUT")
        return;
      if (e.key === "r") void run();
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [run]);

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <Heading title={title}>{intro}</Heading>
      <div className="rounded-lg border border-border bg-card px-4">
        {!result && !error && (
          <p className="flex items-center gap-2 py-3 text-muted-foreground text-sm">
            <LoaderCircle className="size-4 animate-spin" /> Checking…
          </p>
        )}
        {result && (
          <>
            <Row label="Status">
              {result.ok && !result.problem && (
                <>
                  <CircleCheck className="size-4 text-primary" /> Ready
                </>
              )}
              {result.problem && (
                <>
                  {result.ok ? (
                    <TriangleAlert className="size-4 shrink-0 text-duplicate" />
                  ) : (
                    <CircleX className="size-4 shrink-0 text-destructive" />
                  )}
                  {result.problem}
                </>
              )}
            </Row>
            {rows(result)}
            {result.fix && (
              <Row label="To fix it" hint="Run this in Terminal, then check again">
                <CopyCommand command={result.fix} />
              </Row>
            )}
          </>
        )}
      </div>
      {error && <p className="text-destructive text-sm">{error}</p>}
      <footer className="mt-auto flex justify-end">
        <Button variant="outline" onClick={() => void run()} disabled={!result && !error}>
          <RefreshCw /> Check again <Keycap>r</Keycap>
        </Button>
      </footer>
    </div>
  );
}
