import { useCallback, useEffect, useState } from "react";
import { type Draft, fromDraft, toDraft } from "@/lib/settings";
import type { General } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";
import * as Settings from "../../../bindings/github.com/Souvikns/BMO/internal/app/settings";
import { message } from "./shared";

/** useGeneral loads the app-wide settings and saves a form's changes to them. */
export function useGeneral() {
  const [general, setGeneral] = useState<General | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    try {
      setGeneral(await Settings.General());
    } catch (err) {
      setError(message(err));
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  /** save merges the changed fields into the saved settings; true when it saved. */
  const save = async (changes: Partial<Draft>): Promise<boolean> => {
    if (!general) return false;
    try {
      await Settings.SaveGeneral(fromDraft({ ...toDraft(general.saved), ...changes }));
      await load();
      setError("");
      return true;
    } catch (err) {
      setError(message(err));
      return false;
    }
  };
  return { general, error, save };
}
