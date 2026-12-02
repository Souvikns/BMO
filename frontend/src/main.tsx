import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { BoardWindow } from "@/windows/board/BoardWindow";
import { FirstRunWindow } from "@/windows/firstrun/FirstRunWindow";
import { ReposWindow } from "@/windows/repos/ReposWindow";

// Every window loads this bundle; main.go gives each one its own #/route.
function WindowForRoute() {
  switch (window.location.hash) {
    case "#/firstrun":
      return <FirstRunWindow />;
    case "#/repos":
      return <ReposWindow />;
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
