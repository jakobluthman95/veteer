import { useEffect, useState } from "react";
import { toast } from "sonner";
import { AttentionIcon, CopyIcon, LoadingIcon, SendIcon } from "@/components/icons";
import { TargetText } from "@/components/target-options";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import {
  errorMessage,
  TerminalService,
  TicketPlace,
  TicketService,
  TicketTask,
  type RepoStatus,
  type Ticket,
  type TicketPlaces,
  type TicketSent,
} from "@/lib/api";
import { pickedTickets, ticketAgent, ticketPlace, ticketRoots } from "@/lib/tickets";
import { whatHappens } from "@/lib/ticket-look";
import { useTargets } from "@/lib/use-targets";

export const taskLabels: Record<string, string> = {
  [TicketTask.Investigate]: "Investigate",
  [TicketTask.Plan]: "Plan",
  [TicketTask.Work]: "Work on it",
};

const tasks = [
  { id: TicketTask.Investigate, hint: "Finds out what it's about in the code, and changes nothing." },
  { id: TicketTask.Plan, hint: "Writes a plan and sends it to Plan review." },
  { id: TicketTask.Work, hint: "Makes the change. It doesn't commit or push unless you ask." },
];

const copyOnly = "copy";
const start = "start:";

export function TicketSendDialog({
  tickets,
  task: firstTask,
  repos,
  onAddRepo,
  onClose,
  onOpenTerminal,
  onPeek,
}: {
  tickets: Ticket[];
  task: TicketTask;
  repos: RepoStatus[];
  onAddRepo: () => void;
  onClose: () => void;
  onOpenTerminal: (id: string) => void;
  onPeek: (id: string) => void;
}) {
  const jiraProject = tickets[0].project;
  const several = tickets.length > 1;
  const [task, setTask] = useState(firstTask);
  const [together, setTogether] = useState(false);
  const [root, setRoot] = useState(() => {
    const last = ticketRoots.get()[jiraProject];
    return repos.some((r) => r.path === last) ? last : repos.length === 1 ? repos[0].path : "";
  });
  const [places, setPlaces] = useState<TicketPlaces | null>(null);
  const [placeError, setPlaceError] = useState("");
  const [place, setPlace] = useState(ticketPlace.get() as TicketPlace);
  const [branch, setBranch] = useState("");
  const [base, setBase] = useState("");
  const [note, setNote] = useState("");
  const [doc, setDoc] = useState(false);
  const [agents, setAgents] = useState<{ id: string; label: string }[]>([]);
  const [target, setTarget] = useState(ticketAgent.get());
  const [busy, setBusy] = useState(false);
  const [results, setResults] = useState<TicketSent[] | null>(null);
  const targets = useTargets(root).filter((t) => t.running && /^(terminal|orca|session):/.test(t.id));

  useEffect(() => {
    void TerminalService.Options()
      .then((o) => {
        const list = o.agents ?? [];
        setAgents(list);
        setTarget((now) => (list.some((a) => start + a.id === now) ? now : list.length > 0 ? start + (list.find((a) => a.id === o.last?.agent) ?? list[0]).id : copyOnly));
      })
      .catch((err) => toast.error(errorMessage(err)));
  }, []);

  const { key, summary } = tickets[0];
  useEffect(() => {
    setPlaces(null);
    setPlaceError("");
    if (!root) return;
    let live = true;
    TicketService.Places(root, key, summary)
      .then((p) => {
        if (!live || !p) return;
        setPlaces(p);
        setBranch(p.suggested);
        setBase(p.base);
      })
      .catch((err) => live && setPlaceError(errorMessage(err)));
    return () => {
      live = false;
    };
  }, [root, key, summary]);

  const separate = several && !together;
  const working = task === TicketTask.Work;
  const wanted = separate ? TicketPlace.Worktree : place;
  const at = places && !places.repo ? TicketPlace.Here : wanted;
  const newBranch = working && at !== TicketPlace.Here;
  const startsNew = target.startsWith(start);
  const targetGone = !startsNew && target !== copyOnly && !targets.some((t) => t.id === target);

  const problem = !root
    ? ""
    : placeError
      ? placeError
      : separate && !startsNew
        ? "One agent per ticket needs new agents. Pick one to start, or give all tickets to one agent."
        : separate && working && places && !places.repo
          ? "This project isn't a git repo, so agents can't work in it at the same time. Give all tickets to one agent."
          : working && at === TicketPlace.Branch && places?.changed && places.branch !== branch.trim()
            ? "The project has changes that aren't committed. Commit or stash them first, or use a worktree."
            : "";
  const ready = !!root && !!places && !!target && !targetGone && !problem && (!newBranch || separate || (!!branch.trim() && !!base));

  const steps =
    ready &&
    whatHappens({
      task,
      tickets: tickets.length,
      separate,
      agent: target === copyOnly ? "" : startsNew ? (agents.find((a) => start + a.id === target)?.label ?? "The agent") : "the agent you picked",
      starts: startsNew,
      inTerminal: target.startsWith("terminal:"),
      project: repos.find((r) => r.path === root)?.name ?? "the project",
      place: at,
      branch: branch.trim(),
      doc,
    });

  async function send() {
    setBusy(true);
    try {
      const sent =
        (await TicketService.Send({
          keys: tickets.map((t) => t.key),
          together: !separate,
          task,
          root,
          place: at,
          branch: newBranch && !separate ? branch.trim() : "",
          base: newBranch ? base : "",
          note,
          doc: doc && task === TicketTask.Investigate,
          target: target === copyOnly ? "" : target,
        })) ?? [];
      ticketRoots.set({ ...ticketRoots.get(), [jiraProject]: root });
      if (startsNew) ticketAgent.set(target);
      if (working && !separate && places?.repo) ticketPlace.set(place);
      const failed = sent.some((s) => s.error);
      if (failed || target === copyOnly) {
        setResults(sent);
        return;
      }
      pickedTickets.set([]);
      onClose();
      const terminal = sent.find((s) => s.terminal)?.terminal;
      toast.success(sent.length > 1 ? `Started ${sent.length} agents` : sent[0]?.delivery, {
        description: [...new Set(sent.flatMap((s) => s.notes ?? []))].join(" ") || undefined,
        position: terminal ? "top-center" : undefined,
        action: terminal ? { label: "Open in Terminal", onClick: () => onOpenTerminal(terminal) } : undefined,
      });
      if (terminal) onPeek(terminal);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent className="flex max-h-[90vh] flex-col sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{several ? `Send ${tickets.length} tickets to an agent` : `Send ${key} to an agent`}</DialogTitle>
          <DialogDescription className={several ? "" : "truncate"} title={several ? undefined : summary}>
            {several ? tickets.map((t) => t.key).join(", ") : summary}
          </DialogDescription>
        </DialogHeader>
        {results ? (
          <Results results={results} onOpenTerminal={onOpenTerminal} />
        ) : (
          <div className="-mx-4 grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)] gap-5 overflow-y-auto px-4 py-1">
            <Choices
              label="What to do"
              value={task}
              onChange={(v) => setTask(v as TicketTask)}
              items={tasks.map((t) => ({ id: t.id, label: taskLabels[t.id], hint: t.hint }))}
            />
            {several && (
              <Choices
                label="Agents"
                value={together ? "one" : "each"}
                onChange={(v) => setTogether(v === "one")}
                items={[
                  { id: "each", label: "One per ticket", hint: "Each ticket gets a new agent, and a worktree of its own when they work on it." },
                  { id: "one", label: "One for all", hint: "The same agent gets all the tickets, in the same place." },
                ]}
              />
            )}
            <div className="grid gap-1.5">
              <Label htmlFor="ticket-project">Project</Label>
              {repos.length === 0 ? (
                <Button variant="outline" className="justify-self-start" onClick={onAddRepo}>
                  Add a project
                </Button>
              ) : (
                <Select value={root} onValueChange={setRoot}>
                  <SelectTrigger id="ticket-project" className="w-full">
                    <SelectValue placeholder="Pick a project" />
                  </SelectTrigger>
                  <SelectContent>
                    {repos.map((r) => (
                      <SelectItem key={r.path} value={r.path}>
                        {r.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </div>
            {working && places?.repo && !separate && (
              <Choices
                label="Where"
                value={place}
                onChange={(v) => setPlace(v as TicketPlace)}
                items={[
                  { id: TicketPlace.Worktree, label: "New worktree", hint: "A new branch in a folder of its own. Your checkout stays as it is, but packages have to be installed again." },
                  { id: TicketPlace.Branch, label: "New branch", hint: "Switches the project's own folder to a new branch. For repos that don't work well with worktrees." },
                  { id: TicketPlace.Here, label: "Current branch", hint: places.branch ? `Works on ${places.branch}, as it is now.` : "Works in the project as it is now." },
                ]}
              />
            )}
            {newBranch && places?.repo && (
              <div className="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
                {!separate && (
                  <div className="grid gap-1.5">
                    <Label htmlFor="ticket-branch">Branch name</Label>
                    <Input id="ticket-branch" value={branch} onChange={(e) => setBranch(e.target.value)} spellCheck={false} className="font-mono text-xs" />
                  </div>
                )}
                <div className="grid gap-1.5">
                  <Label htmlFor="ticket-base">Start from</Label>
                  <Select value={base} onValueChange={setBase}>
                    <SelectTrigger id="ticket-base" className="w-full">
                      <SelectValue placeholder="Pick a branch" />
                    </SelectTrigger>
                    <SelectContent>
                      {(places.bases ?? []).map((b) => (
                        <SelectItem key={b} value={b}>
                          {b}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </div>
            )}
            <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
              <Label htmlFor="ticket-agent">Agent</Label>
              <Select value={targetGone ? "" : target} onValueChange={setTarget}>
                <SelectTrigger id="ticket-agent" className="w-full">
                  <SelectValue placeholder="Pick an agent" />
                </SelectTrigger>
                <SelectContent>
                  {agents.length > 0 && (
                    <SelectGroup>
                      <SelectLabel>Start a new one in the terminal</SelectLabel>
                      {agents.map((a) => (
                        <SelectItem key={a.id} value={start + a.id}>
                          {a.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  )}
                  {targets.length > 0 && !separate && (
                    <SelectGroup>
                      <SelectLabel>Open now</SelectLabel>
                      {targets.map((t) => (
                        <SelectItem key={t.id} value={t.id} textValue={t.label}>
                          <TargetText target={t} />
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  )}
                  {!separate && (
                    <SelectGroup>
                      <SelectLabel>Another agent</SelectLabel>
                      <SelectItem value={copyOnly}>Copy the request</SelectItem>
                    </SelectGroup>
                  )}
                </SelectContent>
              </Select>
            </div>
            {task === TicketTask.Investigate && (
              <label className="flex items-center gap-2 text-sm">
                <Checkbox checked={doc} onCheckedChange={(v) => setDoc(v === true)} />
                Write the findings as a doc
              </label>
            )}
            <div className="grid gap-1.5">
              <Label htmlFor="ticket-note">
                Anything to add? <span className="text-muted-foreground font-normal">(optional)</span>
              </Label>
              <Textarea id="ticket-note" rows={2} value={note} placeholder="What the agent should know or look out for" onChange={(e) => setNote(e.target.value)} />
            </div>
            <div role="status" className="empty:hidden">
              {problem && (
                <p className="flex items-start gap-2 text-sm">
                  <AttentionIcon className="text-warning mt-0.5 size-4 shrink-0" />
                  {problem}
                </p>
              )}
            </div>
          </div>
        )}
        {steps && !results && (
          <section aria-label="What happens" className="bg-muted/50 grid gap-1.5 rounded-lg p-3 text-sm">
            <h3 className="font-medium">What happens</h3>
            <ol className="text-muted-foreground grid list-decimal gap-1 pl-4">
              {steps.map((s) => (
                <li key={s} className="break-words">
                  {s}
                </li>
              ))}
            </ol>
          </section>
        )}
        <DialogFooter>
          {results ? (
            <Button onClick={onClose}>Done</Button>
          ) : (
            <>
              <Button variant="ghost" onClick={onClose} disabled={busy}>
                Cancel
              </Button>
              <Button onClick={() => void send()} disabled={busy || !ready}>
                {busy ? <LoadingIcon className="animate-spin" /> : target === copyOnly ? <CopyIcon /> : <SendIcon />}
                {target === copyOnly ? "Prepare the request" : "Send"}
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Choices({
  label,
  value,
  onChange,
  items,
}: {
  label: string;
  value: string;
  onChange: (id: string) => void;
  items: { id: string; label: string; hint: string }[];
}) {
  return (
    <fieldset className="grid gap-2">
      <legend className="mb-2 text-sm font-medium">{label}</legend>
      <RadioGroup value={value} onValueChange={onChange} aria-label={label} className="grid gap-2">
        {items.map((i) => {
          const id = `ticket-${label}-${i.id}`.replace(/\s+/g, "-").toLowerCase();
          return (
            <div key={i.id} className="flex items-start gap-2">
              <RadioGroupItem value={i.id} id={id} className="mt-0.5" aria-describedby={`${id}-hint`} />
              <div className="grid gap-0.5">
                <Label htmlFor={id} className="font-normal">
                  {i.label}
                </Label>
                <span id={`${id}-hint`} className="text-muted-foreground text-xs">
                  {i.hint}
                </span>
              </div>
            </div>
          );
        })}
      </RadioGroup>
    </fieldset>
  );
}

function Results({ results, onOpenTerminal }: { results: TicketSent[]; onOpenTerminal: (id: string) => void }) {
  return (
    <ul className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)] gap-3 overflow-y-auto text-sm" aria-label="How it went">
      {results.map((r) => (
        <li key={(r.keys ?? []).join()} className="grid grid-cols-[minmax(0,1fr)] gap-2 rounded-lg border p-3">
          <span className="font-medium">{(r.keys ?? []).join(", ")}</span>
          <span className={r.error ? "flex items-start gap-2" : "text-muted-foreground"}>
            {r.error && <AttentionIcon className="text-warning mt-0.5 size-4 shrink-0" />}
            {r.error || r.delivery}
          </span>
          {[...(r.notes ?? [])].map((n) => (
            <span key={n} className="text-muted-foreground text-xs">
              {n}
            </span>
          ))}
          {r.text && (r.error || !r.terminal) && (
            <>
              <p className="bg-muted rounded-md p-2 font-mono text-xs break-words">{r.text}</p>
              <Button
                size="sm"
                variant="outline"
                className="justify-self-start"
                onClick={() =>
                  void navigator.clipboard.writeText(r.text).then(
                    () => toast.success("Copied"),
                    (err) => toast.error(errorMessage(err)),
                  )
                }
              >
                <CopyIcon />
                Copy
              </Button>
            </>
          )}
          {r.terminal && (
            <Button size="sm" variant="outline" className="justify-self-start" onClick={() => onOpenTerminal(r.terminal)}>
              Show the terminal
            </Button>
          )}
        </li>
      ))}
    </ul>
  );
}
