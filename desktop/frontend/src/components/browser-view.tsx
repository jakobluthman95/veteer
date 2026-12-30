import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from "react";
import { Browser, Clipboard } from "@wailsio/runtime";
import { toast } from "sonner";
import { ArrowRightIcon, AttentionIcon, BackIcon, BrowserIcon, DeleteIcon, PickAreaIcon, PickElementIcon, RefreshIcon, SendIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { DevServers, ServersButton } from "@/components/dev-servers";
import { PageSendDialog } from "@/components/page-send";
import { BrowserService, errorMessage, type PageElement, type PageSpot, type RepoStatus } from "@/lib/api";
import { agentUse, browserAt, browserError, connectPage, stopAgents, lastAddress, pageComments, type PageComment } from "@/lib/browser";
import { boxBetween, keyInput, mouseInput, straightScroll, wheelInput, type Box } from "@/lib/browser-input";
import { cn } from "@/lib/utils";

const run = (p: Promise<unknown>) => void p.catch((err) => toast.error(errorMessage(err)));

type Mode = "use" | "element" | "area";
type Picked = { box: Box; area: boolean; elements: PageElement[]; picture: string };

export const elementName = (e: PageElement) => e.component || `<${e.tag}>`;

export function pickedName({ area, elements }: Pick<Picked, "area" | "elements">) {
  const [first, ...more] = elements;
  if (!first) return "Area";
  if (!area) return elementName(first);
  return first.around ? `Area in ${elementName(first)}` : `Area · ${elementName(first)}${more.length ? ` and ${more.length} more` : ""}`;
}

async function copySelected(remove = false) {
  const text = await BrowserService.Selected();
  if (!text) return;
  await Clipboard.SetText(text);
  if (remove) await BrowserService.Edit("deleteBackward");
}

export function BrowserHeader() {
  const { title } = browserAt.use();
  return (
    <>
      <span className="text-sm font-medium">Browser</span>
      {title && <span className="text-muted-foreground truncate text-sm">{title}</span>}
    </>
  );
}

export function BrowserView({ repos, onAddRepo, onOpenTerminal, onPeek }: { repos: RepoStatus[]; onAddRepo: () => void; onOpenTerminal: (id: string) => void; onPeek: (id: string) => void }) {
  const at = browserAt.use();
  const error = browserError.use();
  const comments = pageComments.use();
  const [address, setAddress] = useState(at.url || lastAddress.get());
  const [mode, setMode] = useState<Mode>("use");
  const [picked, setPicked] = useState<Picked | null>(null);
  const [sending, setSending] = useState(false);
  useEffect(() => {
    if (at.url) {
      setAddress(at.url);
      lastAddress.set(at.url);
    }
    setPicked(null);
  }, [at.url]);
  const choose = (m: Mode) => {
    setMode((now) => (now === m ? "use" : m));
    setPicked(null);
  };
  const servers = { repos, onAddRepo, onOpen: (to: string) => run(BrowserService.Go(to)), onTerminal: onPeek };
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <form
        className="flex items-center gap-1 border-b px-3 py-2"
        onSubmit={(e) => {
          e.preventDefault();
          run(BrowserService.Go(address));
          document.querySelector<HTMLElement>("[data-page-keys]")?.focus();
        }}
      >
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Back" title="Back" onClick={() => run(BrowserService.Step(-1))}>
          <BackIcon />
        </Button>
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Forward" title="Forward" onClick={() => run(BrowserService.Step(1))}>
          <ArrowRightIcon />
        </Button>
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Reload" title="Reload" onClick={() => run(BrowserService.Reload())}>
          <RefreshIcon />
        </Button>
        <Input aria-label="Address" className="mx-1 h-8" placeholder="Address or port, such as localhost:3000" value={address} spellCheck={false} onChange={(e) => setAddress(e.target.value)} onFocus={(e) => e.target.select()} />
        <Button type="button" size="sm" variant={mode === "element" ? "default" : "outline"} aria-pressed={mode === "element"} onClick={() => choose("element")}>
          <PickElementIcon />
          Pick element
        </Button>
        <Button type="button" size="sm" variant={mode === "area" ? "default" : "outline"} aria-pressed={mode === "area"} onClick={() => choose("area")}>
          <PickAreaIcon />
          Select area
        </Button>
        {at.url && <ServersButton {...servers} />}
      </form>
      {error && (
        <p role="alert" className="flex items-start gap-2 border-b px-4 py-2 text-sm">
          <AttentionIcon className="text-warning mt-0.5 size-4 shrink-0" />
          {error}
        </p>
      )}
      <AgentBar />
      <div className="flex min-h-0 flex-1">
        <Screen
          mode={mode}
          picked={picked}
          onPick={(p) => {
            setPicked(p);
            setMode("use");
          }}
          onDone={() => {
            setPicked(null);
            setMode("use");
          }}
          start={<DevServers {...servers} />}
        />
        {comments.length > 0 && <Comments comments={comments} onSend={() => setSending(true)} />}
      </div>
      {sending && (
        <PageSendDialog comments={comments.filter((c) => !c.sentTo)} repos={repos} onAddRepo={onAddRepo} onClose={() => setSending(false)} onOpenTerminal={onOpenTerminal} onPeek={onPeek} />
      )}
    </div>
  );
}

