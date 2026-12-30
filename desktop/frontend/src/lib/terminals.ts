import { useSyncExternalStore } from "react";
import { Browser, Events, Stream } from "@wailsio/runtime";
import { Terminal, type IBufferLine, type IDecoration, type ILink, type IMarker } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { SearchAddon } from "@xterm/addon-search";
import { Unicode11Addon } from "@xterm/addon-unicode11";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { WebglAddon } from "@xterm/addon-webgl";
import "@xterm/xterm/css/xterm.css";
import { toast } from "sonner";
import { errorMessage, TerminalService, type TerminalInfo, type TerminalLink, type TerminalOptions } from "@/lib/api";
import { terminalOptions } from "@/lib/terminal-look";
import { laterStep, type Step } from "@/lib/terminal-follow";
import { asWord, findRefs, insertion, promptOn, sendsPrompt } from "@/lib/terminal-text";
import { hoverLink, openLink as openTerminalLink } from "@/lib/terminal-links";

export type TerminalTab = {
  key: number;
  title: string;
  dir: string;
  command: string;
  shell: string;
  ended: boolean;
  id: string;
  agent: string;
  label: string;
  state: string;
  unseen: boolean;
  queued: number;
  since: string;
  /** What the agent does right now, for agents that tell. */
  doing: Step | null;
  /** Its last step that was about a file, which stays when it does something else. */
  place: Step | null;
  /** The turns the user started that can still be scrolled to. */
  turns: Turn[];
  selecting: boolean;
  /** Docs, whiteboards and files that go with the next prompt. */
  attached: Attached[];
};

/** Text is the path, the way the agent gets it. */
export type Attached = { text: string; kind: "doc" | "board" | "file" | "image"; ref: string };

export type Turn = { id: number; at: number; prompt: string };

type State = { tabs: TerminalTab[]; active: number | null; options: TerminalOptions | null };

const Output = 0;
const Ended = 1;
const Past = 2;
const Input = 0;
const Drawn = 1;
const Resize = 2;

let state: State = { tabs: [], active: null, options: null };
const listeners = new Set<() => void>();
const live = new Map<number, LiveTerminal>();
let nextKey = 1;

function update(change: Partial<State>) {
  state = { ...state, ...change };
  listeners.forEach((l) => l());
}

function updateTab(key: number, change: Partial<TerminalTab>) {
  if (change.doing?.file) change = { ...change, place: change.doing };
  const tab = state.tabs.find((t) => t.key === key);
  if (!tab || (Object.keys(change) as (keyof TerminalTab)[]).every((k) => tab[k] === change[k])) return;
  update({ tabs: state.tabs.map((t) => (t.key === key ? { ...t, ...change } : t)) });
  if (change.agent === "" && tab.attached.length > 0) return updateTab(key, { attached: [] });
  if (tab.state === "ready" && change.state === "working") live.get(key)?.turnStarted();
}

export function useTerminals(): State {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => state,
  );
}

let mode: "light" | "dark" = "dark";

function currentOptions() {
  const css = getComputedStyle(document.documentElement);
  const color = (name: string) => css.getPropertyValue("--" + name).trim();
  const options = terminalOptions(state.options?.look ?? null, mode, state.options?.fontSize ?? 0, color);
  const theme = { ...options.theme, overviewRulerBorder: "#00000000" };
  return { ...options, theme, overviewRuler: { width: 12 }, fontFamily: options.fontFamily.replace("var(--app-font-mono)", color("app-font-mono") || "Menlo") };
}

/** Draws every terminal again after the look, the theme or light and dark changed. */
export function restyleTerminals(next = mode) {
  mode = next;
  for (const t of live.values()) t.restyle();
}

export function setTerminalOptions(options: TerminalOptions) {
  update({ options });
  restyleTerminals();
}

const openLink = (e: MouseEvent, uri: string) => {
  if (e.metaKey && /^https?:\/\//i.test(uri)) void Browser.OpenURL(uri);
};

const encoder = new TextEncoder();
const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));

const known = new Map<string, { link: TerminalLink | null; at: number }>();
const fresh = 5000;

