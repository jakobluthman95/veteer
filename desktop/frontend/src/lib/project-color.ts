export type ProjectColor = { light: string; dark: string };

export const projectColors: ProjectColor[] = [
  { light: "#A23B72", dark: "#E58FB8" },
  { light: "#1F6F8B", dark: "#6FC3DF" },
  { light: "#7A4FBF", dark: "#B9A0F0" },
  { light: "#A84A14", dark: "#F0A06A" },
  { light: "#2E7349", dark: "#7FCF9C" },
  { light: "#7A6000", dark: "#E0C050" },
  { light: "#3F5FBF", dark: "#93ABF5" },
  { light: "#B3364B", dark: "#F08A98" },
];

/** The listed project a folder is in. */
export function projectOf(dir: string, projects: string[]): string | null {
  const inside = projects.filter((p) => dir === p || dir.startsWith(p + "/"));
  return inside.sort((a, b) => b.length - a.length)[0] ?? null;
}

/** Each listed project's color. Two projects only share one when there are more projects than colors. */
export function colorsFor(projects: string[]): Map<string, ProjectColor> {
  const out = new Map<string, ProjectColor>();
  const used = new Set<number>();
  for (const p of [...projects].sort()) {
    if (used.size === projectColors.length) used.clear();
    let i = 0;
    for (const c of p) i = (i * 31 + c.codePointAt(0)!) % 9973;
    i %= projectColors.length;
    while (used.has(i)) i = (i + 1) % projectColors.length;
    used.add(i);
    out.set(p, projectColors[i]);
  }
  return out;
}
