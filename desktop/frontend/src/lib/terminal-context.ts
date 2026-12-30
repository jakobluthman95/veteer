import type { DragEvent } from "react";
import { toast } from "sonner";
import { errorMessage, TerminalService } from "@/lib/api";
import { createStore } from "@/lib/store";
import { liveTerminal, selectTerminal, type TerminalTab } from "@/lib/terminals";
import { asWord } from "@/lib/terminal-text";

/** Something from the app to give to a terminal: a doc or whiteboard as its path, or a finding as text. */
export type ContextItem = { kind: "doc" | "board"; ref: string } | { kind: "finding"; text: string };

export const draggedItem = createStore<ContextItem | null>(null);

export function dragProps(item: ContextItem) {
  return {
    draggable: true,
    onDragStart: (e: DragEvent) => {
      e.stopPropagation();
      e.dataTransfer.effectAllowed = "copy";
      e.dataTransfer.setData("text/plain", item.kind === "finding" ? item.text : item.ref);
      setTimeout(() => draggedItem.set(item));
    },
    onDragEnd: () => draggedItem.set(null),
  };
}

export function dropProps(tab: TerminalTab | undefined, given?: () => void) {
  return {
    onDragOver: (e: DragEvent) => {
      if (!tab || (!draggedItem.get() && !e.dataTransfer.types.includes("Files"))) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "copy";
    },
    onDrop: (e: DragEvent) => {
      const item = draggedItem.get();
      draggedItem.set(null);
      if (!tab || (!item && !e.dataTransfer.types.includes("Files"))) return;
      e.preventDefault();
      e.stopPropagation();
      if (!item) {
        void liveTerminal(tab.key)?.takeFiles(true);
        return;
      }
      void give(tab, item).then((how) => how === "typed" && given?.());
    },
  };
}

/** Keeps a doc or a board for the agent's next prompt. Anything else is put where the user types, for the user to press Enter. */
export async function give(tab: TerminalTab, item: ContextItem): Promise<"attached" | "typed" | null> {
  if (item.kind === "finding" && !tab.agent) {
    toast.error("No agent runs in that terminal, so it can't take a finding");
    return null;
  }
  try {
    const live = liveTerminal(tab.key);
    const text = item.kind === "finding" ? item.text : asWord(await TerminalService.ContextPath(item.kind, item.ref));
    const attached = item.kind !== "finding" && !!tab.agent;
    if (attached) live?.attach({ text, kind: item.kind, ref: item.ref });
    else await live?.insert(text + " ");
    selectTerminal(tab.key);
    liveTerminal(tab.key)?.term.focus();
    return attached ? "attached" : "typed";
  } catch (err) {
    toast.error(errorMessage(err));
    return null;
  }
}
