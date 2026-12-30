import { useEffect, useRef, useState } from "react";
import {
  AddToDocIcon,
  ChangesPanelIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  CrossIcon,
  MiniTerminalIcon,
  OverviewIcon,
  SearchIcon,
  SettingsIcon,
  TerminalIcon,
  TurnsIcon,
} from "@/components/icons";
import { TerminalChangesPanel } from "@/components/terminal-changes";
import { askToClose } from "@/components/terminal-list";
import { TerminalOverview } from "@/components/terminal-overview";
import { ProjectChip, TerminalFrame, TerminalScreen, useTerminalLook } from "@/components/terminal-pane";
import { PromptsMenu } from "@/components/terminal-prompts";
import { SaveOutputDialog } from "@/components/terminal-save";
import { TerminalState } from "@/components/terminal-state";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { relativeTime } from "@/lib/format";
import { shortPath, terminalName } from "@/lib/terminal-look";
import { changesOpen, overviewOpen } from "@/lib/terminal-panels";
import { liveTerminal, openFirstTerminal, openTerminal, selectTerminal, useTerminals, type TerminalTab } from "@/lib/terminals";

export function TerminalHeader({ onOpenSettings, onMini }: { onOpenSettings: () => void; onMini: () => void }) {
  const overview = overviewOpen.use();
  return (
    <>
      <TerminalIcon className="text-muted-foreground size-4 shrink-0" />
      <span className="text-sm font-medium">Terminal</span>
      <div className="no-drag ml-auto flex items-center gap-1">
        <IconButton label="All agents (⌘E)" pressed={overview} onClick={() => overviewOpen.set(!overview)}>
          <OverviewIcon />
        </IconButton>
        <IconButton label="Mini terminal (⌘J)" onClick={onMini}>
          <MiniTerminalIcon />
        </IconButton>
        <IconButton label="Terminal settings" onClick={onOpenSettings}>
          <SettingsIcon />
        </IconButton>
      </div>
    </>
  );
}

