import { priorityLevel, typeKind, type PriorityLevel } from "./ticket-look.ts";


type Listed = { key: string; summary: string; status: string; category: string; project: string; labels: string[] | null; assignee?: string; assigneeId?: string };

/** Person is an account ID, "none" for unassigned tickets, or "" for everyone. */
export type TicketFilter = { query: string; status: string; project: string; person: string };

export const noFilter: TicketFilter = { query: "", status: "", project: "", person: "" };

const order = ["In Progress", "To Do", "Done"];
const rank = (category: string) => (order.includes(category) ? order.indexOf(category) : order.length);

export function filterTickets<T extends Listed>(list: T[], f: TicketFilter): T[] {
  const words = f.query.toLowerCase().split(/\s+/).filter(Boolean);
  return list.filter((t) => {
    if (f.status && t.status !== f.status) return false;
    if (f.project && t.project !== f.project) return false;
    if (f.person && (t.assigneeId || "none") !== f.person) return false;
    const text = [t.key, t.summary, ...(t.labels ?? [])].join(" ").toLowerCase();
    return words.every((w) => text.includes(w));
  });
}

/** Tickets by status: what's in progress first, and each group in the list's own order. */
export function groupTickets<T extends Listed>(list: T[]): { status: string; category: string; tickets: T[] }[] {
  const groups = new Map<string, { status: string; category: string; tickets: T[] }>();
  for (const t of list) {
    const group = groups.get(t.status);
    if (group) group.tickets.push(t);
    else groups.set(t.status, { status: t.status, category: t.category, tickets: [t] });
  }
  return [...groups.values()].sort((a, b) => rank(a.category) - rank(b.category));
}

export const uniqueProjects = (list: Listed[]) => [...new Set(list.map((t) => t.project))].sort();

/** Everyone who has a ticket, by name. */
export function people(list: Listed[]): { id: string; name: string; count: number }[] {
  const out = new Map<string, { id: string; name: string; count: number }>();
  for (const t of list) {
    if (!t.assigneeId) continue;
    const p = out.get(t.assigneeId) ?? { id: t.assigneeId, name: t.assignee ?? "", count: 0 };
    p.count++;
    out.set(t.assigneeId, p);
  }
  return [...out.values()].sort((a, b) => a.name.localeCompare(b.name));
}

export type TicketView = { kind: "mine" | "board" | "backlog"; board: number };

/** Which list is shown. A board that isn't followed anymore gives the user's own. */
export function parseView(view: string, boards: { id: number; type: string }[]): TicketView {
  const [kind, id] = view.split(":");
  const board = boards.find((b) => b.id === Number(id));
  if (!board || (kind !== "board" && kind !== "backlog") || (kind === "backlog" && !hasBacklog(board))) return { kind: "mine", board: 0 };
  return { kind, board: board.id };
}

/** Kanban boards have no backlog of their own. */
export const hasBacklog = (b: { type: string }) => b.type !== "kanban";

type Sortable = Listed & {
  type: string;
  priority: string;
  parent?: { key: string; summary: string } | null;
  points?: number | null;
  due?: string;
  created?: string;
  updated?: string;
};

/** What a list is narrowed down to. A ticket has to match one value of every kind that has any. */
export type Narrow = { query: string; assignee: string[]; status: string[]; type: string[]; priority: string[]; label: string[]; epic: string[] };
export type NarrowBy = Exclude<keyof Narrow, "query">;

export const noNarrow: Narrow = { query: "", assignee: [], status: [], type: [], priority: [], label: [], epic: [] };

/** Stands for tickets that have no value. */
export const none = "none";

function valuesOf(t: Sortable, by: NarrowBy): { value: string; name: string }[] {
  const one = (value?: string, name = value) => [value ? { value, name: name || value } : { value: none, name: "" }];
  switch (by) {
    case "assignee":
      return one(t.assigneeId, t.assignee);
    case "status":
      return one(t.status);
    case "type":
      return one(t.type);
    case "priority":
      return one(t.priority);
    case "label":
      return t.labels?.length ? t.labels.map((l) => ({ value: l, name: l })) : one();
    case "epic":
      // A sub-task's parent is a ticket, not an epic.
      return typeKind(t.type) !== "subtask" && t.parent ? one(t.parent.key, t.parent.summary) : one();
  }
}

/** The values to pick from, with how many tickets have each. "None" comes first, the rest by name. */
export function narrowOptions(list: Sortable[], by: NarrowBy): { value: string; name: string; count: number }[] {
  const out = new Map<string, { value: string; name: string; count: number }>();
  for (const t of list)
    for (const v of valuesOf(t, by)) {
      const known = out.get(v.value);
      if (known) known.count++;
      else out.set(v.value, { ...v, count: 1 });
    }
  const level = (name: string) => (by === "priority" ? levels.indexOf(priorityLevel(name)) : 0);
  return [...out.values()].sort((a, b) => Number(b.value === none) - Number(a.value === none) || level(a.name) - level(b.name) || a.name.localeCompare(b.name));
}

const kinds: NarrowBy[] = ["assignee", "status", "type", "priority", "label", "epic"];

export const isNarrowed = (n: Narrow) => !!n.query.trim() || kinds.some((k) => n[k].length > 0);

export function narrow<T extends Sortable>(list: T[], n: Narrow): T[] {
  const words = n.query.toLowerCase().split(/\s+/).filter(Boolean);
  const used = kinds.filter((k) => n[k].length > 0);
  return list.filter((t) => {
    if (!used.every((k) => valuesOf(t, k).some((v) => n[k].includes(v.value)))) return false;
    const text = [t.key, t.summary, t.assignee, t.parent?.summary, ...(t.labels ?? [])].join(" ").toLowerCase();
    return words.every((w) => text.includes(w));
  });
}

/** "rank" is the order the tickets were dragged into in Jira. */
export type SortBy = "rank" | "updated" | "created" | "oldest" | "priority" | "points" | "due";

const levels: PriorityLevel[] = ["urgent", "high", "medium", "low"];

/** Tickets that are the same, or lack the value, keep the order they have in Jira. */
export function sortTickets<T extends Sortable>(list: T[], by: SortBy): T[] {
  const time = (s?: string) => (s && Date.parse(s)) || 0;
  const compare: Record<Exclude<SortBy, "rank">, (a: T, b: T) => number> = {
    updated: (a, b) => time(b.updated) - time(a.updated),
    created: (a, b) => time(b.created) - time(a.created),
    oldest: (a, b) => time(a.created) - time(b.created),
    priority: (a, b) => levels.indexOf(priorityLevel(a.priority)) - levels.indexOf(priorityLevel(b.priority)),
    points: (a, b) => (b.points ?? -1) - (a.points ?? -1),
    due: (a, b) => (time(a.due) || Number.MAX_VALUE) - (time(b.due) || Number.MAX_VALUE),
  };
  return by === "rank" || !compare[by] ? list : [...list].sort(compare[by]);
}

export const isTicketNumber = (text: string) => /^([a-z][a-z0-9_]*-)?\d+$/i.test(text.trim());
