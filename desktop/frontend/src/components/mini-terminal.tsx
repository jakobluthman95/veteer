import { useEffect, useRef, type KeyboardEvent, type PointerEvent } from "react";
import { CrossIcon, FitIcon, GripIcon, TerminalIcon } from "@/components/icons";
import { ProjectChip, TerminalFrame, TerminalScreen, useTerminalLook } from "@/components/terminal-pane";
import { TerminalState } from "@/components/terminal-state";
import { Button } from "@/components/ui/button";
import { terminalName } from "@/lib/terminal-look";
import { miniOpen, miniPlace } from "@/lib/terminal-panels";
import { openFirstTerminal, selectTerminal, useTerminals } from "@/lib/terminals";

const small = { width: 460, height: 280 };
const large = { width: 720, height: 460 };
const margin = 12;

/** A small terminal that stays in view while the user reads or reviews. */
export function MiniTerminal({ onExpand }: { onExpand: () => void }) {
  const { tabs, active, options } = useTerminals();
  const place = miniPlace.use();
  const background = useTerminalLook();
  const drag = useRef<{ x: number; y: number; right: number; bottom: number } | null>(null);
  const tab = tabs.find((t) => t.key === active);
  const home = options?.home ?? "";
  const size = place.large ? large : small;

  useEffect(() => {
    void openFirstTerminal();
  }, []);

  const move = (right: number, bottom: number, big = place.large) => {
    const s = big ? large : small;
    const within = (n: number, max: number) => Math.round(Math.max(margin, Math.min(n, Math.max(margin, max - margin))));
    miniPlace.set({ right: within(right, window.innerWidth - s.width), bottom: within(bottom, window.innerHeight - s.height), large: big });
  };
  const moveRef = useRef(move);
  moveRef.current = move;
  useEffect(() => {
    const keep = () => moveRef.current(miniPlace.get().right, miniPlace.get().bottom);
    keep();
    window.addEventListener("resize", keep);
    return () => window.removeEventListener("resize", keep);
  }, []);

  const onKeyDown = (e: KeyboardEvent) => {
    const by = { ArrowLeft: [24, 0], ArrowRight: [-24, 0], ArrowUp: [0, 24], ArrowDown: [0, -24] }[e.key];
    if (!by) return;
    e.preventDefault();
    move(place.right + by[0], place.bottom + by[1]);
  };

  return (
    <div className="no-drag fixed z-40 max-w-[calc(100vw-24px)]" style={{ right: place.right, bottom: place.bottom, ...size }}>
      <TerminalFrame tab={tab} className="h-full">
        <section
          aria-label="Mini terminal"
          data-slot="card"
          className="bg-background flex min-w-0 flex-1 flex-col overflow-hidden rounded-lg border shadow-xl"
        >
          <div className="flex h-8 shrink-0 items-center gap-1.5 border-b pr-1 pl-1">
            <button
              type="button"
              aria-label="Move the mini terminal with the arrow keys, or drag it"
              className="text-muted-foreground hover:text-foreground flex size-6 shrink-0 cursor-grab touch-none items-center justify-center rounded active:cursor-grabbing"
              onKeyDown={onKeyDown}
              onPointerDown={(e: PointerEvent<HTMLButtonElement>) => {
                e.currentTarget.setPointerCapture(e.pointerId);
                drag.current = { x: e.clientX, y: e.clientY, right: place.right, bottom: place.bottom };
              }}
              onPointerMove={(e) => {
                const d = drag.current;
                if (d) move(d.right - (e.clientX - d.x), d.bottom - (e.clientY - d.y));
              }}
              onPointerUp={() => (drag.current = null)}
              onPointerCancel={() => (drag.current = null)}
            >
              <GripIcon className="size-4" />
            </button>
            {tabs.length > 1 ? (
              <select
                aria-label="Terminal"
                data-slot="native-select"
                value={active ?? ""}
                onChange={(e) => selectTerminal(Number(e.target.value))}
                className="bg-background h-6 max-w-48 min-w-0 truncate rounded border px-1 text-xs"
              >
                {tabs.map((t) => (
                  <option key={t.key} value={t.key}>
                    {terminalName(t, home)}
                  </option>
                ))}
              </select>
            ) : (
              <span className="truncate text-xs font-medium">{tab ? terminalName(tab, home) : "Terminal"}</span>
            )}
            {tab?.agent && (
              <span role="status" className="text-muted-foreground shrink-0">
                <TerminalState tab={tab} />
              </span>
            )}
            {tab && <ProjectChip dir={tab.dir} />}
            <div className="ml-auto flex shrink-0 items-center">
              <Button variant="ghost" size="icon-xs" onClick={() => move(place.right, place.bottom, !place.large)} aria-label={place.large ? "Make it smaller" : "Make it larger"} title={place.large ? "Smaller" : "Larger"}>
                <FitIcon />
              </Button>
              <Button variant="ghost" size="icon-xs" onClick={onExpand} aria-label="Open in the Terminal section" title="Open in the Terminal section">
                <TerminalIcon />
              </Button>
              <Button variant="ghost" size="icon-xs" onClick={() => miniOpen.set(false)} aria-label="Close the mini terminal" title="Close (⌘J)">
                <CrossIcon />
              </Button>
            </div>
          </div>
          <div className="flex min-h-0 flex-1 flex-col" style={{ background }}>
            <TerminalScreen tab={tab} />
          </div>
        </section>
      </TerminalFrame>
    </div>
  );
}
