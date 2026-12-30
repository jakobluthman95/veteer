import { useEffect, useState, type CSSProperties } from "react";
import { colorsFor, projectOf } from "@/lib/project-color";
import { projectList } from "@/lib/terminal-panels";

/** A listed project's name and its color, as the CSS that `project-tint` reads. */
export function useProjectTint(dir: string): { name: string; style: CSSProperties } | null {
  const projects = projectList.use();
  const root = projectOf(dir, projects);
  const color = root && colorsFor(projects).get(root);
  if (!root || !color) return null;
  return { name: root.split("/").pop()!, style: { "--project-light": color.light, "--project-dark": color.dark } as CSSProperties };
}

export function useNow(every = 1000) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => !document.hidden && setNow(Date.now()), every);
    return () => clearInterval(t);
  }, [every]);
  return now;
}
