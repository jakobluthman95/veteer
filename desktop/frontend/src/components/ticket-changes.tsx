import { useState } from "react";
import { toast } from "sonner";
import { AssignIcon, ChevronDownIcon, CrossIcon, AddIcon, LoadingIcon, SignInIcon } from "@/components/icons";
import { TicketPills } from "@/components/ticket-pills";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage, TicketService, type Ticket, type TicketMove } from "@/lib/api";
import { parsePoints } from "@/lib/ticket-look";
import { assignMe, waitingChange, whenAllowed } from "@/lib/tickets";
import { cn } from "@/lib/utils";

export const statusDots: Record<string, string> = { "In Progress": "bg-info", "To Do": "bg-muted-foreground", Done: "bg-success" };

type Changing = { ticket: Ticket; mayWrite: boolean; onChanged?: () => void };

/** Asks once to let Dogumentor change tickets, and then makes the change that was asked for. */
export function AllowDialog({ signingIn }: { signingIn: boolean }) {
  const waiting = waitingChange.use();
  const [busy, setBusy] = useState(false);
  if (!waiting) return null;
  const close = () => {
    if (busy) void TicketService.CancelSignIn();
    waitingChange.set(null);
  };
  async function allow() {
    setBusy(true);
    try {
      await TicketService.AllowChanges();
      const { mayWrite } = await TicketService.State();
      const next = waitingChange.get();
      waitingChange.set(null);
      if (mayWrite) next?.run();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog open onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Let Dogumentor change tickets?</DialogTitle>
          <DialogDescription>So far it can only read them. Sign in to Atlassian again to allow changes.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-2 text-sm">
          <p>Dogumentor then changes only these, and only when you press something that says so:</p>
          <ul className="grid list-disc gap-1 pl-5">
            <li>assigning a ticket to you, or taking you off it</li>
            <li>status</li>
            <li>labels</li>
            <li>story points and completed story points</li>
          </ul>
          <p className="text-muted-foreground">Atlassian asks for access to change Jira in general, since it has nothing narrower. Agents don't get this access. To go back to reading only, sign out of Jira and sign in again.</p>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={close}>
            {busy ? "Cancel" : "Not now"}
          </Button>
          <Button disabled={busy} onClick={() => void allow()}>
            {busy ? <LoadingIcon className="animate-spin" /> : <SignInIcon />}
            {busy && signingIn ? "Finish in your browser" : "Sign in again"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export function AssignMe({ ticket, mayWrite, onChanged, size = "xs" }: Changing & { size?: "xs" | "sm" }) {
  const [busy, setBusy] = useState(false);
  return (
    <Button
      size={size}
      variant="outline"
      disabled={busy}
      aria-label={`Assign ${ticket.key} to me`}
      onClick={() =>
        whenAllowed(mayWrite, () => {
          setBusy(true);
          void assignMe(ticket.key, onChanged).finally(() => setBusy(false));
        })
      }
    >
      {busy ? <LoadingIcon className="animate-spin" /> : <AssignIcon />}
      Assign me
    </Button>
  );
}

export function StatusMenu({ ticket, mayWrite, onChanged }: Changing) {
  const [open, setOpen] = useState(false);
  const [moves, setMoves] = useState<TicketMove[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [finishing, setFinishing] = useState<TicketMove | null>(null);
  const show = () => {
    setMoves(null);
    setOpen(true);
    TicketService.Moves(ticket.key)
      .then((m) => setMoves(m ?? []))
      .catch((err) => {
        setOpen(false);
        toast.error(errorMessage(err));
      });
  };
  async function move(m: TicketMove, completed: number | null) {
    setBusy(true);
    try {
      await TicketService.MoveTo(ticket.key, m.id, completed);
      setFinishing(null);
      onChanged?.();
      toast.success(`${ticket.key} is in ${m.status} now`);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }
  const others = moves?.filter((m) => m.status !== ticket.status);
  return (
    <>
      <DropdownMenu open={open} onOpenChange={(o) => (o ? whenAllowed(mayWrite, show) : setOpen(false))}>
        <DropdownMenuTrigger asChild>
          <Button size="xs" variant="secondary" className="h-5 rounded-full" disabled={busy} aria-label={`Status: ${ticket.status}. Change it`}>
            {busy ? <LoadingIcon className="animate-spin" /> : <span aria-hidden="true" className={cn("size-1.5 rounded-full", statusDots[ticket.category] ?? "bg-muted-foreground")} />}
            {ticket.status}
            <ChevronDownIcon />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-56">
          {!moves && (
            <DropdownMenuItem disabled>
              <LoadingIcon className="animate-spin" />
              Reading the statuses…
            </DropdownMenuItem>
          )}
          {others?.length === 0 && <DropdownMenuItem disabled>Jira lets you move it nowhere</DropdownMenuItem>}
          {others?.map((m) => (
            <DropdownMenuItem key={m.id} disabled={!!m.needs} onSelect={() => (m.asksCompleted ? setFinishing(m) : void move(m, null))}>
              <span aria-hidden="true" className={cn("size-2 shrink-0 rounded-full", statusDots[m.category] ?? "bg-muted-foreground")} />
              <span className="grid">
                {m.status}
                {m.needs && <span className="text-xs">Needs {m.needs}. Do this one in Jira.</span>}
              </span>
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      {finishing && <FinishDialog ticket={ticket} move={finishing} busy={busy} onClose={() => setFinishing(null)} onMove={(n) => void move(finishing, n)} />}
    </>
  );
}

function FinishDialog({ ticket, move, busy, onClose, onMove }: { ticket: Ticket; move: TicketMove; busy: boolean; onClose: () => void; onMove: (completed: number | null) => void }) {
  const [text, setText] = useState(String(ticket.completed ?? ticket.points ?? ""));
  const value = parsePoints(text);
  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>
            Move {ticket.key} to {move.status}
          </DialogTitle>
          <DialogDescription>Jira asks for the completed story points with this.</DialogDescription>
        </DialogHeader>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (value !== undefined) onMove(value);
          }}
        >
          <div className="grid gap-1.5">
            <Label htmlFor="ticket-completed">
              Story points completed <span className="text-muted-foreground font-normal">(optional)</span>
            </Label>
            <Input id="ticket-completed" inputMode="decimal" value={text} aria-invalid={value === undefined} onChange={(e) => setText(e.target.value)} className="w-24" />
          </div>
          <DialogFooter>
            <Button type="button" variant="ghost" disabled={busy} onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || value === undefined}>
              {busy && <LoadingIcon className="animate-spin" />}
              Move to {move.status}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** The pills of a ticket, with its labels open to change. */
export function LabelEditor({ ticket, mayWrite, onChanged }: Changing) {
  const [adding, setAdding] = useState(false);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  async function set(add: string[], remove: string[]) {
    setBusy(true);
    try {
      await TicketService.SetLabels(ticket.key, add, remove);
      setText("");
      setAdding(false);
      onChanged?.();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <TicketPills
        ticket={ticket}
        action={(label) => (
          <button type="button" disabled={busy} aria-label={`Remove the label ${label}`} title="Remove" className="-mr-1 rounded-full opacity-70 hover:opacity-100" onClick={() => whenAllowed(mayWrite, () => void set([], [label]))}>
            <CrossIcon className="size-3" />
          </button>
        )}
      />
      {adding ? (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (text.trim()) void set([text.trim()], []);
          }}
        >
          <Input
            autoFocus
            aria-label="New label"
            placeholder="Label, then Enter"
            className="h-6 w-36 text-xs"
            value={text}
            disabled={busy}
            onChange={(e) => setText(e.target.value.replace(/\s/g, "-"))}
            onKeyDown={(e) => {
              if (e.key !== "Escape") return;
              e.stopPropagation();
              setAdding(false);
            }}
            onBlur={() => !text && setAdding(false)}
          />
        </form>
      ) : (
        <Button size="xs" variant="ghost" className="text-muted-foreground h-5 rounded-full" onClick={() => whenAllowed(mayWrite, () => setAdding(true))}>
          <AddIcon />
          Label
        </Button>
      )}
    </>
  );
}

/** A number of story points that turns into a field when it's pressed. */
export function PointsFact({ ticket, mayWrite, onChanged, completed }: Changing & { completed: boolean }) {
  const now = completed ? ticket.completed : ticket.points;
  const name = completed ? "Points completed" : "Story points";
  const [text, setText] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const value = parsePoints(text ?? "");
  async function save() {
    if (value === undefined) return;
    if (value === (now ?? null)) return setText(null);
    setBusy(true);
    try {
      await TicketService.SetPoints(ticket.key, completed, value);
      setText(null);
      onChanged?.();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="flex min-h-6 items-center justify-between gap-3">
      <dt className="text-muted-foreground">{name}</dt>
      <dd>
        {text === null ? (
          <button type="button" aria-label={`${name}: ${now ?? "none"}. Change it`} title="Change" className="hover:bg-accent -mr-1.5 rounded px-1.5 tabular-nums" onClick={() => whenAllowed(mayWrite, () => setText(String(now ?? "")))}>
            {now ?? <span className="text-muted-foreground">Add</span>}
          </button>
        ) : (
          <form
            className="flex items-center gap-1"
            onSubmit={(e) => {
              e.preventDefault();
              void save();
            }}
          >
            <Input
              autoFocus
              inputMode="decimal"
              aria-label={name}
              aria-invalid={value === undefined}
              disabled={busy}
              className="h-6 w-14 text-right text-xs"
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key !== "Escape") return;
                e.stopPropagation();
                setText(null);
              }}
            />
            <Button type="submit" size="xs" disabled={busy || value === undefined}>
              Save
            </Button>
          </form>
        )}
      </dd>
    </div>
  );
}
