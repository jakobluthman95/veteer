import { test } from "node:test";
import assert from "node:assert/strict";
import { laterStep, newestEdit, stepWords, type Step } from "../src/lib/terminal-follow.ts";

const at = (s: number) => new Date(Date.UTC(2026, 0, 1, 0, 0, s)).toISOString();
const step = (s: number, more: Partial<Step> = {}): Step => ({ kind: "read", file: "/r/src/a.ts", line: 0, endLine: 0, text: "", at: at(s), ...more });

test("a step that arrives late doesn't replace a newer one", () => {
  assert.equal(laterStep(step(2), step(1), "working")?.at, at(2));
  assert.equal(laterStep(step(1), step(2), "working")?.at, at(2));
  assert.equal(laterStep(null, step(1), "working")?.at, at(1));
});

test("a step lasts until the turn is over", () => {
  assert.equal(laterStep(step(1), null, "working")?.at, at(1));
  assert.equal(laterStep(step(1), null, "waiting")?.at, at(1));
  assert.equal(laterStep(step(1), null, "ready"), null);
});

test("steps in words", () => {
  assert.deepEqual(stepWords(step(1, { line: 2, endLine: 9 })), { verb: "Reading", what: "a.ts", lines: "lines 2–9" });
  assert.deepEqual(stepWords(step(1, { kind: "edit", line: 4, endLine: 4 })), { verb: "Editing", what: "a.ts", lines: "line 4" });
  assert.deepEqual(stepWords(step(1, { kind: "run", file: "", text: "Run the tests" })), { verb: "Running:", what: "Run the tests", lines: "" });
  assert.deepEqual(stepWords(step(1, { kind: "run", file: "" })), { verb: "Running a command", what: "", lines: "" });
});

test("follows the last changed file only while it's the agent's turn", () => {
  const files = [
    { path: "gone.ts", status: "deleted" },
    { path: "b.ts", status: "modified", modified: at(20) },
    { path: "a.ts", status: "modified", modified: at(10) },
  ];
  const find = (after: number, state: string, since: number) => newestEdit(files, Date.parse(at(after)), { state, since: at(since) })?.path;
  assert.equal(find(15, "working", 5), "b.ts");
  assert.equal(find(20, "working", 5), undefined);
  assert.equal(find(15, "ready", 20), "b.ts");
  assert.equal(find(15, "ready", 12), undefined);
  assert.equal(find(15, "", 0), "b.ts");
  assert.equal(newestEdit([], 0, { state: "working", since: at(0) }), null);
});
