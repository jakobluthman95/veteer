import { useSyncExternalStore } from "react";
import { appearanceCss, defaultAppearance, designs, fonts, parseAppearance, themes, type Appearance } from "@/lib/appearance";

const KEY = "dogumentor:appearance";

let current: Appearance = defaultAppearance;
const listeners = new Set<() => void>();

function read(): Appearance {
  try {
    return parseAppearance(localStorage.getItem(KEY));
  } catch {
    return defaultAppearance;
  }
}

function apply(next: Appearance) {
  current = next;
  const root = document.documentElement;
  const mark = (name: string, id: string, fallback: string) =>
    id === fallback ? root.removeAttribute(name) : root.setAttribute(name, id);
  mark("data-palette", next.theme, themes[0].id);
  mark("data-design", next.design, designs[0].id);
  mark("data-font", next.font, fonts[0].id);
  let style = document.getElementById("dgm-appearance");
  if (!style) {
    style = document.createElement("style");
    style.id = "dgm-appearance";
    document.head.append(style);
  }
  style.textContent = appearanceCss(next);
  listeners.forEach((l) => l());
}

export function startAppearance() {
  apply(read());
  window.addEventListener("storage", (e) => {
    if (e.key === KEY || e.key === null) apply(read());
  });
}

export function setAppearance(change: Partial<Appearance>) {
  const next = { ...current, ...change };
  apply(next);
  try {
    localStorage.setItem(KEY, JSON.stringify(next));
  } catch {}
}

export function useAppearance(): Appearance {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => current,
  );
}
