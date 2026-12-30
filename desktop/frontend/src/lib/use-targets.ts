import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { ReviewService, type Target } from "@/lib/api";

/** Where a review can go, kept up to date with the agents in the app's terminals. */
export function useTargets(root: string): Target[] {
  const [targets, setTargets] = useState<Target[]>([]);
  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const load = () =>
      void ReviewService.Targets()
        .then((t) => live && setTargets(t ?? []))
        .catch(() => null);
    load();
    const off = Events.On("terminal:changed", () => {
      clearTimeout(timer);
      timer = setTimeout(load, 500);
    });
    return () => {
      live = false;
      clearTimeout(timer);
      off();
    };
  }, [root]);
  return targets;
}
