import { registerCustomTheme } from "@pierre/diffs";

const colors = {
  "editor.background": "var(--background)",
  "editor.foreground": "var(--foreground)",
  "editorLineNumber.foreground": "var(--muted-foreground)",
  "editorLineNumber.activeForeground": "var(--foreground)",
  "editor.selectionBackground": "color-mix(in srgb, var(--link) 25%, transparent)",
};

const tokenColors = [
  { scope: ["comment", "punctuation.definition.comment"], settings: { foreground: "var(--code-comment)", fontStyle: "italic" } },
  { scope: ["string", "string.quoted", "string.template"], settings: { foreground: "var(--code-string)" } },
  { scope: ["keyword", "storage", "storage.type", "keyword.control", "keyword.operator.new"], settings: { foreground: "var(--code-keyword)" } },
  { scope: ["constant.numeric", "constant.language"], settings: { foreground: "var(--code-number)" } },
  { scope: ["entity.name.type", "support.type", "entity.name.tag", "support.class"], settings: { foreground: "var(--code-type)" } },
  { scope: ["entity.name.function", "support.function"], settings: { foreground: "var(--code-function)" } },
  { scope: ["entity.other.attribute-name"], settings: { foreground: "var(--code-attribute)" } },
];

const dark = { name: "dgm-dark", type: "dark", colors, tokenColors };
const light = { name: "dgm-light", type: "light", colors, tokenColors };

registerCustomTheme("dgm-dark", async () => dark as never);
registerCustomTheme("dgm-light", async () => light as never);

export const diffThemes = { dark: "dgm-dark", light: "dgm-light" } as const;

export function diffThemeType(resolved: string | undefined): "dark" | "light" {
  return resolved === "light" ? "light" : "dark";
}
