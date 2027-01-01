import { useCallback, useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import { toDraft } from "@/lib/settings";
import * as Updates from "../../../bindings/github.com/Souvikns/BMO/internal/app/updates";
import { useGeneral } from "./general";
import { field, Heading, message, Row } from "./shared";

/** Settings → App: how often BMO syncs, whether approved actions are really sent, and the version. ↵ saves. */
export function AppTab() {
  const { general, error, save } = useGeneral();
  const [minutes, setMinutes] = useState("");
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    if (general) setMinutes(toDraft(general.saved).syncMinutes);
  }, [general]);

  if (!general) return <Heading title="App" />;
  return (
    <form
      className="flex min-h-0 flex-1 flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        void save({ syncMinutes: minutes }).then(setSaved);
      }}
    >
      <Heading title="App" />
      <div className="rounded-lg border border-border bg-card px-4">
        <Row label="Sync every" hint="Starts with the next wait. ⌘R on the board syncs now">
          <input
            className={`${field} w-20`}
            type="number"
            min={1}
            max={1440}
            value={minutes}
            placeholder={String(general.defaults.syncMinutes)}
            onChange={(e) => {
              setSaved(false);
              setMinutes(e.target.value);
            }}
          />
          minutes
        </Row>
        <Row label="Sending">
          {general.dryRun ? (
            <span>
              Dry run: approved actions are logged, not sent to GitHub. <code>task dev</code> runs
              this way; BMO_SEND=1 turns sending on.
            </span>
          ) : (
            <span>On: approved actions are sent to GitHub after the 10-second buffer.</span>
          )}
        </Row>
        <VersionRow />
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

/** The running version and Check for updates (⌘U). A newer version opens the board's update dialog. */
function VersionRow() {
  const [current, setCurrent] = useState("");
  const [result, setResult] = useState("");
  const [checking, setChecking] = useState(false);

  const check = useCallback(async () => {
    setChecking(true);
    setResult("");
    try {
      const found = await Updates.Check();
      setResult(
        found ? `BMO ${found.version} is ready: see the board window.` : "You're up to date.",
      );
    } catch (err) {
      setResult(message(err));
    }
    setChecking(false);
  }, []);

  useEffect(() => {
    void Updates.Current().then(setCurrent);
  }, []);

  const dev = current === "dev";
  useEffect(() => {
    if (dev || !current) return;
    function onKey(e: KeyboardEvent) {
      if (e.metaKey && e.key === "u") {
        e.preventDefault();
        void check();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [check, current, dev]);

  return (
    <Row label="Version" hint={dev ? "Development build: it doesn't check for updates" : undefined}>
      <span className="tabular-nums">{current}</span>
      {!dev && current && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={checking}
          onClick={() => void check()}
        >
          Check for updates <Keycap>⌘U</Keycap>
        </Button>
      )}
      {result && <span className="text-muted-foreground">{result}</span>}
    </Row>
  );
}
