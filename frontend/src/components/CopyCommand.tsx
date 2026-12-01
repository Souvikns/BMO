import { Clipboard } from "@wailsio/runtime";
import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";

/** A shell command the user can copy, used for fixes such as `gh auth login`. */
export function CopyCommand({ command }: { command: string }) {
  const [copied, setCopied] = useState(false);

  async function copy() {
    await Clipboard.SetText(command);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  }

  return (
    <div className="flex items-center gap-2 rounded-lg border border-border bg-card py-1 pr-1 pl-3">
      <code className="flex-1 truncate font-mono text-sm">{command}</code>
      <Button variant="ghost" size="sm" onClick={copy} aria-label="Copy command">
        {copied ? <Check /> : <Copy />}
        {copied ? "Copied" : "Copy"}
      </Button>
    </div>
  );
}
