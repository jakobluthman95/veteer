import { LoadingIcon } from "@/components/icons";
import { agentStatus } from "@/lib/terminal-look";
import type { TerminalTab } from "@/lib/terminals";
import { cn } from "@/lib/utils";

/** What the agent in a terminal does now. */
export function TerminalState({ tab, after = "" }: { tab: TerminalTab; after?: string }) {
  const { text, attention } = agentStatus(tab);
  if (!text) return null;
  return (
    <>
      <span className={cn("inline-flex items-center gap-1 text-xs", attention && (tab.state === "waiting" ? "text-warning" : "text-success"), attention && "font-medium")}>
        {tab.state === "working" && <LoadingIcon className="size-3 animate-spin motion-reduce:animate-none" />}
        {attention && <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />}
        {text}
      </span>
      {after}
    </>
  );
}
