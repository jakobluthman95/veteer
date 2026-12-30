import { useCallback, useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { PRService } from "@/lib/api";

/** The projects and imported pull requests, by root, with a finished agent review the user hasn't opened yet. */
export function useUnreadReviews() {
  const [roots, setRoots] = useState<string[]>([]);
  const load = useCallback(() => PRService.UnreadReviews().then((r) => setRoots(r ?? [])), []);
  useEffect(() => {
    void load();
    const off = Events.On("agent-reviews:changed", () => void load());
    return () => off();
  }, [load]);
  return roots;
}