function AgentBar() {
  const { agent, stopped } = agentUse.use();
  if (!agent && !stopped) return null;
  return (
    <div role="status" className="bg-muted/50 flex items-center gap-2 border-b px-4 py-1.5 text-sm">
      {!stopped && <span aria-hidden="true" className="bg-primary size-2 shrink-0 animate-pulse rounded-full motion-reduce:animate-none" />}
      <span className="min-w-0 flex-1 truncate">{stopped ? "Agents can't use the browser" : `${agent} is using the browser`}</span>
      <Button size="sm" variant="outline" onClick={() => stopAgents(!stopped)}>
        {stopped ? "Let agents use it" : "Stop"}
      </Button>
    </div>
  );
}

function Screen({ mode, picked, onPick, onDone, start }: { mode: Mode; picked: Picked | null; onPick: (p: Picked) => void; onDone: () => void; start: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const keys = useRef<HTMLTextAreaElement>(null);
  const link = useRef<ReturnType<typeof connectPage> | null>(null);
  const [over, setOver] = useState<PageElement | null>(null);
  const [drag, setDrag] = useState<{ from: { x: number; y: number }; box: Box } | null>(null);
  const [menu, setMenu] = useState<{ x: number; y: number; spot: PageSpot } | null>(null);
  const looking = useRef(false);
  const [agentAt, setAgentAt] = useState<{ x: number; y: number; id: number } | null>(null);
  const { url } = browserAt.use();

  useEffect(() => {
    const el = box.current;
    if (!el || !canvas.current) return;
    const connected = connectPage(canvas.current, (text) => toast(text), ({ x, y }) => setAgentAt({ x, y, id: Date.now() }));
    link.current = connected;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const fit = new ResizeObserver(() => {
      clearTimeout(timer);
      timer = setTimeout(() => connected.resize(el.clientWidth, el.clientHeight), 80);
    });
    fit.observe(el);
    const straight = straightScroll();
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      const { altKey, ctrlKey, metaKey, shiftKey, deltaMode } = e;
      const by = straight(e);
      if (by.deltaX || by.deltaY) connected.input(wheelInput({ altKey, ctrlKey, metaKey, shiftKey, deltaMode, ...by }, point(e)));
    };
    el.addEventListener("wheel", wheel, { passive: false });
    return () => {
      clearTimeout(timer);
      fit.disconnect();
      el.removeEventListener("wheel", wheel);
      connected.close();
      link.current = null;
    };
  }, []);

  useEffect(() => {
    setOver(null);
    setDrag(null);
  }, [mode]);

  const point = (e: { clientX: number; clientY: number }) => {
    const r = box.current!.getBoundingClientRect();
    return { x: Math.round(e.clientX - r.x), y: Math.round(e.clientY - r.y) };
  };

  const pick = useCallback(
    async (box: Box, elements: PageElement[], area = false) => {
      try {
        onPick({ box, area, elements, picture: await BrowserService.Picture(box) });
      } catch (err) {
        toast.error(errorMessage(err));
      }
    },
    [onPick],
  );

  const down = (e: PointerEvent) => {
    e.preventDefault();
    keys.current?.focus();
    getSelection()?.removeAllRanges();
    if (picked) return onDone();
    if (isRight(e)) {
      const to = point(e);
      if (mode === "use") run(BrowserService.RightClick(to.x, to.y).then((spot) => spot && !spot.own && setMenu({ ...to, spot })));
      return;
    }
    e.currentTarget.setPointerCapture(e.pointerId);
    if (mode === "area") setDrag({ from: point(e), box: { ...point(e), width: 0, height: 0 } });
    else if (mode === "use") link.current?.input(mouseInput("mousePressed", { ...mods(e), detail: clicks(e) }, point(e)));
  };
  const move = (e: PointerEvent) => {
    const to = point(e);
    if (mode === "use") link.current?.input(mouseInput("mouseMoved", { ...mods(e), detail: 0 }, to));
    else if (mode === "area") setDrag((d) => d && { from: d.from, box: boxBetween(d.from, to) });
    else if (!looking.current) {
      looking.current = true;
      void BrowserService.ElementAt(to.x, to.y)
        .then(setOver)
        .catch(() => null)
        .finally(() => (looking.current = false));
    }
  };
  const up = (e: PointerEvent) => {
    if (isRight(e)) return;
    if (mode === "use") return link.current?.input(mouseInput("mouseReleased", { ...mods(e), detail: last.current.count }, point(e)));
    if (mode === "element") {
      const to = point(e);
      run(BrowserService.ElementAt(to.x, to.y).then((el) => el && pick(el, [el])));
    } else if (drag) {
      const area = drag.box;
      setDrag(null);
      if (area.width > 4 && area.height > 4) run(BrowserService.ElementsIn(area).then((list) => pick(area, list ?? [], true)));
    }
  };

  const last = useRef({ at: 0, x: 0, y: 0, count: 1 });
  const clicks = (e: PointerEvent) => {
    const l = last.current;
    const near = e.timeStamp - l.at < 500 && Math.abs(e.clientX - l.x) < 5 && Math.abs(e.clientY - l.y) < 5;
    last.current = { at: e.timeStamp, x: e.clientX, y: e.clientY, count: near ? l.count + 1 : 1 };
    return last.current.count;
  };

  const key = (type: "down" | "up") => (e: KeyboardEvent) => {
    // Ctrl+A marks everything too; on a Mac the page would do nothing with it.
    if (type === "down" && (e.metaKey || e.ctrlKey) && e.key === "a") {
      e.preventDefault();
      return run(BrowserService.Edit("selectAll"));
    }
    if (mode !== "use" && e.key === "Escape") return onDone();
    if (type === "down" && e.metaKey && (e.key === "c" || e.key === "x")) {
      e.preventDefault();
      return run(copySelected(e.key === "x"));
    }
    // The app's own shortcuts, copying, pasting and composed letters aren't for the page's key events.
    if (e.nativeEvent.isComposing || e.key === "Dead" || (e.metaKey && !["a", "z", "Z", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Backspace"].includes(e.key))) return;
    e.preventDefault();
    link.current?.input(keyInput(type, e));
  };
  const insert = (text: string) => {
    if (text) link.current?.input({ method: "Input.insertText", event: { text } });
  };

  const outline = picked?.box ?? drag?.box ?? (mode === "element" ? over : null);
  return (
    <div ref={box} className="relative min-w-0 flex-1 overflow-hidden bg-white select-none">
      <canvas ref={canvas} aria-hidden="true" className="absolute inset-0 size-full" />
      <textarea
        ref={keys}
        data-page-keys
        aria-label="Web page. What you type goes to the page"
        className="absolute size-px resize-none opacity-0"
        onKeyDown={key("down")}
        onKeyUp={key("up")}
        onCompositionEnd={(e) => {
          insert(e.data);
          e.currentTarget.value = "";
        }}
        onPaste={(e) => {
          e.preventDefault();
          insert(e.clipboardData.getData("text/plain"));
        }}
      />
      <div
        className={cn("absolute inset-0 touch-none", mode !== "use" && "cursor-crosshair")}
        onPointerDown={down}
        onPointerMove={move}
        onPointerUp={up}
        onPointerLeave={() => setOver(null)}
        onContextMenu={(e) => e.preventDefault()}
      />
      {agentAt && (
        <span
          key={agentAt.id}
          aria-hidden="true"
          className="border-primary bg-primary/30 animate-out fade-out zoom-out-50 fill-mode-forwards pointer-events-none absolute size-8 -translate-1/2 rounded-full border-2 duration-1000"
          style={{ left: agentAt.x, top: agentAt.y }}
          onAnimationEnd={() => setAgentAt(null)}
        />
      )}
      {outline && (
        <div aria-hidden="true" className="border-primary bg-primary/15 pointer-events-none absolute border-2" style={{ left: outline.x, top: outline.y, width: outline.width, height: outline.height }}>
          {mode === "element" && over && (
            <span className="bg-primary text-primary-foreground absolute top-full left-0 mt-1 rounded px-1.5 py-0.5 font-mono text-xs whitespace-nowrap">
              {elementName(over)} {Math.round(over.width)}×{Math.round(over.height)}
            </span>
          )}
        </div>
      )}
      {menu && (
        <PageMenu
          {...menu}
          onClose={() => {
            setMenu(null);
            keys.current?.focus();
          }}
          onPaste={() => run(Clipboard.Text().then(insert))}
          onComment={() => run(BrowserService.ElementAt(menu.x, menu.y).then((el) => el && pick(el, [el])))}
          url={url}
        />
      )}
      {picked && <CommentBox key={picked.picture.length} picked={picked} room={box.current} onDone={onDone} url={url} />}
      {!url && (
        <div className="bg-background absolute inset-0 overflow-y-auto select-text">
          <div className="mx-auto grid min-h-full w-full max-w-md grid-cols-[minmax(0,1fr)] content-center gap-6 px-4 py-8">
            <p className="text-muted-foreground flex items-center gap-2 text-sm">
              <BrowserIcon className="size-5 shrink-0" />
              Type an address or a port above, or pick a server.
            </p>
            {start}
          </div>
        </div>
      )}
    </div>
  );
}

/** On a Mac, Ctrl and a click is a right-click too. */
const isRight = (e: PointerEvent) => e.button === 2 || (e.button === 0 && e.ctrlKey && navigator.platform.startsWith("Mac"));

function PageMenu({ x, y, spot, url, onClose, onPaste, onComment }: { x: number; y: number; spot: PageSpot; url: string; onClose: () => void; onPaste: () => void; onComment: () => void }) {
  const copy = (text: string) => run(Clipboard.SetText(text));
  return (
    <DropdownMenu open onOpenChange={(o) => !o && onClose()}>
      <DropdownMenuTrigger asChild>
        <span aria-hidden="true" className="pointer-events-none absolute size-0" style={{ left: x, top: y }} />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" sideOffset={0} aria-label="Page" onCloseAutoFocus={(e) => e.preventDefault()}>
        {spot.link && (
          <>
            <DropdownMenuItem onSelect={() => run(BrowserService.Go(spot.link))}>Open link</DropdownMenuItem>
            <DropdownMenuItem onSelect={() => copy(spot.link)}>Copy link</DropdownMenuItem>
          </>
        )}
        {spot.image && <DropdownMenuItem onSelect={() => copy(spot.image)}>Copy image address</DropdownMenuItem>}
        {(spot.link || spot.image) && <DropdownMenuSeparator />}
        {spot.selected && spot.editable && <DropdownMenuItem onSelect={() => run(copySelected(true))}>Cut</DropdownMenuItem>}
        {spot.selected && <DropdownMenuItem onSelect={() => copy(spot.selected)}>Copy</DropdownMenuItem>}
        {spot.editable && <DropdownMenuItem onSelect={onPaste}>Paste</DropdownMenuItem>}
        <DropdownMenuItem onSelect={() => run(BrowserService.Edit("selectAll"))}>Select all</DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={onComment}>Comment on this element</DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => run(BrowserService.Step(-1))}>Back</DropdownMenuItem>
        <DropdownMenuItem onSelect={() => run(BrowserService.Step(1))}>Forward</DropdownMenuItem>
        <DropdownMenuItem onSelect={() => run(BrowserService.Reload())}>Reload</DropdownMenuItem>
        {url && <DropdownMenuItem onSelect={() => run(Browser.OpenURL(url))}>Open in your usual browser</DropdownMenuItem>}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

const mods = (e: PointerEvent) => ({ altKey: e.altKey, ctrlKey: e.ctrlKey, metaKey: e.metaKey, shiftKey: e.shiftKey, button: Math.max(0, e.button), buttons: e.buttons });

function CommentBox({ picked, room, url, onDone }: { picked: Picked; room: HTMLElement | null; url: string; onDone: () => void }) {
  const [text, setText] = useState("");
  const width = 320;
  const height = 170;
  const left = Math.max(8, Math.min(picked.box.x, (room?.clientWidth ?? 0) - width - 8));
  const below = picked.box.y + picked.box.height + 8;
  const top = below + height < (room?.clientHeight ?? 0) ? below : Math.max(8, picked.box.y - height - 8);
  const add = () => {
    if (!text.trim()) return;
    pageComments.set([...pageComments.get(), { id: crypto.randomUUID(), url, ...picked, text: text.trim(), view: { width: room?.clientWidth ?? 0, height: room?.clientHeight ?? 0 } }]);
    onDone();
  };
  const first = picked.elements[0];
  return (
    <div role="dialog" aria-label="Comment" className="bg-popover text-popover-foreground absolute z-10 grid gap-2 rounded-lg border p-3 shadow-lg" style={{ left, top, width }}>
      <p className="truncate font-mono text-xs" title={first?.selector}>
        {pickedName(picked)}
        {first?.file && <span className="text-muted-foreground"> {first.file.split("/").slice(-2).join("/")}</span>}
      </p>
      <Textarea
        autoFocus
        aria-label="Comment"
        placeholder="What should change here?"
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape") onDone();
          if (e.key === "Enter" && e.metaKey) add();
        }}
      />
      <div className="flex justify-end gap-2">
        <Button size="sm" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button size="sm" disabled={!text.trim()} onClick={add}>
          Add comment
        </Button>
      </div>
    </div>
  );
}

function Comments({ comments, onSend }: { comments: PageComment[]; onSend: () => void }) {
  const open = comments.filter((c) => !c.sentTo);
  const sent = comments.filter((c) => c.sentTo);
  return (
    <aside aria-label="Comments" className="flex w-72 shrink-0 flex-col border-l">
      <div className="min-h-0 flex-1 overflow-y-auto p-3">
        {open.length > 0 && (
          <>
            <h2 className="mb-2 text-sm font-semibold">Comments {open.length}</h2>
            <CommentList comments={open} />
          </>
        )}
        {sent.length > 0 && (
          <>
            <div className={cn("mb-2 flex items-center justify-between", open.length > 0 && "mt-5")}>
              <h2 className="text-sm font-semibold">Sent {sent.length}</h2>
              <Button size="sm" variant="ghost" onClick={() => pageComments.set(open)}>
                Clear
              </Button>
            </div>
            <CommentList comments={sent} />
          </>
        )}
      </div>
      {open.length > 0 && (
        <div className="border-t p-3">
          <Button size="sm" className="w-full" onClick={onSend}>
            <SendIcon />
            Send to an agent
          </Button>
        </div>
      )}
    </aside>
  );
}

function CommentList({ comments }: { comments: PageComment[] }) {
  return (
    <ul className="grid grid-cols-1 gap-3">
      {comments.map((c) => (
        <li key={c.id} className="grid grid-cols-1 gap-1.5 rounded-lg border p-2 text-sm">
          <img src={c.picture} alt="" className="max-h-32 max-w-full justify-self-start rounded border" />
          <p className="break-words whitespace-pre-wrap">{c.text}</p>
          {c.sentTo && <p className="text-muted-foreground text-xs">Sent to {c.sentTo}</p>}
          <div className="flex items-center gap-1">
            <span className="text-muted-foreground min-w-0 flex-1 truncate font-mono text-xs" title={c.elements[0]?.selector}>
              {pickedName(c)} · {c.url.replace(/^https?:\/\//, "")}
            </span>
            <Button size="icon-sm" variant="ghost" aria-label="Delete the comment" title="Delete" onClick={() => pageComments.set(pageComments.get().filter((x) => x.id !== c.id))}>
              <DeleteIcon />
            </Button>
          </div>
        </li>
      ))}
    </ul>
  );
}
