import { createStore } from "@/lib/store";

/** Whether the changes show beside the terminal, and the file that is open there. */
export const changesOpen = createStore(false, "vtr.terminal.changes");
export const changedFile = createStore<string | null>(null);

/** Whether the changes move along with the agent, and the terminal (its key) where the user paused that. */
export const followOn = createStore(false, "vtr.terminal.follow");
export const followPausedIn = createStore<number | null>(null);

export const overviewOpen = createStore(false, "vtr.terminal.overview");

export const miniOpen = createStore(false, "vtr.terminal.mini");
export const miniPlace = createStore({ right: 24, bottom: 24, large: false }, "vtr.terminal.miniPlace");

/** The listed projects, which give the terminals their colors. */
export const projectList = createStore<string[]>([]);
