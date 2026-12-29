import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { BoardWindow } from "@/windows/board/BoardWindow";
import { FirstRunWindow } from "@/windows/firstrun/FirstRunWindow";
import { SettingsWindow } from "@/windows/settings/SettingsWindow";
import { TrayWindow } from "@/windows/tray/TrayWindow";

// Every window loads this bundle; main.go gives each one its own #/route.
function WindowForRoute() {
  switch (window.location.hash) {
    case "#/firstrun":
      return <FirstRunWindow />;
    case "#/settings":
      return <SettingsWindow />;
    case "#/tray":
      return <TrayWindow />;
    default:
      return <BoardWindow />;
  }
}

const root = document.getElementById("root");
if (!root) throw new Error("missing #root element");

createRoot(root).render(
  <StrictMode>
    <WindowForRoute />
  </StrictMode>,
);
