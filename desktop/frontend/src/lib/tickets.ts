import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { toast } from "sonner";
import { errorMessage, TicketService, type Ticket, type Tickets } from "@/lib/api";
import { createStore } from "@/lib/store";
import { noFilter, parseView } from "@/lib/ticket-list";
import { keptBacklog } from "@/lib/backlog";
import { useTerminals } from "@/lib/terminals";

export const ticketFilter = createStore(noFilter);
export const openTicket = createStore<string | null>(null);
export const pickedTickets = createStore<Ticket[]>([]);
/** The list that is shown: "mine", "board:<id>" or "backlog:<id>". */
export const ticketView = createStore("mine", "dgm.ticketView");
/** The project each Jira project's tickets were last sent to. */
export const ticketRoots = createStore<Record<string, string>>({}, "dgm.ticketRoots");
export const ticketAgent = createStore("", "dgm.ticketAgent");
export const ticketPlace = createStore("worktree", "dgm.ticketPlace");

const state = createStore<Tickets | null>(null);

async function load() {
  try {
    const next = await TicketService.State();
    state.set(next);
    if (next.loaded && !next.signedIn) {
      openTicket.set(null);
      pickedTickets.set([]);
      keptBacklog.set(null);
    }
  } catch (err) {
    toast.error(errorMessage(err));
  }
}

let followers = 0;
let off: (() => void) | undefined;

export function useTickets(): Tickets | null {
  useEffect(() => {
    if (followers++ === 0) off = Events.On("tickets:changed", () => void load());
    void load();
    return () => {
      if (--followers === 0) off?.();
    };
  }, []);
  return state.use();
}

const stale = 5 * 60 * 1000;

/** Reads the tickets again while the page is open and they're a few minutes old. */
export function useFreshTickets(data: Tickets | null) {
  const signedIn = !!data?.signedIn;
  const checked = data?.checked ? new Date(data.checked).getTime() : 0;
  useEffect(() => {
    if (!signedIn) return;
    const refresh = () => {
      if (!document.hidden && Date.now() - checked > stale) void TicketService.Refresh();
    };
    if (checked) refresh();
    const timer = setInterval(refresh, 60_000);
    return () => clearInterval(timer);
  }, [signedIn, checked]);
}

export function togglePicked(ticket: Ticket, on: boolean) {
  const rest = pickedTickets.get().filter((t) => t.key !== ticket.key);
  pickedTickets.set(on ? [...rest, ticket] : rest);
}

/** The board or list that is shown now. */
export function useTicketView(data: Tickets | null) {
  const view = parseView(ticketView.use(), data?.boards ?? []);
  return { ...view, followed: data?.boards?.find((b) => b.id === view.board) };
}

/** Keeps the progress up to date while the page is open. */
export function useTracking(signedIn: boolean) {
  const { tabs } = useTerminals();
  const states = tabs.map((t) => t.id + t.state).join();
  useEffect(() => {
    if (!signedIn) return;
    const timer = setTimeout(() => void TicketService.Track(), 1000);
    return () => clearTimeout(timer);
  }, [signedIn, states]);
  useEffect(() => {
    if (!signedIn) return;
    const look = () => {
      if (!document.hidden) void TicketService.Track();
    };
    const timer = setInterval(look, 60_000);
    const offs = [Events.On("review:changed", look), Events.On("agent-reviews:changed", look)];
    window.addEventListener("focus", look);
    return () => {
      clearInterval(timer);
      offs.forEach((off) => off());
      window.removeEventListener("focus", look);
    };
  }, [signedIn]);
}

/** Something the user wants to change, which waits until Dogumentor may. */
export const waitingChange = createStore<{ run: () => void } | null>(null);

/** Runs a change, or first asks the user to let Dogumentor change tickets. */
export function whenAllowed(mayWrite: boolean, run: () => void) {
  if (mayWrite) run();
  else waitingChange.set({ run });
}

export async function assignMe(key: string, done?: () => void) {
  try {
    await TicketService.AssignMe(key);
    done?.();
    toast.success(`${key} is yours now`, {
      action: {
        label: "Undo",
        onClick: () =>
          void TicketService.UnassignMe(key)
            .then(() => done?.())
            .catch((err) => toast.error(errorMessage(err))),
      },
    });
  } catch (err) {
    toast.error(errorMessage(err));
  }
}

export function useSignIn() {
  const [busy, setBusy] = useState(false);
  return {
    busy,
    async signIn() {
      setBusy(true);
      try {
        await TicketService.SignIn();
      } catch (err) {
        toast.error(errorMessage(err));
      } finally {
        setBusy(false);
      }
    },
  };
}
