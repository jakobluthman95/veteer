import { projectColors, type ProjectColor } from "./project-color.ts";

const [pink, teal, purple, orange, green, yellow, blue, red] = projectColors;
const labelColors = [pink, teal, purple, green, yellow, blue];

export type TypeKind = "bug" | "story" | "epic" | "subtask" | "task";
export type PriorityLevel = "urgent" | "high" | "medium" | "low";

export function typeKind(type: string): TypeKind {
  const t = type.toLowerCase();
  if (/bug|defect|incident/.test(t)) return "bug";
  if (/sub-?\s?task/.test(t)) return "subtask";
  if (/epic|initiative/.test(t)) return "epic";
  if (/story|feature|improvement/.test(t)) return "story";
  return "task";
}

export const typeColors: Record<TypeKind, ProjectColor> = { bug: red, story: green, epic: purple, subtask: teal, task: blue };

export function priorityLevel(priority: string): PriorityLevel {
  const p = priority.toLowerCase();
  if (/highest|blocker|critical|urgent/.test(p)) return "urgent";
  if (/high|major/.test(p)) return "high";
  if (/low|minor|trivial/.test(p)) return "low";
  return "medium";
}

/** Only what's pressing gets a color, so it stands out. */
export const priorityColors: Record<PriorityLevel, ProjectColor | null> = { urgent: red, high: orange, medium: null, low: null };

/** A label has the same color everywhere. Red and orange are kept for bugs and what's pressing. */
export function labelColor(label: string): ProjectColor {
  let i = 0;
  for (const c of label.toLowerCase()) i = (i * 31 + c.codePointAt(0)!) % 9973;
  return labelColors[i % labelColors.length];
}

const day = 24 * 60 * 60 * 1000;

/** A due date (YYYY-MM-DD) in words, and its color when it's close or has passed. */
export function dueLook(due: string, done: boolean, now = new Date()): { text: string; color: ProjectColor | null } | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(due);
  if (!m) return null;
  const date = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const days = Math.round((date.getTime() - today.getTime()) / day);
  const on = date.toLocaleDateString(undefined, { day: "numeric", month: "short", ...(date.getFullYear() !== now.getFullYear() && { year: "numeric" }) });
  if (done || days > 3) return { text: `Due ${on}`, color: null };
  if (days < 0) return { text: `Overdue since ${on}`, color: red };
  return { text: days === 0 ? "Due today" : days === 1 ? "Due tomorrow" : `Due ${on}`, color: orange };
}

export type Plan = {
  task: string;
  tickets: number;
  separate: boolean;
  /** The agent's name, or "" when the request is only copied. */
  agent: string;
  starts: boolean;
  /** False for an agent that runs in another app. */
  inTerminal: boolean;
  project: string;
  place: string;
  branch: string;
  doc: boolean;
};

/** What happens after Send, step by step. */
export function whatHappens(p: Plan): string[] {
  const many = p.separate && p.tickets > 1;
  const where =
    p.task !== "work" || p.place === "here"
      ? `in ${p.project}`
      : p.place === "branch"
        ? `in ${p.project}, on the new branch ${p.branch}`
        : many
          ? `each in its own worktree of ${p.project}`
          : `in a new worktree of ${p.project}`;
  const first = !p.agent
    ? "You get a text to paste to any agent."
    : !p.starts
      ? `The request goes to ${p.agent}, ${p.inTerminal ? "and its terminal opens in a small window here" : "where it runs now"}.`
      : many
        ? `${p.tickets} new ${p.agent} terminals start, ${where}. The first one opens in a small window here, where you can switch between them.`
        : `${p.agent} starts in a new terminal, ${where}. It opens in a small window here, so you can follow along and answer.`;
  const it = many ? "Each agent" : p.agent ? "It" : "The agent";
  const then =
    p.task === "investigate"
      ? `${it} reads the ticket and the code, and ${p.doc ? "writes the findings as a doc" : "answers in the terminal"}. No code is changed.`
      : p.task === "plan"
        ? `${it} writes a plan. You approve it or comment on it in Plan review. No code is changed.`
        : `${it} changes the code. You look at the changes in Code review. Nothing is committed or pushed unless you ask.`;
  return [first, then];
}

export type Pull = { number: number; url: string; state: string; draft: boolean; review: string; base: string };
type Known = { stage: string; pull: Pull | null };
export type StageLook = { text: string; color: ProjectColor | null; icon: "work" | "review" | "pull" | "merged"; pull: Pull | null };

/** The furthest step of the work on a ticket: what Dogumentor knows itself, else the pull requests Jira knows about. */
export function stageLook(t: { pulls?: string; pullCount?: number }, p?: Known | null): StageLook | null {
  const look = (text: string, color: ProjectColor | null, icon: StageLook["icon"]) => ({ text, color, icon, pull: p?.pull ?? null });
  switch (p?.stage) {
    case "merged":
      return look(p.pull?.base ? `Merged into ${p.pull.base}` : "Merged", purple, "merged");
    case "closed":
      return look("PR closed", null, "pull");
    case "draft":
      return look("Draft PR", null, "pull");
    case "approved":
      return look("PR approved", green, "pull");
    case "changes-requested":
      return look("Changes requested", orange, "pull");
    case "open":
      return look("PR open", blue, "pull");
  }
  const several = (t.pullCount ?? 0) > 1;
  switch (t.pulls) {
    case "open":
      return look(several ? `${t.pullCount} PRs open` : "PR open", blue, "pull");
    case "merged":
      return look(several ? `${t.pullCount} PRs merged` : "PR merged", purple, "merged");
    case "declined":
      return look("PR closed", null, "pull");
  }
  switch (p?.stage) {
    case "reviewed":
      return look("Reviewed", teal, "review");
    case "changes":
      return look("Has changes", yellow, "work");
    case "started":
      return look("Started", null, "work");
  }
  return null;
}

/** Whether the work on a ticket is merged, whatever its status in Jira says. */
export const isMerged = (t: { pulls?: string; pullCount?: number }, p?: Known | null) => stageLook(t, p)?.icon === "merged";

export function initials(name: string): string {
  const words = name.split(/\s+/).filter(Boolean);
  return ((words[0]?.[0] ?? "") + (words.length > 1 ? words[words.length - 1][0] : "")).toUpperCase();
}

/** A number of story points the user typed: null clears it, undefined isn't one. */
export function parsePoints(text: string): number | null | undefined {
  const t = text.trim().replace(",", ".");
  if (!t) return null;
  return /^\d+(\.\d+)?$/.test(t) && Number(t) <= 1000 ? Number(t) : undefined;
}