async function linksIn(dir: string, texts: string[]): Promise<Map<string, TerminalLink>> {
  const id = (text: string) => dir + "\n" + text;
  const now = Date.now();
  const unknown = [...new Set(texts)].filter((t) => now - (known.get(id(t))?.at ?? 0) > fresh);
  if (unknown.length > 0) {
    if (known.size > 2000) known.clear();
    const found = (await TerminalService.Links(dir, unknown)) ?? [];
    for (const t of unknown) known.set(id(t), { link: found.find((l) => l.text === t) ?? null, at: now });
  }
  return new Map(texts.flatMap((t) => (known.get(id(t))?.link ? [[t, known.get(id(t))!.link!]] : [])));
}

/** A row's text, and the column each of its characters starts in. */
function readRow(line: IBufferLine, cols: number) {
  let text = "";
  const at: number[] = [];
  for (let x = 0; x < cols; x++) {
    const cell = line.getCell(x);
    if (!cell || cell.getWidth() === 0) continue;
    const chars = cell.getChars() || " ";
    for (let i = 0; i < chars.length; i++) at.push(x);
    text += chars;
  }
  return { text, at };
}

function message(kind: number, body: Uint8Array): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(body.length + 1);
  out[0] = kind;
  out.set(body, 1);
  return out;
}

class LiveTerminal {
  readonly key = nextKey++;
  readonly search = new SearchAddon();
  readonly term: Terminal;
  private readonly fitter = new FitAddon();
  private readonly box = document.createElement("div");
  private readonly dir: string;
  private readonly agent: string;
  private id: string | null;
  private socket: ReturnType<typeof Stream> | null = null;
  private webgl: WebglAddon | null = null;
  private starting = false;
  private startedAt = Date.now();
  private replaying = false;
  private drawn = 0;
  private gone = false;
  /** What the user types while attached paths are being added to the prompt before it. */
  private held: string[] | null = null;
  private turns: (Turn & { marker: IMarker; mark?: IDecoration })[] = [];

  constructor(dir: string, id: string | null, agent = "") {
    this.dir = dir;
    this.agent = agent;
    this.id = id;
    this.box.className = "h-full";
    this.box.addEventListener("paste", (e) => this.paste(e), true);
    this.term = new Terminal({
      ...currentOptions(),
      allowProposedApi: true,
      macOptionClickForcesSelection: true,
      linkHandler: { activate: openLink },
    });
    this.term.loadAddon(this.fitter);
    this.term.loadAddon(this.search);
    this.term.loadAddon(new WebLinksAddon(openLink));
    this.term.registerLinkProvider({
      provideLinks: (y, done) => void this.links(y).then(done, () => done(undefined)),
    });
    this.term.onSelectionChange(() => updateTab(this.key, { selecting: this.term.hasSelection() }));
    this.term.loadAddon(new Unicode11Addon());
    this.term.unicode.activeVersion = "11";
    this.term.attachCustomKeyEventHandler((e) => !e.metaKey);
    this.term.onData((data) => {
      if (this.held) this.held.push(data);
      else if (data !== "\r" || !this.sendAttached()) this.type(encoder.encode(data));
    });
    this.term.onBinary((data) => this.type(Uint8Array.from(data, (c) => c.charCodeAt(0))));
    this.term.onResize(() => this.sendSize());
    this.term.onTitleChange((title) => updateTab(this.key, { title }));
  }

  private send(kind: number, body: Uint8Array) {
    if (this.socket?.readyState === 1) this.socket.send(message(kind, body));
  }

  private type(data: Uint8Array) {
    if (!this.replaying) this.send(Input, data);
  }

  /** The rows a long line was wrapped over, as one text. */
  private async links(y: number): Promise<ILink[] | undefined> {
    const buffer = this.term.buffer.active;
    let first = y - 1;
    while (first > 0 && y - 1 - first < 8 && buffer.getLine(first)?.isWrapped) first--;
    let text = "";
    const at: { x: number; y: number }[] = [];
    for (let row = first; row < first + 16; row++) {
      const line = buffer.getLine(row);
      if (!line || (row > first && !line.isWrapped)) break;
      const r = readRow(line, this.term.cols);
      text += r.text;
      at.push(...r.at.map((x) => ({ x: x + 1, y: row + 1 })));
    }
    const refs = findRefs(text).filter((r) => at[r.start].y <= y && at[r.end - 1].y >= y);
    if (refs.length === 0) return undefined;
    const found = await linksIn(this.tab()?.dir ?? "", refs.map((r) => r.text));
    return refs.flatMap((r) => {
      const link = found.get(r.text);
      if (!link) return [];
      return {
        range: { start: at[r.start], end: at[r.end - 1] },
        text: r.text,
        activate: (e: MouseEvent) => {
          if (e.metaKey) openTerminalLink(link, e, this.key);
        },
        hover: (e: MouseEvent) => hoverLink(link, e),
        leave: () => hoverLink(null),
      };
    });
  }

