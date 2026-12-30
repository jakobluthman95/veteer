import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { appearanceCss, defaultAppearance, designs, fonts, parseAppearance, themes } from "../src/lib/appearance.ts";

const read = (file: string) => readFileSync(new URL("../src/" + file, import.meta.url), "utf8");

test("nothing saved, or something unreadable, gives the original look", () => {
  for (const raw of [null, "", "{", "null", "[]", "3", '{"theme":7}']) assert.deepEqual(parseAppearance(raw), defaultAppearance);
});

test("known choices are kept and unknown ones fall back one by one", () => {
  assert.deepEqual(parseAppearance('{"theme":"fjord","design":"gone","font":"plex"}'), { theme: "fjord", design: "classic", font: "plex" });
});

test("the original look adds no styles", () => {
  assert.equal(appearanceCss(defaultAppearance), "");
});

test("a theme sets every color index.css sets, in light and dark", () => {
  const css = read("index.css");
  const root = css.slice(css.indexOf(":root {"), css.indexOf("}", css.indexOf(":root {")));
  const names = [...root.matchAll(/--([\w-]+):/g)].map((m) => m[1]).filter((n) => n !== "radius" && !n.startsWith("app-font"));
  for (const t of themes.slice(1)) {
    const [light, dark] = appearanceCss({ ...defaultAppearance, theme: t.id }).split("\n");
    for (const n of names) assert.ok(light.includes(`--${n}: #`) && dark.includes(`--${n}: #`), `${n} missing in ${t.id}`);
  }
});

test("every design but the first has styles, and every bundled font is imported", () => {
  const css = read("designs.css");
  for (const d of designs.slice(1)) assert.ok(css.includes(`:root[data-design="${d.id}"] {`), d.id);
  const imports = read("fonts.css") + read("index.css");
  for (const f of fonts) {
    for (const stack of [f.heading, f.sans, f.mono]) {
      const name = stack.match(/^"([^"]+)"/)?.[1];
      if (!name || name === "New York") continue;
      const slug = name.replace(/ Variable$/, "").toLowerCase().replaceAll(" ", "-");
      assert.ok(imports.includes("/" + slug), name);
    }
  }
});

test("ids are unique", () => {
  for (const list of [themes, designs, fonts]) assert.equal(new Set(list.map((x) => x.id)).size, list.length);
});
