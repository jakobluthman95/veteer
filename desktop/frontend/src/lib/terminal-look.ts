import type { ITheme } from "@xterm/xterm";
import { mix } from "./appearance.ts";

export type Colors = {
  background: string;
  foreground: string;
  cursor: string;
  cursorText: string;
  selection: string;
  selectionText: string;
  ansi: string[] | null;
};

export type Look = {
  light: Colors;
  dark: Colors;
  font: string;
  fontWeight: number;
  fontSize: number;
  lineHeight: number;
  letterSpacing: number;
  cursor: string;
  blink: boolean;
  scrollback: number;
  optionIsMeta: boolean;
  brightBold: boolean;
};

const ansiNames = [
  "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
  "brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue", "brightMagenta", "brightCyan", "brightWhite",
] as const;

function toTheme(c: Colors): ITheme {
  const out: ITheme = {
    background: c.background || undefined,
    foreground: c.foreground || undefined,
    cursor: c.cursor || undefined,
    cursorAccent: c.cursorText || c.background || undefined,
    selectionBackground: c.selection || undefined,
    selectionForeground: c.selectionText || undefined,
  };
  ansiNames.forEach((name, i) => {
    if (c.ansi?.[i]) out[name] = c.ansi[i];
  });
  return out;
}

/** Terminal colors made from the app's theme. `color` reads one of its CSS variables. */
export function appColors(color: (name: string) => string): Colors & { ansi: string[] } {
  const bg = color("background");
  const fg = color("foreground");
  const base = [
    mix(fg, bg, 0.25), color("danger"), color("success"), color("warning"),
    color("link"), color("highlight"), color("info"), mix(fg, bg, 0.75),
  ];
  const bright = [mix(fg, bg, 0.5), ...base.slice(1, 7).map((c) => mix(c, fg, 0.75)), fg];
  return {
    background: bg,
    foreground: fg,
    cursor: color("link"),
    cursorText: bg,
    selection: mix(color("link"), bg, 0.35),
    selectionText: "",
    ansi: [...base, ...bright],
  };
}

const plain = { lineHeight: 1.2, scrollback: 10000, fontSize: 13 };

/** The xterm.js options for a copied look, or for the app's theme without one. */
export function terminalOptions(look: Look | null, mode: "light" | "dark", fontSize: number, color: (name: string) => string) {
  const size = fontSize || look?.fontSize || plain.fontSize;
  const family = (name: string) => (/^[a-z-]+$/.test(name) ? name : `"${name.replace(/["\\]/g, "")}"`);
  const spacing = look ? Math.round((look.letterSpacing - 1) * size * 0.6) : 0;
  return {
    theme: toTheme(look ? look[mode] : appColors(color)),
    minimumContrastRatio: look ? 1 : 4.5,
    fontFamily: [look?.font && family(look.font), !look && "var(--app-font-mono)", "Menlo", "monospace"].filter(Boolean).join(", "),
    fontWeight: (look?.fontWeight || 400) as 400,
    fontWeightBold: Math.max(700, look?.fontWeight || 0) as 700,
    fontSize: size,
    lineHeight: look ? Math.max(1, look.lineHeight || 1) : plain.lineHeight,
    letterSpacing: spacing,
    cursorStyle: (look?.cursor || "block") as "block" | "bar" | "underline",
    cursorBlink: look?.blink ?? false,
    scrollback: Math.max(look?.scrollback ?? 0, plain.scrollback),
    macOptionIsMeta: look?.optionIsMeta ?? false,
    drawBoldTextInBrightColors: look?.brightBold ?? false,
  };
}

type Named = { title: string; command: string; dir: string; agent?: string; label?: string };

/** What a terminal is called in the list: its program, or its folder. Agents put a sign for their state before the title. */
export function terminalName(t: Named, home: string): string {
  if (t.agent) return t.title.replace(/^[^\p{L}\p{N}"'([<~/.]+/u, "").trim() || t.label || "Agent";
  if (t.command) return t.title || t.command;
  if (!t.dir || t.dir === home) return "Home";
  return t.dir.split("/").pop() || "/";
}

export type AgentState = "" | "starting" | "working" | "waiting" | "ready";

/** What an agent does, in words, and whether the user should look at it. */
export function agentStatus(t: { state: string; unseen: boolean }): { text: string; attention: boolean } {
  switch (t.state) {
    case "starting":
      return { text: "Starting", attention: false };
    case "working":
      return { text: "Working", attention: false };
    case "waiting":
      return { text: "Waiting for you", attention: true };
    case "ready":
      return t.unseen ? { text: "Done", attention: true } : { text: "Ready", attention: false };
  }
  return { text: "", attention: false };
}

export function shortPath(dir: string, home: string): string {
  return home && (dir === home || dir.startsWith(home + "/")) ? "~" + dir.slice(home.length) : dir;
}