  /** What's on the screen now, row by row. */
  screen(): string[] {
    const b = this.term.buffer.active;
    return Array.from({ length: this.term.rows }, (_, i) => b.getLine(b.baseY + i)?.translateToString(true) ?? "");
  }

  /** Marks where a turn began in the scrollbar, once the agent has printed the prompt. */
  turnStarted() {
    setTimeout(() => {
      const b = this.term.buffer.active;
      if (this.gone || b.type === "alternate") return;
      const cursor = b.baseY + b.cursorY;
      const last = this.turns.at(-1)?.marker.line ?? -1;
      let line = cursor;
      let prompt = "";
      for (let y = cursor; y > Math.max(last, cursor - 60, -1); y--) {
        prompt = promptOn(b.getLine(y)?.translateToString(true) ?? "");
        if (prompt) {
          line = y;
          break;
        }
      }
      const marker = this.term.registerMarker(line - cursor);
      if (!marker) return;
      const mark = this.term.registerDecoration({ marker, overviewRulerOptions: { color: this.turnColor(), position: "full" } });
      const turn = { id: marker.id, at: Date.now(), prompt, marker, mark };
      this.turns.push(turn);
      const tell = () => updateTab(this.key, { turns: this.turns.map(({ id, at, prompt }) => ({ id, at, prompt })) });
      marker.onDispose(() => {
        this.turns = this.turns.filter((t) => t !== turn);
        tell();
      });
      tell();
    }, 400);
  }

  private turnColor() {
    return getComputedStyle(document.documentElement).getPropertyValue("--link").trim();
  }

  showTurn(id: number) {
    const line = this.turns.find((t) => t.id === id)?.marker.line ?? -1;
    if (line >= 0) this.term.scrollToLine(line);
    this.term.focus();
  }

  /** Scrolls to the turn before or after the one at the top of the screen. */
  stepTurn(back: boolean) {
    const top = this.term.buffer.active.viewportY;
    const lines = this.turns.map((t) => t.marker.line).sort((a, b) => a - b);
    const to = back ? lines.filter((l) => l < top).at(-1) : lines.find((l) => l > top);
    if (to !== undefined) this.term.scrollToLine(to);
    else if (!back) this.term.scrollToBottom();
  }

  /** Connects the terminal without showing it. */
  async connected(): Promise<boolean> {
    void this.start();
    for (let i = 0; i < 60 && !this.gone; i++) {
      if (this.socket?.readyState === 1) return true;
      await wait(50);
    }
    return false;
  }

  /** Types keys, as if the user pressed them. */
  async press(keys: string) {
    if (await this.connected()) this.send(Input, encoder.encode(keys));
  }

  /** Puts text where the user types, without pressing Enter. */
  async insert(text: string) {
    await this.press(insertion(text, this.term.modes.bracketedPasteMode));
  }

  private paste(e: ClipboardEvent) {
    if (!e.clipboardData?.types.includes("Files")) return;
    e.preventDefault();
    e.stopPropagation();
    const text = e.clipboardData.getData("text/plain");
    void this.takeFiles(false).then((took) => {
      if (!took && text) this.term.paste(text);
    });
  }

  /** Takes the files the user pasted, or dropped from another app. */
  async takeFiles(drop: boolean): Promise<boolean> {
    try {
      const files = (await TerminalService.Pasted(drop)) ?? [];
      for (const f of files) {
        const text = asWord(f.path);
        if (this.tab()?.agent) this.attach({ text, kind: f.image ? "image" : "file", ref: f.path });
        else await this.insert(text + " ");
      }
      return files.length > 0;
    } catch (err) {
      toast.error(errorMessage(err));
      return false;
    }
  }

  attach(item: Attached) {
    const now = this.tab()?.attached ?? [];
    updateTab(this.key, { attached: [...now.filter((a) => a.text !== item.text), item] });
  }

  detach(text: string) {
    updateTab(this.key, { attached: (this.tab()?.attached ?? []).filter((a) => a.text !== text) });
  }

