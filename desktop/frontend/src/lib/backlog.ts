import { useCallback, useEffect, useState } from "react";
import { errorMessage, TicketService, type Ticket } from "@/lib/api";
import { noNarrow, type Narrow, type SortBy } from "@/lib/ticket-list";
import { createStore } from "@/lib/store";

/** More than this isn't read; a search then asks Jira too. */
const most = 1000;
export const pageOfRows = 100;

type Kept = { id: string; tickets: Ticket[]; total: number; complete: boolean; checked: string };

/** The backlog that was shown last, so it's still there after opening a ticket. */
export const keptBacklog = createStore<Kept | null>(null);
export const backlogNarrow = createStore<Narrow>(noNarrow);
export const backlogSort = createStore<SortBy>("rank", "vtr.backlogSort");
/** Tickets that are merged but still open in Jira are left out until the user asks. */
export const backlogMerged = createStore(false, "vtr.backlogMerged");
export const backlogRows = createStore(pageOfRows);

export function narrowBacklog(change: Partial<Narrow>) {
  backlogNarrow.set({ ...backlogNarrow.get(), ...change });
  backlogRows.set(pageOfRows);
}

const unique = (list: Ticket[]) => [...new Map(list.map((t) => [t.key, t])).values()];

/** Reads a board's whole backlog. The first time, each part shows as soon as it's there. */
export function useBacklog(site: string, board: number, checked: string) {
  const id = `${site}/${board}`;
  const store = keptBacklog.use();
  const kept = store?.id === id ? store : null;
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [again, setAgain] = useState(0);
  useEffect(() => {
    const before = keptBacklog.get();
    const known = before?.id === id && before.complete;
    if (known && before.checked === checked && !again) return;
    let live = true;
    void (async () => {
      setBusy(true);
      setError("");
      try {
        let tickets: Ticket[] = [];
        let from = "";
        let total = 0;
        for (;;) {
          const page = await TicketService.Backlog(board, { text: "", unassigned: false, from });
          if (!live || !page) return;
          tickets = unique([...tickets, ...(page.tickets ?? [])]);
          total ||= page.total;
          const end = !page.next || page.next === from || tickets.length >= most;
          if (end || !known) keptBacklog.set({ id, tickets, total: Math.max(total, tickets.length), complete: end, checked });
          if (end) return;
          from = page.next;
        }
      } catch (err) {
        if (live) setError(errorMessage(err));
      } finally {
        if (live) setBusy(false);
      }
    })();
    return () => {
      live = false;
    };
  }, [id, board, checked, again]);
  const retry = useCallback(() => setAgain((n) => n + 1), []);
  return { kept, error, busy, retry };
}

/** Asks Jira for tickets that can't be in the list that was read. */
export function useJiraSearch(board: number, text: string) {
  const [found, setFound] = useState<{ text: string; tickets: Ticket[] } | null>(null);
  useEffect(() => {
    if (!text) return;
    let live = true;
    const timer = setTimeout(() => {
      TicketService.Backlog(board, { text, unassigned: false, from: "" })
        .then((p) => live && setFound({ text, tickets: p?.tickets ?? [] }))
        .catch(() => live && setFound({ text, tickets: [] }));
    }, 400);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [board, text]);
  return { looking: !!text && found?.text !== text, tickets: text && found?.text === text ? found.tickets : [] };
}

export async function rereadInBacklog(key: string) {
  const issue = (await TicketService.Ticket(key))?.issue;
  const now = keptBacklog.get();
  if (issue && now) keptBacklog.set({ ...now, tickets: now.tickets.map((t) => (t.key === key ? issue : t)) });
}
