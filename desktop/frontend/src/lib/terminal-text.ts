export type Ref = { text: string; start: number; end: number };

const part = String.raw`(?:[\w@.+\-\[\]]+|\([\w-]+\))`;
const patterns = [
  new RegExp(String.raw`(^|[^\w/.~@-])((?:~\/|\.{1,2}\/|\/)?(?:${part}\/)*[\w@.+\-\[\]]*\w\.[A-Za-z][A-Za-z0-9]{0,9}(?::\d+(?::\d+)?|\(\d+(?:,\d+)?\))?)(?![\w/])`, "g"),
  /(^|[^\w/-])([A-Z][A-Z0-9]+-\d+)(?![\w-])/g,
  /(^|[^\w/&#])(#\d{1,7})(?!\w)/g,
];
const web = /\bhttps?:\/\/\S+/gi;

/** The pieces of a line that may name a file, a ticket or a pull request. Web addresses are left alone. */
export function findRefs(line: string): Ref[] {
  const taken: [number, number][] = [...line.matchAll(web)].map((m) => [m.index, m.index + m[0].length]);
  const out: Ref[] = [];
  for (const pattern of patterns) {
    for (const m of line.matchAll(pattern)) {
      const start = m.index + m[1].length;
      const end = start + m[2].length;
      if (taken.some(([a, b]) => start < b && end > a)) continue;
      taken.push([start, end]);
      out.push({ text: m[2], start, end });
    }
  }
  return out.sort((a, b) => a.start - b.start);
}

const frame = /[\u2500-\u259f]/g;

/** The last lines with something to read on a screen, without the boxes drawn around them. */
export function lastLines(screen: string[], count: number): string[] {
  return screen
    .map((l) => l.replace(frame, " ").replace(/^ {0,2}/, "").trimEnd())
    .filter((l) => l.trim() !== "")
    .slice(-count);
}

export type Choice = { key: string; label: string };

/** The numbered answers an agent offers at the end of its screen. A list with more below it than a hint is an old one. */
export function choices(screen: string[]): Choice[] {
  let out: Choice[] = [];
  let below = 0;
  for (const line of lastLines(screen, 24)) {
    below++;
    const m = line.match(/^\s*(?:[❯›>→*]\s*)?([1-9])[.)]\s+(\S.*)$/u);
    if (!m) continue;
    const n = Number(m[1]);
    if (n === 1) out = [];
    if (n !== out.length + 1) continue;
    out.push({ key: m[1], label: m[2].trim() });
    below = 0;
  }
  return out.length > 1 && below <= 4 ? out : [];
}

/** What the user wrote, on a line where an agent repeats it. */
export function promptOn(line: string): string {
  return line.replace(frame, " ").match(/^\s*[>❯›]\s+(\S.*)$/u)?.[1].trim() ?? "";
}

/** Whether Enter sends the prompt now, rather than picking from a list or starting a new line. */
export function sendsPrompt(screen: string[], beforeCursor: string): boolean {
  if (/\\$/.test(beforeCursor) || /(?:^|\s)@\S*$/.test(beforeCursor)) return false;
  if (/^\/\S*$/.test(promptOn(beforeCursor))) return false;
  return !screen.some((line) => /^\s*[❯›]\s*[1-9][.)]\s/u.test(line.replace(frame, " ")));
}

/** How long something has gone on, such as "4m 12s". */
export function elapsed(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m ${s % 60}s`;
  return `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`;
}

type Place = { project: string; branch: string; ticket: string };

/** Fills in a saved prompt's fields. */
export function fillPrompt(text: string, place: Place): string {
  const values: Record<string, string> = {
    project: place.project || "this project",
    branch: place.branch || "this branch",
    ticket: place.ticket || "this ticket",
  };
  return text.replace(/\{(project|branch|ticket)\}/g, (_, name: string) => values[name]);
}

/** Text to put in a terminal without it counting as pressing Enter. */
export function insertion(text: string, bracketed: boolean): string {
  // eslint-disable-next-line no-control-regex
  const plain = text.replace(/\r\n?/g, "\n").replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, "");
  return bracketed ? `\x1b[200~${plain}\x1b[201~` : plain.replace(/\s*[\n\t]\s*/g, " ");
}

/** A path as one word, for a shell or an agent. */
export const asWord = (path: string) => (/^[\w@%+=:,./~-]+$/.test(path) ? path : `'${path.replace(/'/g, `'\\''`)}'`);

/** A comment on changed lines, as a message for the agent that wrote them. */
export function commentMessage(file: string, c: { side: string; startLine: number; endLine: number; code: string; body: string }): string {
  const lines = c.startLine === c.endLine ? `${c.endLine}` : `${c.startLine}-${c.endLine}`;
  const code = c.code.split("\n");
  const shown = code.length > 12 ? [...code.slice(0, 12), "…"] : code;
  return `Comment on ${file}:${lines}${c.side === "old" ? " (the old version)" : ""}\n${shown.map((l) => "> " + l).join("\n")}\n\n${c.body}`;
}
