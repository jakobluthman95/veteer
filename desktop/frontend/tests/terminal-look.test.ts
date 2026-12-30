import assert from "node:assert/strict";
import { test } from "node:test";
import { contrast, themes, themeVars } from "../src/lib/appearance.ts";
import { agentStatus, appColors, shortPath, terminalName, terminalOptions, type Look } from "../src/lib/terminal-look.ts";

const colors = (background: string) => ({
  background, foreground: "#111111", cursor: "#222222", cursorText: "", selection: "#333333", selectionText: "",
  ansi: Array.from({ length: 16 }, (_, i) => `#0000${i.toString(16).padStart(2, "0")}`),
});
const look: Look = {
  light: colors("#ffffff"), dark: colors("#000000"), font: "Some Mono", fontWeight: 300, fontSize: 12, lineHeight: 1,
  letterSpacing: 1.004, cursor: "bar", blink: true, scrollback: 1000, optionIsMeta: true, brightBold: true,
};
const none = () => "#000000";

test("a copied look keeps its own colors, font and cursor", () => {
  const dark = terminalOptions(look, "dark", 0, none);
  assert.equal(dark.theme.background, "#000000");
  assert.equal(dark.theme.cursorAccent, "#000000");
  assert.equal(dark.theme.black, "#000000");
  assert.equal(dark.theme.brightWhite, "#00000f");
  assert.equal(dark.fontFamily, '"Some Mono", Menlo, monospace');
  assert.equal(dark.fontSize, 12);
  assert.equal(dark.letterSpacing, 0);
  assert.equal(dark.minimumContrastRatio, 1);
  assert.equal(dark.cursorStyle, "bar");
  assert.equal(terminalOptions(look, "light", 0, none).theme.background, "#ffffff");
});

test("a font size of your own wins", () => {
  assert.equal(terminalOptions(look, "dark", 16, none).fontSize, 16);
});

test("a font name can't add CSS", () => {
  assert.equal(terminalOptions({ ...look, font: 'A", serif' }, "dark", 0, none).fontFamily, '"A, serif", Menlo, monospace');
  assert.match(terminalOptions({ ...look, font: "ui-monospace" }, "dark", 0, none).fontFamily, /^ui-monospace,/);
});

test("the app's themes give readable terminal text", () => {
  for (const t of themes.slice(1)) {
    for (const vars of [themeVars(t.light), themeVars(t.dark)] as Record<string, string>[]) {
      const c = appColors((name) => vars[name]);
      assert.equal(c.ansi.length, 16);
      for (const x of [...c.ansi, c.selection]) assert.match(x, /^#[0-9a-f]{6}$/i, t.id);
      assert.ok(contrast(c.foreground, c.background) >= 4.5, t.id);
      assert.ok(contrast(c.foreground, c.selection) >= 3, `${t.id} selection`);
    }
  }
});

test("terminals are named after their program or folder", () => {
  const t = { title: "", command: "", dir: "/Users/you/code/app" };
  assert.equal(terminalName(t, "/Users/you"), "app");
  assert.equal(terminalName({ ...t, title: "old title" }, "/Users/you"), "app");
  assert.equal(terminalName({ ...t, command: "node" }, "/Users/you"), "node");
  assert.equal(terminalName({ ...t, command: "node", title: "tests" }, "/Users/you"), "tests");
  assert.equal(terminalName({ ...t, dir: "/Users/you" }, "/Users/you"), "Home");
  assert.equal(shortPath(t.dir, "/Users/you"), "~/code/app");
  assert.equal(shortPath("/Users/yours", "/Users/you"), "/Users/yours");
});

test("an agent's terminal is named after its task, without the sign for its state", () => {
  const t = { title: "✳ Fix the login form", command: "agent", dir: "/Users/you/app", agent: "x", label: "Some Agent" };
  assert.equal(terminalName(t, "/Users/you"), "Fix the login form");
  assert.equal(terminalName({ ...t, title: "◐" }, "/Users/you"), "Some Agent");
  assert.equal(terminalName({ ...t, title: "", label: "" }, "/Users/you"), "Agent");
});

test("only a question or an unseen result asks for attention", () => {
  assert.deepEqual(agentStatus({ state: "waiting", unseen: false }), { text: "Waiting for you", attention: true });
  assert.deepEqual(agentStatus({ state: "ready", unseen: true }), { text: "Done", attention: true });
  assert.deepEqual(agentStatus({ state: "ready", unseen: false }), { text: "Ready", attention: false });
  assert.equal(agentStatus({ state: "working", unseen: false }).attention, false);
  assert.equal(agentStatus({ state: "", unseen: false }).text, "");
});
