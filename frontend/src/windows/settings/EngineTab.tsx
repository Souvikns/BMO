import { cn } from "cn";
import { CircleCheck, CircleX, KeyRound, LoaderCircle, RefreshCw } from "lucide-react";
import { type ReactNode, useCallback, useEffect, useState } from "react";
import { CopyCommand } from "@/components/CopyCommand";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import type {
  ClaudeStatus,
  EngineStatus,
} from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import * as Settings from "../../../bindings/github.com/Souvikns/BMO/internal/app/settings";
import * as Setup from "../../../bindings/github.com/Souvikns/BMO/internal/app/setup";
import { useGeneral } from "./general";
import { field, Heading, message, Row } from "./shared";

interface Checks {
  opencode: EngineStatus;
  claude: ClaudeStatus;
}

/**
 * Settings → Engine: the coding agents BMO can run triage through, found on
 * this Mac, and which one it uses. Claude Code runs with an Anthropic API
 * key only, never the Claude subscription login. r checks again.
 */
export function EngineTab() {
  const { general, error: generalError, save } = useGeneral();
  const [checks, setChecks] = useState<Checks | null>(null);
  const [error, setError] = useState("");

  const run = useCallback(async () => {
    setChecks(null);
    try {
      const [opencode, claude] = await Promise.all([Setup.CheckEngine(), Settings.CheckClaude()]);
      setChecks({ opencode, claude });
      setError("");
    } catch (err) {
      setError(message(err));
    }
  }, []);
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

  const chosen = general ? general.saved.engine || general.defaults.engine : "";
  const choose = (engine: string) => void save({ engine });

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto">
      <Heading title="Engine">
        The coding agent BMO drafts triage with. Either way it runs isolated: no tools, none of your
        own settings, hooks or memory, and only BMO's prompt.
      </Heading>
      {!checks && !error && (
        <p className="flex items-center gap-2 text-muted-foreground text-sm">
          <LoaderCircle className="size-4 animate-spin" /> Checking…
        </p>
      )}
      {checks && (
        <>
          <EngineCard
            name="OpenCode"
            chosen={chosen === "opencode"}
            onChoose={() => choose("opencode")}
            ok={checks.opencode.ok}
            problem={checks.opencode.path ? checks.opencode.problem : "OpenCode isn't installed."}
            fix={checks.opencode.fix}
          >
            <Row label="Found">
              {checks.opencode.path
                ? `${checks.opencode.version} at ${checks.opencode.path}`
                : "Not found"}
              <span className="text-muted-foreground">
                (BMO supports {checks.opencode.supported})
              </span>
            </Row>
            <Row label="Sign-in">Your own OpenCode login and provider keys</Row>
          </EngineCard>
          <EngineCard
            name="Claude Code"
            chosen={chosen === "claude"}
            onChoose={() => choose("claude")}
            ok={checks.claude.ok}
            problem={checks.claude.problem}
            fix={checks.claude.fix}
          >
            <Row label="Found">
              {checks.claude.path
                ? `${checks.claude.version} at ${checks.claude.path}`
                : "Not found"}
            </Row>
            <Row
              label="Anthropic API key"
              hint="Kept in your macOS Keychain. BMO never uses your Claude subscription login."
            >
              <KeyField saved={checks.claude.keySaved} onChange={run} />
            </Row>
          </EngineCard>
          <div className="rounded-lg border border-border bg-card px-4">
            <Row label="git" hint="To check issues against the code">
              {checks.opencode.gitOk
                ? checks.opencode.gitPath
                : "Not found: xcode-select --install"}
            </Row>
          </div>
        </>
      )}
      {(error || generalError) && (
        <p className="text-destructive text-sm">{error || generalError}</p>
      )}
      <footer className="mt-auto flex justify-end">
        <Button variant="outline" onClick={() => void run()} disabled={!checks && !error}>
          <RefreshCw /> Check again <Keycap>r</Keycap>
        </Button>
      </footer>
    </div>
  );
}

interface CardProps {
  name: string;
  chosen: boolean;
  onChoose: () => void;
  ok: boolean;
  problem: string;
  fix: string;
  children: ReactNode;
}

/** One engine: whether it's ready, what was found, and a button to use it for triage. */
function EngineCard({ name, chosen, onChoose, ok, problem, fix, children }: CardProps) {
  return (
    <section
      className={cn(
        "rounded-lg border bg-card px-4",
        chosen ? "border-primary ring-1 ring-primary" : "border-border",
      )}
    >
      <header className="flex items-center gap-2 border-border border-b py-3">
        <span className="font-medium text-sm">{name}</span>
        {ok ? (
          <CircleCheck className="size-4 text-primary" aria-label="Ready" />
        ) : (
          <CircleX className="size-4 text-muted-foreground" aria-label="Not ready" />
        )}
        <span className="flex-1" />
        {chosen ? (
          <span className="text-muted-foreground text-xs">Used for triage</span>
        ) : (
          <Button size="sm" variant="outline" onClick={onChoose}>
            Use for triage
          </Button>
        )}
      </header>
      {problem && (
        <Row label="Status">
          <span>{problem}</span>
        </Row>
      )}
      {children}
      {fix && (
        <Row label="To fix it" hint="Run this in Terminal, then check again">
          <CopyCommand command={fix} />
        </Row>
      )}
    </section>
  );
}

/** The API key field: paste and save, or remove the saved one. The key is never shown. */
function KeyField({ saved, onChange }: { saved: boolean; onChange: () => Promise<void> }) {
  const [key, setKey] = useState("");
  const [error, setError] = useState("");
  const act = async (f: () => Promise<void>) => {
    try {
      await f();
      setKey("");
      setError("");
      await onChange();
    } catch (err) {
      setError(message(err));
    }
  };
  return (
    <form
      className="flex w-full flex-wrap items-center gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        void act(() => Settings.SaveAnthropicKey(key));
      }}
    >
      {saved && (
        <span className="inline-flex items-center gap-1 text-xs">
          <KeyRound className="size-3.5" /> Saved
        </span>
      )}
      <input
        className={`${field} w-72`}
        type="password"
        autoComplete="off"
        placeholder={saved ? "Paste a new key to replace it" : "sk-ant-…"}
        value={key}
        onChange={(e) => setKey(e.target.value)}
      />
      <Button type="submit" size="sm" disabled={!key.trim()}>
        Save
      </Button>
      {saved && (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          onClick={() => void act(() => Settings.RemoveAnthropicKey())}
        >
          Remove
        </Button>
      )}
      {error && <p className="w-full text-destructive text-xs">{error}</p>}
    </form>
  );
}
