import type { TrustRow } from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import type { Settings as Saved } from "../../bindings/github.com/Souvikns/BMO/internal/store/models";

/** The numeric settings fields: their text in the form, "" for the default. */
export type Draft = Record<keyof Saved, string>;

/** toDraft turns saved settings into form text; 0 and "" mean the default. */
export function toDraft(s: Saved): Draft {
  const out = {} as Draft;
  for (const k of Object.keys(s) as (keyof Saved)[]) {
    const v = s[k];
    out[k] = v === 0 || v === "" ? "" : String(v);
  }
  return out;
}

/** fromDraft turns form text back into settings; blank means the default. */
export function fromDraft(d: Draft): Saved {
  const num = (v: string) => (v.trim() === "" ? 0 : Number(v));
  return {
    engine: d.engine.trim(),
    syncMinutes: num(d.syncMinutes),
    quickModel: d.quickModel.trim(),
    deepModel: d.deepModel.trim(),
    claudeQuickModel: d.claudeQuickModel.trim(),
    claudeDeepModel: d.claudeDeepModel.trim(),
    quickCap: num(d.quickCap),
    deepCap: num(d.deepCap),
    quickTimeoutSec: num(d.quickTimeoutSec),
    deepTimeoutSec: num(d.deepTimeoutSec),
  };
}

/** "38 ok · 1 edited · 1 rejected (95%)", or "No decisions yet". */
export function decisionsText(r: Pick<TrustRow, "stats" | "rate">): string {
  const { approved, edited, rejected } = r.stats;
  if (approved + edited + rejected === 0) return "No decisions yet";
  const parts = [`${approved} ok`];
  if (edited) parts.push(`${edited} edited`);
  if (rejected) parts.push(`${rejected} rejected`);
  return `${parts.join(" · ")} (${Math.round(r.rate * 100)}%)`;
}
