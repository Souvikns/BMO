import { type ReactNode, useEffect, useState } from "react";
import { Keycap } from "@/components/Keycap";
import { Button } from "@/components/ui/button";
import * as Settings from "../../../bindings/github.com/Souvikns/BMO/internal/app/settings";
import { field, Heading, message, Row } from "./shared";

interface Props {
  repo: string;
  onDone: () => void;
  footerStart: ReactNode;
}

/**
 * A repo's stale policy: when BMO suggests a polite nudge on a thread waiting
 * on its author, when a kind close, and which labels are never closed. Both
 * still need your approval. ↵ saves.
 */
export function StalePolicyForm({ repo, onDone, footerStart }: Props) {
  const [nudge, setNudge] = useState("");
  const [close, setClose] = useState("");
  const [exempt, setExempt] = useState("");
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    Settings.StalePolicy(repo)
      .then((p) => {
        setNudge(String(p.nudgeDays));
        setClose(String(p.closeDays));
        setExempt((p.exempt ?? []).join(", "));
        setLoaded(true);
      })
      .catch((err: unknown) => setError(message(err)));
  }, [repo]);

  async function save() {
    try {
      await Settings.SaveStalePolicy(repo, {
        nudgeDays: Number(nudge) || 0,
        closeDays: Number(close) || 0,
        exempt: exempt
          .split(",")
          .map((l) => l.trim())
          .filter(Boolean),
      });
      onDone();
    } catch (err) {
      setError(message(err));
    }
  }

  return (
    <form
      className="flex min-h-0 flex-1 flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      <Heading title={`Stale policy · ${repo}`}>
        For threads waiting on their author. BMO only suggests the nudge or the close; you approve
        it. Changes apply the next time BMO reads a thread.
      </Heading>
      {loaded && (
        <div className="rounded-lg border border-border bg-card px-4">
          <Row label="Suggest a nudge after" hint="0 turns nudges off">
            <input
              className={`${field} w-20`}
              type="number"
              min={0}
              max={365}
              value={nudge}
              onChange={(e) => setNudge(e.target.value)}
              // biome-ignore lint/a11y/noAutofocus: the form opens to edit this field
              autoFocus
            />
            days
          </Row>
          <Row label="Suggest a kind close after" hint="0 never suggests a close">
            <input
              className={`${field} w-20`}
              type="number"
              min={0}
              max={365}
              value={close}
              onChange={(e) => setClose(e.target.value)}
            />
            days
          </Row>
          <Row
            label="Never close threads labelled"
            hint="Comma-separated. They still get nudges. A PR nobody has reviewed is never closed either."
          >
            <input
              className={`${field} w-full`}
              value={exempt}
              placeholder="bug, security"
              onChange={(e) => setExempt(e.target.value)}
            />
          </Row>
        </div>
      )}
      {error && <p className="text-destructive text-sm">{error}</p>}
      <footer className="mt-auto flex items-center gap-3">
        {footerStart}
        <span className="flex-1" />
        <Button type="submit" disabled={!loaded}>
          Save
          <Keycap className="border-primary-foreground/30 bg-transparent text-primary-foreground">
            ↵
          </Keycap>
        </Button>
      </footer>
    </form>
  );
}