export function TerminalView({ onOpenCode, onOpenDoc }: { onOpenCode: (root: string) => void; onOpenDoc: (rel: string) => void }) {
  const { tabs, active } = useTerminals();
  const overview = overviewOpen.use();
  const changes = changesOpen.use();
  const background = useTerminalLook();
  const [finding, setFinding] = useState(false);
  const [saving, setSaving] = useState<{ dir: string; output: string } | null>(null);
  const tab = tabs.find((t) => t.key === active);
  const latest = useRef(tab);
  latest.current = tab;

  useEffect(() => {
    void openFirstTerminal();
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!e.metaKey || e.altKey || e.ctrlKey || e.shiftKey || document.querySelector("[role=dialog], [role=alertdialog]")) return;
      if (e.key === "e") {
        e.preventDefault();
        overviewOpen.set(!overviewOpen.get());
        return;
      }
      if (overviewOpen.get() && e.key !== "t") return;
      const current = latest.current;
      const live = liveTerminal(current?.key ?? null);
      const run = {
        t: () => {
          overviewOpen.set(false);
          void openTerminal(current?.dir ?? "");
        },
        w: () => current && void askToClose(current),
        k: () => live?.term.clear(),
        f: () => current && setFinding(true),
        ArrowUp: () => live?.stepTurn(true),
        ArrowDown: () => live?.stepTurn(false),
      }[e.key];
      if (!run || (e.key.startsWith("Arrow") && !inTerminal(e.target))) return;
      e.preventDefault();
      run();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  if (tabs.length === 0) {
    return (
      <Empty className="flex-1">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <TerminalIcon />
          </EmptyMedia>
          <EmptyTitle>No terminal open</EmptyTitle>
          <EmptyDescription>Open one in your home folder, or pick a project and an agent with + in the sidebar.</EmptyDescription>
        </EmptyHeader>
        <EmptyContent>
          <Button size="sm" onClick={() => void openTerminal()}>
            <TerminalIcon />
            New terminal
          </Button>
        </EmptyContent>
      </Empty>
    );
  }

  if (overview)
    return (
      <TerminalOverview
        onOpen={(key) => {
          selectTerminal(key);
          overviewOpen.set(false);
        }}
      />
    );

  return (
    <div className="flex min-h-0 flex-1 p-3">
      <ResizablePanelGroup orientation="horizontal" className="overflow-visible!">
        <ResizablePanel id="terminal" minSize="30" className="flex min-w-0 overflow-visible!">
          <TerminalFrame tab={tab} className="flex-1">
            <section
              data-slot="card"
              aria-label={tab ? `Terminal: ${terminalName(tab, "")}` : "Terminal"}
              className="bg-background flex min-w-0 flex-1 flex-col overflow-hidden rounded-lg border"
            >
              {tab && (
                <PaneHeader
                  tab={tab}
                  changes={changes}
                  onFind={() => setFinding(true)}
                  onSave={() => setSaving({ dir: tab.dir, output: liveTerminal(tab.key)?.term.getSelection() ?? "" })}
                />
              )}
              <div className="flex min-h-0 flex-1 flex-col" style={{ background }}>
                <TerminalScreen tab={tab}>
                  {finding && tab && <Find key={tab.key} tabKey={tab.key} onClose={() => setFinding(false)} />}
                </TerminalScreen>
              </div>
            </section>
          </TerminalFrame>
        </ResizablePanel>
        {changes && tab && (
          <>
            <ResizableHandle className="mx-1.5 bg-transparent" />
            <ResizablePanel id="changes" defaultSize="38" minSize="22" maxSize="65" className="flex min-w-0">
              <TerminalChangesPanel key={tab.key} tab={tab} onOpenCode={onOpenCode} />
            </ResizablePanel>
          </>
        )}
      </ResizablePanelGroup>
      {saving && <SaveOutputDialog {...saving} onClose={() => setSaving(null)} onOpenDoc={onOpenDoc} />}
    </div>
  );
}

const inTerminal = (target: EventTarget | null) => target instanceof Element && !!target.closest(".xterm");

function PaneHeader({ tab, changes, onFind, onSave }: { tab: TerminalTab; changes: boolean; onFind: () => void; onSave: () => void }) {
  const { options } = useTerminals();
  const home = options?.home ?? "";
  return (
    <div className="@container/pane flex h-9 shrink-0 items-center gap-2 border-b pr-1 pl-3">
      <span className="truncate text-sm font-medium">{terminalName(tab, home)}</span>
      {tab.agent && (
        <span role="status" className="text-muted-foreground flex shrink-0 items-center gap-2 text-xs empty:hidden">
          <TerminalState tab={tab} />
          {tab.queued > 0 && <span>{tab.queued === 1 ? "1 message waits for it" : `${tab.queued} messages wait for it`}</span>}
        </span>
      )}
      <ProjectChip dir={tab.dir} />
      <span className="text-muted-foreground hidden truncate text-xs @2xl/pane:block">{shortPath(tab.dir, home)}</span>
      <div className="ml-auto flex shrink-0 items-center">
        {tab.selecting && (
          <IconButton label="Save the selected output as a doc" onClick={onSave}>
            <AddToDocIcon />
          </IconButton>
        )}
        {tab.turns.length > 0 && <TurnsMenu tab={tab} />}
        {tab.agent && <PromptsMenu tab={tab} />}
        <IconButton label="Changes in this project" pressed={changes} onClick={() => changesOpen.set(!changes)}>
          <ChangesPanelIcon />
        </IconButton>
        <IconButton label="Find (⌘F)" onClick={onFind}>
          <SearchIcon />
        </IconButton>
        <IconButton label="Close terminal (⌘W)" onClick={() => void askToClose(tab)}>
          <CrossIcon />
        </IconButton>
      </div>
    </div>
  );
}

function TurnsMenu({ tab }: { tab: TerminalTab }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label="Your prompts in this session" title="Your prompts in this session (⌘↑ and ⌘↓)">
          <TurnsIcon />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="max-h-96 w-72 overflow-y-auto" onCloseAutoFocus={(e) => e.preventDefault()}>
        {tab.turns.map((t, i) => (
          <DropdownMenuItem key={t.id} onSelect={() => liveTerminal(tab.key)?.showTurn(t.id)} title={t.prompt}>
            <span className="truncate">{t.prompt || `Turn ${i + 1}`}</span>
            <span className="text-muted-foreground ml-auto shrink-0 text-xs">{relativeTime(new Date(t.at))}</span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function Find({ tabKey, onClose }: { tabKey: number; onClose: () => void }) {
  const [query, setQuery] = useState("");
  const [missing, setMissing] = useState(false);
  const live = liveTerminal(tabKey);
  const look = (text: string, back: boolean, incremental = false) => {
    const found = text === "" || (back ? live?.search.findPrevious(text) : live?.search.findNext(text, { incremental }));
    setMissing(!found);
  };
  const close = () => {
    live?.search.clearDecorations();
    onClose();
    live?.term.focus();
  };
  return (
    <div
      role="search"
      className="bg-popover text-popover-foreground absolute top-2 right-4 z-10 flex items-center gap-1 rounded-lg border p-1 shadow-md"
      onKeyDown={(e) => {
        if (e.key === "Escape") close();
        if (e.key === "Enter") look(query, !e.shiftKey);
      }}
    >
      <Input
        autoFocus
        aria-label="Find in terminal"
        placeholder="Find"
        aria-invalid={missing}
        value={query}
        className="h-7 w-48 text-xs"
        onChange={(e) => {
          setQuery(e.target.value);
          look(e.target.value, true);
        }}
      />
      <span role="status" className="text-muted-foreground px-1 text-xs empty:hidden">
        {missing ? "Not found" : ""}
      </span>
      <IconButton label="Earlier match (Enter)" onClick={() => look(query, true)}>
        <ChevronUpIcon />
      </IconButton>
      <IconButton label="Later match (⇧Enter)" onClick={() => look(query, false)}>
        <ChevronDownIcon />
      </IconButton>
      <IconButton label="Close (Esc)" onClick={close}>
        <CrossIcon />
      </IconButton>
    </div>
  );
}

function IconButton({ label, pressed, onClick, children }: { label: string; pressed?: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant={pressed ? "secondary" : "ghost"} size="icon-sm" onClick={onClick} aria-label={label} aria-pressed={pressed}>
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}
