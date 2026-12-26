import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { contrast as ratio, mix, themes, themeVars } from "../src/lib/appearance.ts";

const css = readFileSync(new URL("../src/index.css", import.meta.url), "utf8");

function block(selector: string): Record<string, string> {
  const start = css.indexOf(selector + " {");
  const body = css.slice(start, css.indexOf("}", start));
  const out: Record<string, string> = {};
  for (const m of body.matchAll(/--([\w-]+):\s*(#[0-9a-fA-F]{6})\s*;/g)) out[m[1]] = m[2];
  return out;
}

const text: [string, string][] = [
  ["foreground", "background"],
  ["foreground", "card"],
  ["muted-foreground", "background"],
  ["muted-foreground", "card"],
  ["primary-foreground", "primary"],
  ["link", "background"],
  ["link", "card"],
  ["sidebar-foreground", "sidebar"],
  ["muted-foreground", "sidebar"],
  ["success", "background"],
  ["danger", "background"],
  ["diff-add", "background"],
  ["diff-remove", "background"],
];

const marks: [string, string][] = [
  ["warning", "background"],
  ["info", "background"],
  ["highlight", "background"],
  ["destructive", "background"],
  ["ring", "background"],
];

const surfaces = ["background", "card", "muted", "accent", "sidebar", "sidebar-accent"];
const everywhere = ["foreground", "muted-foreground", "link", "success", "warning", "danger"];
const code = ["comment", "string", "keyword", "number", "type", "function", "attribute"].map((c) => "code-" + c);

const looks: [string, Record<string, string>][] = [
  [":root", block(":root")],
  [".dark", block(".dark")],
];
for (const t of themes.slice(1)) {
  looks.push([`${t.id} light`, themeVars(t.light)], [`${t.id} dark`, themeVars(t.dark)]);
}

for (const [theme, t] of looks) {
  test(`${theme}: text meets WCAG AA (4.5:1)`, () => {
    for (const [fg, bg] of text) {
      assert.ok(t[fg] && t[bg], `${fg} or ${bg} missing in ${theme}`);
      const r = ratio(t[fg], t[bg]);
      assert.ok(r >= 4.5, `${fg} on ${bg} is ${r.toFixed(2)}:1 in ${theme}`);
    }
  });
  test(`${theme}: icons, dots and focus rings meet 3:1`, () => {
    for (const [fg, bg] of marks) {
      const r = ratio(t[fg], t[bg]);
      assert.ok(r >= 3, `${fg} on ${bg} is ${r.toFixed(2)}:1 in ${theme}`);
    }
  });
  test(`${theme}: text reads on every surface`, () => {
    for (const fg of everywhere) {
      for (const bg of surfaces) {
        const r = ratio(t[fg], t[bg]);
        assert.ok(r >= 4.5, `${fg} on ${bg} is ${r.toFixed(2)}:1 in ${theme}`);
      }
    }
  });
  test(`${theme}: text reads on highlights and solid colors`, () => {
    for (const marker of theme === ":root" || theme === ".dark" ? [t.marker, "#E8B400"] : [t.marker]) {
      for (const bg of ["background", "card", "sidebar"]) {
        const r = ratio(t.foreground, mix(marker, t[bg], 0.38));
        assert.ok(r >= 4.5, `foreground on highlighted ${bg} is ${r.toFixed(2)}:1 in ${theme}`);
      }
    }
    assert.ok(ratio(t.background, t.destructive) >= 4.5, `background on destructive in ${theme}`);
  });
}

for (const t of themes.slice(1)) {
  for (const [mode, v] of [["light", themeVars(t.light)], ["dark", themeVars(t.dark)]] as const) {
    test(`${t.id} ${mode}: code reads in documents and changed lines`, () => {
      for (const fg of code) {
        for (const bg of ["background", "card", "diff-add-bg", "diff-remove-bg"]) {
          const r = ratio(v[fg], v[bg]);
          assert.ok(r >= 4.5, `${fg} on ${bg} is ${r.toFixed(2)}:1 in ${t.id} ${mode}`);
        }
      }
    });
  }
}

test("the original theme's colors match index.css", () => {
  for (const [selector, p] of [[":root", themes[0].light], [".dark", themes[0].dark]] as const) {
    const t = block(selector);
    assert.deepEqual(
      [t.background, t.foreground, t.card, t.primary, t["muted-foreground"], t.sidebar, t["sidebar-accent"], t.success, t.warning, t.danger, t.highlight],
      [p.background, p.foreground, p.card, p.primary, p.mutedText, p.sidebar, p.sidebarAccent, p.success, p.warning, p.danger, p.highlight],
    );
  }
});
