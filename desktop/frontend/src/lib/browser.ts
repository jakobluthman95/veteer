import { Events } from "@wailsio/runtime";
import { toast } from "sonner";
import { BrowserService, errorMessage, type AgentUse, type PageElement } from "@/lib/api";
import type { Box, Input } from "@/lib/browser-input";
import { createStore } from "@/lib/store";

export type PageComment = { id: string; url: string; box: Box; area: boolean; elements: PageElement[]; picture: string; text: string; view: { width: number; height: number }; sentTo?: string };

export const browserAt = createStore<{ url: string; title: string }>({ url: "", title: "" });
export const browserError = createStore("");
export const pageComments = createStore<PageComment[]>([]);
export const lastAddress = createStore("", "dgm.browserAddress");
/** Who got the last comments, and the project each site's comments went to. */
export const pageAgent = createStore("", "dgm.pageAgent");
export const pageRoots = createStore<Record<string, string>>({}, "dgm.pageRoots");

export const agentUse = createStore<AgentUse>({ agent: "", stopped: false, asking: "", site: "" });

const fail = (err: unknown) => toast.error(errorMessage(err));
export const stopAgents = (stop: boolean) => void BrowserService.StopAgents(stop).catch(fail);

/** Keeps up with agents in the browser: says when one starts, and asks about sites. */
export function followBrowserAgents(watching: () => boolean, watch: () => void) {
  const show = (now: AgentUse) => {
    const before = agentUse.get();
    agentUse.set(now);
    if (now.agent && now.agent !== before.agent && !watching()) {
      toast(`${now.agent} is using the browser`, { id: "browser-agent", action: { label: "Watch", onClick: watch } });
    }
    if (now.site && now.site !== before.site) {
      const answer = (allow: boolean) => () => void BrowserService.AnswerSite(now.site, allow).catch(fail);
      toast(`${now.asking} wants to open ${now.site}`, {
        id: "browser-site",
        description: "Allowing it lets agents use that site in Dogumentor's browser, with your sign-ins there, until you quit the app.",
        duration: Infinity,
        onDismiss: answer(false),
        action: { label: "Allow", onClick: answer(true) },
        cancel: { label: "Don't allow", onClick: answer(false) },
      });
    } else if (!now.site && before.site) toast.dismiss("browser-site");
  };
  void BrowserService.Agents().then(show).catch(() => null);
  return Events.On("browser:agent", (ev) => show(JSON.parse(ev.data as string) as AgentUse));
}

export const siteOf = (url: string) => {
  try {
    return new URL(url).host;
  } catch {
    return "";
  }
};

/** Connects a canvas to the page: pictures come in, and input goes out. */
export function connectPage(canvas: HTMLCanvasElement, onDialog: (text: string) => void, onAgent: (at: { x: number; y: number }) => void = () => {}) {
  let ws: WebSocket | null = null;
  let ended = false;
  let size = { width: 0, height: 0 };
  const paint = canvas.getContext("2d", { alpha: false });
  let latest: Blob | null = null;
  let drawing = false;
  const say = (v: unknown) => {
    if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(v));
  };
  const draw = async () => {
    drawing = true;
    while (latest && !ended) {
      const blob = latest;
      latest = null;
      try {
        const picture = await createImageBitmap(blob);
        if (canvas.width !== picture.width || canvas.height !== picture.height) {
          canvas.width = picture.width;
          canvas.height = picture.height;
        }
        paint?.drawImage(picture, 0, 0);
        picture.close();
        canvas.dataset.pictures = String(Number(canvas.dataset.pictures ?? 0) + 1);
      } finally {
        say({ type: "shown" });
      }
    }
    drawing = false;
  };
  const resize = (width: number, height: number) => {
    size = { width: Math.round(width), height: Math.round(height) };
    say({ type: "size", ...size, scale: window.devicePixelRatio });
  };
  void (async () => {
    try {
      const view = await BrowserService.Start(window.devicePixelRatio);
      if (ended || !view) return;
      ws = new WebSocket(view.socket);
      ws.binaryType = "blob";
      ws.onopen = () => {
        browserError.set("");
        if (size.width) resize(size.width, size.height);
      };
      ws.onmessage = (e) => {
        if (e.data instanceof Blob) {
          latest = e.data;
          if (!drawing) void draw();
          return;
        }
        const m = JSON.parse(e.data as string) as { type: string; url: string; title: string; text: string; x: number; y: number };
        if (m.type === "at") browserAt.set(m.url === "about:blank" ? { url: "", title: "" } : { url: m.url, title: m.title });
        if (m.type === "dialog") onDialog(m.text);
        if (m.type === "agent") onAgent(m);
      };
      ws.onclose = () => !ended && browserError.set("The connection to the browser ended.");
    } catch (err) {
      browserError.set(errorMessage(err));
    }
  })();
  return {
    resize,
    input: (i: Input) => say({ type: "input", ...i }),
    close() {
      ended = true;
      ws?.close();
    },
  };
}
