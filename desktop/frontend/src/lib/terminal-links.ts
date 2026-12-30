import type { TerminalLink } from "@/lib/api";
import { createStore } from "@/lib/store";

type At = { x: number; y: number };

export const hoveredLink = createStore<{ link: TerminalLink; at: At } | null>(null);

let open: ((link: TerminalLink, at: At, inEditor: boolean, tab: number) => void) | null = null;

export function hoverLink(link: TerminalLink | null, e?: MouseEvent) {
  hoveredLink.set(link && e ? { link, at: { x: e.clientX, y: e.clientY } } : null);
}

export function openLink(link: TerminalLink, e: MouseEvent, tab: number) {
  hoveredLink.set(null);
  open?.(link, { x: e.clientX, y: e.clientY }, e.shiftKey, tab);
}

export function onOpenLink(fn: typeof open) {
  open = fn;
  return () => {
    if (open === fn) open = null;
  };
}
