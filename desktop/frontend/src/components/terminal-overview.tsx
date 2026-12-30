import { useEffect, useState } from "react";
import { toast } from "sonner";
import { AgentIcon, SendIcon, TerminalIcon } from "@/components/icons";
import { ProjectChip, TerminalFrame } from "@/components/terminal-pane";
import { TerminalAttached } from "@/components/terminal-attached";
import { TerminalState } from "@/components/terminal-state";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { errorMessage, TerminalService } from "@/lib/api";
import { dropProps } from "@/lib/terminal-context";
import { terminalName } from "@/lib/terminal-look";
import { choices, elapsed, lastLines, type Choice } from "@/lib/terminal-text";
import { liveTerminal, useTerminals, type TerminalTab } from "@/lib/terminals";
import { useNow } from "@/lib/use-terminal-place";

/** Every agent in the terminals at once, to see and answer them. */
export function TerminalOverview({ onOpen }: { onOpen: (key: number) => void }) {
  const { tabs, options } = useTerminals();
  const agents = tabs.filter((t) => t.agent && !t.ended);
  if (agents.length === 0)
    return (
      <Empty className="flex-1">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <AgentIcon />
          </EmptyMedia>
          <EmptyTitle>No agents running</EmptyTitle>
          <EmptyDescription>Start one with + in the sidebar. Each agent gets a card here, where you can follow and answer it.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  return (
    <ul aria-label="Agents" className="grid min-h-0 flex-1 auto-rows-max grid-cols-[repeat(auto-fill,minmax(20rem,1fr))] gap-4 overflow-y-auto p-4">
      {agents.map((t) => (
        <li key={t.key} className="min-w-0">
          <AgentCard tab={t} home={options?.home ?? ""} onOpen={() => onOpen(t.key)} />
        </li>
      ))}
    </ul>
  );
}

function AgentCard({ tab, home, onOpen }: { tab: TerminalTab; home: string; onOpen: () => void }) {
  const now = useNow();
  const [text, setText] = useState("");
  const [answered, setAnswered] = useState(false);
  const live = liveTerminal(tab.key);
  useEffect(() => void live?.connected(), [live]);
  useEffect(() => {
    if (!answered) return;
    const t = setTimeout(() => setAnswered(false), 3000);
    return () => clearTimeout(t);
  }, [answered]);
  useEffect(() => setAnswered(false), [tab.state]);

  const screen = live?.screen() ?? [];
  const lines = lastLines(screen, tab.state === "waiting" ? 12 : 7);
  const answers = tab.state === "waiting" && !answered ? choices(screen) : [];
  const name = terminalName(tab, home);
  const since = new Date(tab.since).getTime();

  async function answer(c: Choice) {
    const same = choices(live?.screen() ?? []).some((x) => x.key === c.key && x.label === c.label);
    if (!same) {
      toast.info("The question changed. Read it again before you answer.");
      return;
    }
    setAnswered(true);
    await live?.press(c.key);
  }

  async function send() {
    if (!text.trim() && tab.attached.length === 0) return;
    try {
      toast.success(await TerminalService.Send(tab.id, [text.trim(), ...tab.attached.map((a) => a.text)].filter(Boolean).join(" ")));
      tab.attached.forEach((a) => live?.detach(a.text));
      setText("");
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <TerminalFrame tab={tab} className="h-full">
      <article
        data-slot="card"
        aria-label={name}
        className="bg-card flex min-w-0 flex-1 flex-col gap-2 rounded-lg border p-3"
        {...dropProps(tab, onOpen)}
      >
        <div className="flex items-center gap-2">
          <AgentIcon className="text-muted-foreground size-4 shrink-0" />
          <h3 className="truncate text-sm font-medium">{name}</h3>
          <Button variant="ghost" size="icon-sm" className="ml-auto shrink-0" onClick={onOpen} aria-label={`Open the terminal of ${name}`} title="Open the terminal">
            <TerminalIcon />
          </Button>
        </div>
        <div className="text-muted-foreground flex items-center gap-2 text-xs">
          <TerminalState tab={tab} />
          {(tab.state === "working" || tab.state === "waiting") && since > 0 && <span className="tabular-nums">{elapsed(now - since)}</span>}
          {tab.queued > 0 && <span>{tab.queued === 1 ? "1 message waits" : `${tab.queued} messages wait`}</span>}
          <span className="ml-auto min-w-0">
            <ProjectChip dir={tab.dir} />
          </span>
        </div>
        <pre className="bg-muted/50 min-h-32 flex-1 overflow-hidden rounded-md p-2 font-mono text-[11px] leading-snug">
          {lines.map((l, i) => (
            <div key={i} className="truncate">
              {l}
            </div>
          ))}
        </pre>
        {tab.attached.length > 0 && <TerminalAttached tab={tab} />}
        {answers.length > 0 ? (
          <div role="group" aria-label="Answer" className="grid gap-1">
            {answers.map((c) => (
              <Button key={c.key} variant="outline" size="sm" className="h-auto min-h-7 justify-start py-1 text-left whitespace-normal" onClick={() => void answer(c)}>
                <span className="text-muted-foreground tabular-nums">{c.key}</span>
                {c.label}
              </Button>
            ))}
          </div>
        ) : tab.state === "waiting" ? (
          <Button variant="outline" size="sm" onClick={onOpen}>
            Answer in the terminal
          </Button>
        ) : (
          <form
            className="flex gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              void send();
            }}
          >
            <Input
              value={text}
              onChange={(e) => setText(e.target.value)}
              aria-label={`Message to ${name}`}
              placeholder={tab.state === "working" ? "Send when it's done…" : "Message…"}
              className="h-8 text-xs"
            />
            <Button type="submit" variant="outline" size="icon-sm" className="size-8" disabled={!text.trim() && tab.attached.length === 0} aria-label="Send">
              <SendIcon />
            </Button>
          </form>
        )}
      </article>
    </TerminalFrame>
  );
}