  /** Adds what's attached to the prompt the user sends with Enter. False when there's nothing to add, or Enter does something else now. */
  private sendAttached(): boolean {
    const tab = this.tab();
    if (this.replaying || !tab?.agent || tab.attached.length === 0 || tab.state === "waiting") return false;
    const b = this.term.buffer.active;
    const before = b.getLine(b.baseY + b.cursorY)?.translateToString(false, 0, b.cursorX) ?? "";
    if (!sendsPrompt(this.screen(), before)) return false;
    const paths = tab.attached.map((a) => a.text).join(" ");
    updateTab(this.key, { attached: [] });
    this.held = [];
    void (async () => {
      await this.press("\x05");
      await this.insert(" " + paths);
      await wait(200);
      const held = this.held ?? [];
      this.held = null;
      for (const data of ["\r", ...held]) this.type(encoder.encode(data));
    })();
    return true;
  }

  private sendSize() {
    if (!this.term.element) return;
    const body = new DataView(new ArrayBuffer(4));
    body.setUint16(0, this.term.cols);
    body.setUint16(2, this.term.rows);
    this.send(Resize, new Uint8Array(body.buffer));
  }

  show(container: HTMLElement) {
    container.append(this.box);
    if (!this.term.element) this.term.open(this.box);
    this.useWebgl();
    this.fit();
    this.term.focus();
    void this.start();
  }

  hide() {
    this.webgl?.dispose();
    this.webgl = null;
    this.box.remove();
  }

  private useWebgl() {
    if (this.webgl) return;
    try {
      const webgl = new WebglAddon();
      webgl.onContextLoss(() => {
        webgl.dispose();
        if (this.webgl === webgl) this.webgl = null;
      });
      this.term.loadAddon(webgl);
      this.webgl = webgl;
    } catch {
      this.webgl = null;
    }
  }

  fit() {
    if (this.box.clientWidth > 0 && this.box.clientHeight > 0) this.fitter.fit();
  }

  restyle() {
    Object.assign(this.term.options, currentOptions());
    for (const t of this.turns) if (t.mark) t.mark.options = { overviewRulerOptions: { color: this.turnColor(), position: "full" } };
    this.fit();
  }

  private async start() {
    if (this.starting) return;
    this.starting = true;
    try {
      if (!this.id) {
        const info = await TerminalService.Start(this.dir, this.agent, this.term.cols, this.term.rows);
        this.id = info.id;
        updateTab(this.key, pick(info));
        if (this.agent) void TerminalService.Options().then((options) => update({ options }));
      }
    } catch (err) {
      toast.error(errorMessage(err));
      this.remove();
      return;
    }
    if (this.gone) {
      void TerminalService.Close(this.id);
      return;
    }
    this.connect(this.id);
  }

  private connect(id: string) {
    const socket = Stream("terminal");
    this.socket = socket;
    socket.binaryType = "arraybuffer";
    socket.onopen = () => {
      socket.send(id);
      this.sendSize();
    };
    socket.onmessage = (ev: MessageEvent) => {
      const data = new Uint8Array(ev.data as ArrayBuffer);
      const body = data.subarray(1);
      if (data[0] === Ended) return this.end();
      if (data[0] !== Output && data[0] !== Past) return;
      this.replaying = data[0] === Past && body.length > 0 && this.restored;
      this.term.write(body, () => {
        this.replaying = false;
        this.drawn += body.length;
        if (this.drawn < 64 * 1024) return;
        const count = new DataView(new ArrayBuffer(4));
        count.setUint32(0, this.drawn);
        this.drawn = 0;
        this.send(Drawn, new Uint8Array(count.buffer));
      });
    };
    socket.onclose = () => {
      if (this.socket === socket) this.socket = null;
      if (!this.gone && !this.tab()?.ended) this.end(true);
    };
  }

  restored = false;

  private tab() {
    return state.tabs.find((t) => t.key === this.key);
  }

  private end(lost = false) {
    if (this.gone || this.tab()?.ended) return;
    if (!lost && Date.now() - this.startedAt > 2000) {
      this.remove();
      return;
    }
    updateTab(this.key, { ended: true, command: "" });
    this.term.write(`\r\n\x1b[2m[${lost ? "Lost the connection to this terminal" : "The shell ended right after it started"}]\x1b[0m\r\n`);
  }

  get sessionId() {
    return this.id;
  }

  remove() {
    if (this.gone) return;
    this.gone = true;
    this.socket?.close();
    this.hide();
    this.term.dispose();
    live.delete(this.key);
    const i = state.tabs.findIndex((t) => t.key === this.key);
    const tabs = state.tabs.filter((t) => t.key !== this.key);
    const active = state.active === this.key ? (tabs[Math.min(i, tabs.length - 1)]?.key ?? null) : state.active;
    update({ tabs, active });
  }

