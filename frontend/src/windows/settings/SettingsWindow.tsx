import { Window } from "@wailsio/runtime";
import { cn } from "cn";
import { useEffect, useState } from "react";
import { AccountTab } from "./AccountTab";
import { AppTab } from "./AppTab";
import { EngineTab } from "./EngineTab";
import { ModelTab } from "./ModelTab";
import { ReposTab } from "./ReposTab";
import { RulesTab } from "./RulesTab";

const tabs = [
  { id: "repos", name: "Repos", view: ReposTab },
  { id: "rules", name: "Rules", view: RulesTab },
  { id: "model", name: "Model", view: ModelTab },
  { id: "engine", name: "Engine", view: EngineTab },
  { id: "account", name: "Account", view: AccountTab },
  { id: "app", name: "App", view: AppTab },
] as const;

/**
 * Settings, one window with tabs (docs/ux-spec.md §6.8), opened from the tray.
 * ⌘1–⌘6 switch tabs; esc closes the window when nothing inside handles it.
 */
export function SettingsWindow() {
  const [tab, setTab] = useState<(typeof tabs)[number]["id"]>("repos");

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const next = e.metaKey ? tabs[Number(e.key) - 1] : undefined;
      if (next) {
        e.preventDefault();
        setTab(next.id);
      } else if (e.key === "Escape" && !e.defaultPrevented) {
        void Window.Close();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const View = tabs.find((t) => t.id === tab)?.view ?? ReposTab;
  return (
    <main className="flex h-screen">
      <nav className="flex w-44 shrink-0 flex-col gap-0.5 border-border border-r bg-muted/40 px-2 pb-4">
        <div className="titlebar -mx-2 mb-2 h-9 shrink-0" />
        {tabs.map((t, i) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setTab(t.id)}
            aria-current={tab === t.id ? "page" : undefined}
            className={cn(
              "flex items-center justify-between rounded-md px-2 py-1.5 text-left text-sm",
              tab === t.id ? "bg-secondary font-medium" : "text-muted-foreground hover:bg-muted",
            )}
          >
            {t.name}
            <span className="font-mono text-[11px] text-muted-foreground">⌘{i + 1}</span>
          </button>
        ))}
      </nav>
      <section className="flex min-w-0 flex-1 flex-col px-6 pb-6">
        <div className="titlebar -mx-6 h-9 shrink-0" />
        <View key={tab} />
      </section>
    </main>
  );
}
