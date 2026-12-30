import { Events } from "@wailsio/runtime";
import { toast } from "sonner";
import { BrowserService, errorMessage, type PageServer, type ServerCommand } from "@/lib/api";
import { createStore } from "@/lib/store";

type ServerNews = { terminal: string; name: string; address: string; error: string };

/** The server the user waits for, or why it didn't come. */
export type StartingServer = { terminal: string; name: string; error: string };
export const startingServer = createStore<StartingServer | null>(null);

type Chosen = { dir: string; folder: string; command: string };
/** What was started last in each project, to start it again with one click. */
export const lastServers = createStore<{ project: string; chosen: Record<string, Chosen> }>({ project: "", chosen: {} }, "dgm.devServers");

export const shortAddress = (url: string) => url.replace(/^https?:\/\//, "").replace(/\/$/, "");
export const serverName = (s: Pick<PageServer, "name" | "folder">) => (s.folder ? `${s.name}/${s.folder}` : s.name);

/** The command to suggest: the one used last if it's from this copy, or the first script. */
export function suggestCommand(found: ServerCommand[], last: Pick<Chosen, "folder" | "command"> | undefined) {
  if (last) return { folder: last.folder, command: last.command };
  return { folder: found[0]?.folder ?? "", command: found[0]?.run ?? "" };
}

export async function startServer(root: string, name: string, chosen: Chosen) {
  const terminal = await BrowserService.StartServer(root, chosen.dir, chosen.folder, chosen.command);
  lastServers.set({ project: root, chosen: { ...lastServers.get().chosen, [root]: chosen } });
  startingServer.set({ terminal, name, error: "" });
}

/** Opens a server's page once it answers. When the user does something else by then, it asks. */
export function followServers(watching: () => boolean, watch: () => void, showTerminal: (id: string) => void) {
  const go = (address: string) => void BrowserService.Go(address).catch((err) => toast.error(errorMessage(err)));
  return Events.On("browser:server", (ev) => {
    const news = JSON.parse(ev.data as string) as ServerNews;
    const waited = startingServer.get()?.terminal === news.terminal;
    if (news.error) {
      if (waited) startingServer.set({ terminal: news.terminal, name: news.name, error: news.error });
      if (!waited || !watching()) {
        toast.error(`${news.name} didn't start`, { description: news.error, action: { label: "Show terminal", onClick: () => showTerminal(news.terminal) } });
      }
      return;
    }
    if (waited) startingServer.set(null);
    if (waited && watching()) return go(news.address);
    toast(`${news.name} runs at ${shortAddress(news.address)}`, {
      action: {
        label: "Open",
        onClick: () => {
          watch();
          go(news.address);
        },
      },
    });
  });
}
