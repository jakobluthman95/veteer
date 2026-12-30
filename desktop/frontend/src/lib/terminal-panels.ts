import { createStore } from "@/lib/store";

/** Whether the changes show beside the terminal, and the file that is open there. */
export const changesOpen = createStore(false, "dgm.terminal.changes");
export const changedFile = createStore<string | null>(null);

/** Whether the changes move along with the agent, and the terminal (its key) where the user paused that. */
export const followOn = createStore(false, "dgm.terminal.follow");
export const followPausedIn = createStore<number | null>(null);

export const overviewOpen = createStore(false, "dgm.terminal.overview");

export const miniOpen = createStore(false, "dgm.terminal.mini");
export const miniPlace = createStore({ right: 24, bottom: 24, large: false }, "dgm.terminal.miniPlace");

/** The listed projects, which give the terminals their colors. */
export const projectList = createStore<string[]>([]);
