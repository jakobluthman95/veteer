import { useSyncExternalStore } from "react";

/** A value shared between components. With a name, it's kept for the next start. */
export function createStore<T>(initial: T, name = "") {
  let value = initial;
  if (name) {
    try {
      const saved = localStorage.getItem(name);
      if (saved !== null) value = JSON.parse(saved) as T;
    } catch {
      value = initial;
    }
  }
  const listeners = new Set<() => void>();
  const get = () => value;
  const subscribe = (l: () => void) => {
    listeners.add(l);
    return () => listeners.delete(l);
  };
  return {
    get,
    set(next: T) {
      if (Object.is(next, value)) return;
      value = next;
      if (name) {
        try {
          localStorage.setItem(name, JSON.stringify(next));
        } catch {
          /* it's only not remembered */
        }
      }
      listeners.forEach((l) => l());
    },
    use: () => useSyncExternalStore(subscribe, get),
  };
}
