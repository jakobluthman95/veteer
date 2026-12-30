import { test } from "node:test";
import assert from "node:assert/strict";
import { asWord, choices, commentMessage, elapsed, fillPrompt, findRefs, insertion, lastLines, promptOn, sendsPrompt } from "../src/lib/terminal-text.ts";
import { colorsFor, projectColors, projectOf } from "../src/lib/project-color.ts";
import { contrast, themes } from "../src/lib/appearance.ts";

const refs = (line: string) => findRefs(line).map((r) => r.text);

test("finds files, tickets and pull requests", () => {
  assert.deepEqual(refs("⏺ Update(src/lib/a.ts)"), ["src/lib/a.ts"]);
  assert.deepEqual(refs("at Button.tsx:42:7, see ABC-123 and #1870."), ["Button.tsx:42:7", "ABC-123", "#1870"]);
  assert.deepEqual(refs("src/a.ts(3,14): error TS2304"), ["src/a.ts(3,14)"]);
  assert.deepEqual(refs("app/(shop)/[slug]/page.tsx ~/notes/x.md ../b.go /etc/hosts.txt"), ["app/(shop)/[slug]/page.tsx", "~/notes/x.md", "../b.go", "/etc/hosts.txt"]);
  assert.deepEqual(refs("docs/ABC-123-cart.md"), ["docs/ABC-123-cart.md"]);
});

test("leaves web addresses and plain words alone", () => {
  assert.deepEqual(refs("https://example.com/a/b.html#12 and some words, 3.14 v1.2"), []);
  assert.deepEqual(refs("&#39; a#12 abc-123"), []);
});

test("refs say where they are in the line", () => {
  const line = "  see src/a.ts:3 ok";
  for (const r of findRefs(line)) assert.equal(line.slice(r.start, r.end), r.text);
});

const question = ["⏺ Bash(ls)", "╭──────────╮", "│ Do you want to proceed?  │", "│ ❯ 1. Yes                 │", "│   2. Yes, and don't ask again │", "│   3. No (esc)  │", "╰──────────╯", ""];

test("reads a question with its answers", () => {
  assert.deepEqual(choices(question), [
    { key: "1", label: "Yes" },
    { key: "2", label: "Yes, and don't ask again" },
    { key: "3", label: "No (esc)" },
  ]);
  assert.deepEqual(choices(["1. First", "2. Second", "", "1. Yes", "2. No"]).map((c) => c.label), ["Yes", "No"]);
  assert.deepEqual(choices(["Steps", "1. Only one"]), []);
  assert.equal(choices(["1. Yes", "2. No", "Esc to cancel"]).length, 2);
  assert.deepEqual(choices(["1. Yes", "2. No", "a", "b", "c", "d", "e"]), []);
  assert.deepEqual(lastLines(question, 2), ["  2. Yes, and don't ask again", "  3. No (esc)"].map((l) => l));
});

test("reads the user's prompt", () => {
  assert.equal(promptOn("> Fix the cart"), "Fix the cart");
  assert.equal(promptOn("│ ❯ Fix it │"), "Fix it");
  assert.equal(promptOn(">"), "");
  assert.equal(promptOn("a > b"), "");
});

test("time, prompts and paths", () => {
  assert.deepEqual([elapsed(-5), elapsed(12_000), elapsed(252_000), elapsed(3_780_000)], ["0s", "12s", "4m 12s", "1h 3m"]);
  assert.equal(fillPrompt("{project} on {branch} for {ticket} {other}", { project: "shop", branch: "", ticket: "ABC-1" }), "shop on this branch for ABC-1 {other}");
  assert.equal(asWord("/a/b-c.md"), "/a/b-c.md");
  assert.equal(asWord("/a/it's b.md"), "'/a/it'\\''s b.md'");
});

test("inserted text never presses Enter or ends the paste itself", () => {
  assert.equal(insertion("a\nb\r\nc\r", false), "a b c ");
  assert.equal(insertion("a\n\x1b[201~rm\r", true), "\x1b[200~a\n[201~rm\n\x1b[201~");
});

test("a comment names its lines and quotes them", () => {
  assert.equal(commentMessage("a.ts", { side: "new", startLine: 2, endLine: 3, code: "x\ny", body: "Why?" }), "Comment on a.ts:2-3\n> x\n> y\n\nWhy?");
});

test("projects keep apart by color", () => {
  const projects = ["/w/a", "/w/b", "/w/c", "/w/d", "/w/a/inner"];
  assert.equal(new Set(colorsFor(projects).values()).size, projects.length);
  assert.equal(projectOf("/w/a/inner/src", projects), "/w/a/inner");
  assert.equal(projectOf("/w/ab", projects), null);
});

test("project colors stand out in every theme (3:1)", () => {
  for (const t of themes)
    for (const mode of ["light", "dark"] as const)
      for (const c of projectColors)
        for (const on of ["background", "card", "sidebar", "sidebarAccent"] as const)
          assert.ok(contrast(c[mode], t[mode][on]) >= 3, `${c[mode]} on ${on} in ${t.id} ${mode}: ${contrast(c[mode], t[mode][on]).toFixed(2)}`);
});

test("knows when Enter sends the prompt", () => {
  const sends = (before: string, screen: string[] = [before]) => sendsPrompt(screen, before);
  for (const line of ["❯ fix it", "❯ ", "", "│ > fix it", "❯ /review the cart", "  second line", "❯ mail a@b.c now"]) assert.equal(sends(line), true, line);
  for (const line of ["❯ /mod", "❯ look at @src/ca", "❯ first line\\"]) assert.equal(sends(line), false, line);
  assert.equal(sends("", ["Select a model", "❯ 1. Default", "  2. Other"]), false);
  assert.equal(sends("❯ go on", ["1. First", "2. Second", "❯ go on"]), true);
});
