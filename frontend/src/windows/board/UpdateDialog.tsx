import { Events } from "@wailsio/runtime";
import { useEffect, useRef, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Markdown } from "@/components/Markdown";
import { Button } from "@/components/ui/button";
import { progressText, UPDATE_SHOW, type UpdateAction, updateKey } from "@/lib/update";
import * as Updates from "../../../bindings/github.com/Souvikns/BMO/internal/app/updates";
import type { Available } from "../../../bindings/github.com/Souvikns/BMO/internal/update/models";
import { Dialog } from "./Dialog";
import { message } from "./store";

// Must match app.EventUpdateAvailable in Go.
const UPDATE_AVAILABLE = "update:available";
// Wails' updater events (pkg/updater/events.go).
const DOWNLOAD_PROGRESS = "wails:updater:download-progress";
const VERIFYING = "wails:updater:verifying";
const INSTALLING = "wails:updater:installing";

type Phase = { kind: "ask" } | { kind: "working"; text: string } | { kind: "error"; text: string };

/**
 * Asks before installing a newer BMO (docs/specs/2027-01-02-release-and-update-design.md §5).
 * Nothing downloads until the maintainer picks Install and restart.
 */
export function UpdateDialog() {
  const [available, setAvailable] = useState<Available | null>(null);
  const [phase, setPhase] = useState<Phase>({ kind: "ask" });
  // "Later" hides a version until the next check finds it again.
  const later = useRef("");

  useEffect(() => {
    const show = (a: Available | null, force: boolean) => {
      if (!a || (!force && later.current === a.version)) return;
      setAvailable(a);
      setPhase({ kind: "ask" });
    };
    void Updates.Latest().then((a) => show(a, false));
    const offs = [
      Events.On(UPDATE_AVAILABLE, (e: { data: Available }) => show(e.data, true)),
      Events.On(UPDATE_SHOW, () => void Updates.Latest().then((a) => show(a, true))),
      Events.On(DOWNLOAD_PROGRESS, (e: { data: { written: number; total: number } }) =>
        setPhase({ kind: "working", text: progressText(e.data) }),
      ),
      Events.On(VERIFYING, () => setPhase({ kind: "working", text: "Checking the signature…" })),
      Events.On(INSTALLING, () => setPhase({ kind: "working", text: "Restarting…" })),
    ];
    return () => {
      for (const off of offs) off();
    };
  }, []);

  const act = (action: UpdateAction) => {
    if (!available || phase.kind === "working") return;
    if (action === "later") {
      later.current = available.version;
      setAvailable(null);
    } else if (action === "skip") {
      void Updates.Skip(available.version).then(() => setAvailable(null), showError);
    } else {
      setPhase({ kind: "working", text: "Starting the download…" });
      // On success BMO quits and relaunches, so this only ever settles on an error.
      void Updates.Install().catch(showError);
    }
  };
  const showError = (err: unknown) => setPhase({ kind: "error", text: message(err) });
  const actRef = useRef(act);
  actRef.current = act;

  useEffect(() => {
    if (!available) return;
    function onKey(e: KeyboardEvent) {
      const action = updateKey(e);
      if (!action) return;
      // Capture phase, so the Desk's own Enter and Esc never see these keys.
      e.preventDefault();
      e.stopImmediatePropagation();
      actRef.current(action);
    }
    window.addEventListener("keydown", onKey, { capture: true });
    return () => window.removeEventListener("keydown", onKey, { capture: true });
  }, [available]);

  if (!available) return null;
  const working = phase.kind === "working";
  return (
    <Dialog title={`BMO ${available.version} is ready`} onClose={() => act("later")}>
      <div className="max-h-80 overflow-y-auto rounded-md border border-border bg-background px-4 py-3 text-sm">
        {available.notes ? (
          <Markdown text={available.notes} />
        ) : (
          <p className="text-muted-foreground">No release notes.</p>
        )}
      </div>
      {working && <p className="text-muted-foreground text-sm">{phase.text}</p>}
      {phase.kind === "error" && (
        <p className="select-text text-destructive text-sm">
          Couldn't update: {phase.text}. Your current BMO is unchanged.
        </p>
      )}
      <footer className="flex items-center justify-end gap-2">
        <Button variant="ghost" disabled={working} onClick={() => act("skip")}>
          Skip this version <Keycap>⌘⌫</Keycap>
        </Button>
        <Button variant="outline" disabled={working} onClick={() => act("later")}>
          Later <Keycap>Esc</Keycap>
        </Button>
        <Button disabled={working} onClick={() => act("install")}>
          {phase.kind === "error" ? "Try again" : "Install and restart"}
          <Keycap className="border-primary-foreground/30 bg-transparent text-primary-foreground">
            ↵
          </Keycap>
        </Button>
      </footer>
    </Dialog>
  );
}
