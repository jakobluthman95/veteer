import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTheme } from "next-themes";
import { TerminalService } from "@/lib/api";
import { TerminalAttached } from "@/components/terminal-attached";
import { draggedItem, dropProps, type ContextItem } from "@/lib/terminal-context";
import { liveTerminal, restyleTerminals, useTerminals, type TerminalTab } from "@/lib/terminals";
import { useAppearance } from "@/lib/use-appearance";
import { useProjectTint } from "@/lib/use-terminal-place";
import { cn } from "@/lib/utils";

/** Frames a terminal in its project's color, with a glow for what its agent does. */
export function TerminalFrame({ tab, className, children }: { tab: TerminalTab | undefined; className?: string; children: ReactNode }) {
  const { options } = useTerminals();
  const tint = useProjectTint(tab?.dir ?? "");
  const glow = useGlow(tab);
  return (
    <div style={tint?.style} data-glow={options?.still ? undefined : glow} className={cn("project-tint terminal-glow flex min-h-0 min-w-0", className)}>
      {children}
    </div>
  );
}

function useGlow(tab: TerminalTab | undefined) {
  const [done, setDone] = useState(false);
  const last = useRef({ key: tab?.key, state: tab?.state });
  useEffect(() => {
    const was = last.current;
    last.current = { key: tab?.key, state: tab?.state };
    const finished = was.key === tab?.key && was.state === "working" && tab?.state === "ready";
    setDone(finished);
    if (!finished) return;
    const t = setTimeout(() => setDone(false), 1800);
    return () => clearTimeout(t);
  }, [tab?.key, tab?.state]);
  if (tab?.state === "working" || tab?.state === "waiting") return tab.state;
  return done ? "done" : undefined;
}

export function ProjectChip({ dir }: { dir: string }) {
  const tint = useProjectTint(dir);
  if (!tint) return null;
  return (
    <span style={tint.style} className="project-tint flex min-w-0 items-center gap-1.5 text-xs">
      <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-(--project)" />
      <span className="truncate">{tint.name}</span>
    </span>
  );
}

/** Keeps the terminals in the chosen look, and gives the color behind them. */
export function useTerminalLook(): string {
  const { options } = useTerminals();
  const { resolvedTheme } = useTheme();
  const appearance = useAppearance();
  const mode = resolvedTheme === "light" ? "light" : "dark";
  useEffect(() => restyleTerminals(mode), [mode, appearance]);
  return options?.look?.[mode].background || "var(--background)";
}

/** Tells the app which terminal the user is looking at. */
function useShown(id: string) {
  useEffect(() => {
    const tell = () => void TerminalService.Show(document.hasFocus() ? id : "").catch(() => null);
    tell();
    window.addEventListener("focus", tell);
    window.addEventListener("blur", tell);
    return () => {
      window.removeEventListener("focus", tell);
      window.removeEventListener("blur", tell);
      void TerminalService.Show("").catch(() => null);
    };
  }, [id]);
}

/** One terminal's screen. A terminal can only be in one place at a time. */
export function TerminalScreen({ tab, children }: { tab: TerminalTab | undefined; children?: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  const dragged = draggedItem.use();
  const key = tab?.key ?? null;
  useShown(tab?.id ?? "");

  useEffect(() => {
    const t = liveTerminal(key);
    const el = box.current;
    if (!t || !el) return;
    t.show(el);
    let frame = 0;
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => t.fit());
    });
    observer.observe(el);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame);
      t.hide();
    };
  }, [key]);

  return (
    <>
      <div className="relative min-h-0 flex-1 overflow-hidden py-2 pl-3" {...dropProps(tab)}>
        <div ref={box} className="h-full" />
        {dragged && tab && (
          <div className="border-link bg-background/80 pointer-events-none absolute inset-2 z-10 flex items-center justify-center rounded-md border-2 border-dashed text-sm font-medium">
            {dropHint(dragged.kind, tab)}
          </div>
        )}
        {children}
      </div>
      {tab?.agent && tab.attached.length > 0 && (
        <div className="bg-background shrink-0 border-t px-2 py-1.5" {...dropProps(tab)}>
          <TerminalAttached tab={tab} onRemoved={() => liveTerminal(tab.key)?.term.focus()} />
        </div>
      )}
    </>
  );
}

function dropHint(kind: ContextItem["kind"], tab: TerminalTab) {
  if (!tab.agent) return kind === "finding" ? "Needs an agent in this terminal" : "Drop to put its path in this terminal";
  return kind === "finding" ? `Drop to give it to ${tab.label || "the agent"}` : "Drop to add it to your next prompt";
}
