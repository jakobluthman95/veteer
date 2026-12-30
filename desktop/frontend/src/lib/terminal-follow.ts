/** One step an agent takes, the way the app tells it. */
export type Step = { kind: string; file: string; line: number; endLine: number; text: string; at: string };

type Turn = { state: string; since: string };

const busy = (state: string) => state === "working" || state === "waiting";

/** The step to show, of the one known and one that just came in: they can arrive out of order. */
export function laterStep(known: Step | null, next: Step | null, state: string): Step | null {
  if (!next) return busy(state) ? known : null;
  return known && Date.parse(known.at) >= Date.parse(next.at) ? known : next;
}

const verbs: Record<string, string> = {
  read: "Reading",
  edit: "Editing",
  run: "Running:",
  search: "Searching for",
  web: "Looking up",
  agent: "Handed over:",
};

const alone: Record<string, string> = {
  run: "Running a command",
  search: "Searching",
  web: "Looking something up on the web",
  agent: "Handed work to another agent",
};

/** A step in words: what the agent does, and to what. */
export function stepWords(step: Step): { verb: string; what: string; lines: string } {
  const what = step.file ? step.file.slice(step.file.lastIndexOf("/") + 1) : step.text;
  if (!what) return { verb: alone[step.kind] ?? "Working", what: "", lines: "" };
  const lines = !step.line ? "" : step.endLine > step.line ? `lines ${step.line}–${step.endLine}` : `line ${step.line}`;
  return { verb: verbs[step.kind] ?? "Working on", what, lines };
}

/** A file saved just before the agent said it was done is still its work. */
const late = 1000;

/**
 * The file changed last, if that was after a time and during the agent's
 * turn. It's how to follow agents that don't tell their steps, and edits made
 * by commands and subagents. The files come last changed first.
 */
export function newestEdit<F extends { modified?: unknown; status: string }>(files: F[], after: number, turn: Turn): F | null {
  const file = files.find((f) => f.status !== "deleted");
  const at = file ? Date.parse(String(file.modified ?? "")) : NaN;
  if (!file || !(at > after)) return null;
  if (turn.state === "ready" && !(at <= Date.parse(turn.since) + late)) return null;
  return file;
}