  close() {
    if (this.id) void TerminalService.Close(this.id);
    this.remove();
  }
}

function add(t: LiveTerminal, tab: Partial<TerminalTab>) {
  live.set(t.key, t);
  update({
    tabs: [...state.tabs, { key: t.key, title: "", dir: "", command: "", shell: "", ended: false, id: "", agent: "", label: "", state: "", unseen: false, queued: 0, since: "", doing: null, place: tab.doing?.file ? tab.doing : null, turns: [], attached: [], selecting: false, ...tab }],
    active: t.key,
  });
}

let restoring: Promise<void> | null = null;

async function restore() {
  update({ options: await TerminalService.Options() });
  for (const info of (await TerminalService.List()) ?? []) {
    const t = new LiveTerminal(info.dir, info.id);
    t.restored = true;
    add(t, pick(info));
  }
}

function ready(): Promise<void> {
  restoring ??= restore().catch((err) => {
    restoring = null;
    toast.error(errorMessage(err));
    throw err;
  });
  return restoring;
}

/** Opens a terminal in a folder, with an agent started in it if one is named. */
export async function openTerminal(dir = "", agent = "") {
  try {
    await ready();
  } catch {
    return;
  }
  const label = state.options?.agents?.find((a) => a.id === agent)?.label ?? "";
  add(new LiveTerminal(dir, null, agent), { dir, agent, label, state: agent && "starting" });
}

/** Opens a first terminal when there is none yet. */
export async function openFirstTerminal() {
  try {
    await ready();
  } catch {
    return;
  }
  if (state.tabs.length === 0) add(new LiveTerminal("", null), {});
}

export const selectTerminal = (key: number) => update({ active: key });
export const activeTerminal = () => state.active;
export const liveTerminal = (key: number | null) => (key === null ? undefined : live.get(key));
export const closeTerminal = (key: number) => live.get(key)?.close();

/** Asks the app which folder and program each terminal is in now. */
export async function refreshTerminals() {
  const infos = (await TerminalService.List().catch(() => null)) ?? [];
  for (const t of live.values()) {
    const info = infos.find((i) => i.id === t.sessionId);
    const known = state.tabs.find((tab) => tab.key === t.key)?.doing ?? null;
    if (info) updateTab(t.key, { ...pick(info), doing: laterStep(known, info.doing, info.state) });
  }
}

const pick = ({ id, dir, command, shell, agent, label, state, unseen, queued, since, doing }: TerminalInfo) => ({ id, dir, command, shell, agent, label, state, unseen, queued, since: String(since), doing });

/** Takes in a terminal the app itself just started, and connects it right away: agents ask the terminal things when they start. */
export async function adoptTerminal(id: string) {
  await ready().catch(() => null);
  const find = () => [...live.values()].find((t) => t.sessionId === id);
  let t = find();
  if (!t) {
    const info = ((await TerminalService.List().catch(() => null)) ?? []).find((i) => i.id === id);
    t = find();
    if (!t && info) {
      const active = state.active;
      t = new LiveTerminal(info.dir, info.id, info.agent);
      add(t, pick(info));
      if (active !== null) update({ active });
    }
  }
  if (!t) return;
  t.restored = false;
  void t.connected();
}

/** Shows a terminal by the ID the app knows it by. */
export async function showTerminal(id: string) {
  await ready().catch(() => null);
  if (!state.tabs.some((t) => t.id === id)) await adoptTerminal(id);
  const tab = state.tabs.find((t) => t.id === id);
  if (tab) update({ active: tab.key });
}

/** Keeps up with what agents do while another section is open. */
export function followAgents(): () => void {
  void TerminalService.List()
    .then((open) => (open?.length ? ready() : undefined))
    .catch(() => null);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const off = Events.On("terminal:changed", () => {
    clearTimeout(timer);
    timer = setTimeout(() => void refreshTerminals(), 50);
  });
  const offStep = Events.On("terminal:step", (ev) => {
    const { id, doing } = ev.data as { id: string; doing: Step };
    const tab = state.tabs.find((t) => t.id === id);
    if (tab) updateTab(tab.key, { doing: laterStep(tab.doing, doing, tab.state) });
  });
  return () => {
    clearTimeout(timer);
    off();
    offStep();
  };
}
