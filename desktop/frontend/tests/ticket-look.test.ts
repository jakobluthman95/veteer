import assert from "node:assert/strict";
import { test } from "node:test";
import { dueLook, initials, labelColor, parsePoints, stageLook, priorityColors, priorityLevel, typeKind, whatHappens } from "../src/lib/ticket-look.ts";

test("types and priorities are told apart by name", () => {
  assert.deepEqual(["Bug", "Sub-task", "Epic", "Story", "Task", "Spike"].map(typeKind), ["bug", "subtask", "epic", "story", "task", "task"]);
  assert.deepEqual(["Highest", "High", "Medium", "Low", "Lowest", ""].map(priorityLevel), ["urgent", "high", "medium", "low", "low", "medium"]);
  assert.equal(priorityColors.medium, null);
});

test("a label keeps its color, whatever its case", () => {
  assert.equal(labelColor("Web"), labelColor("web"));
});

test("a due date says when it's close or has passed", () => {
  const now = new Date(2026, 11, 29, 15);
  assert.equal(dueLook("", false, now), null);
  assert.equal(dueLook("2026-12-29", false, now)?.text, "Due today");
  assert.equal(dueLook("2026-12-30", false, now)?.text, "Due tomorrow");
  assert.match(dueLook("2026-12-20", false, now)!.text, /^Overdue/);
  assert.equal(dueLook("2026-12-20", true, now)?.color, null);
  assert.equal(dueLook("2027-01-15", false, now)?.color, null);
});

const plan = { task: "work", tickets: 1, separate: false, agent: "Agent", starts: true, inTerminal: true, project: "shop", place: "branch", branch: "app-1", doc: false };

test("what happens names the place and what the agent does", () => {
  const [first, then] = whatHappens(plan);
  assert.match(first, /new terminal, in shop, on the new branch app-1/);
  assert.match(then, /Code review/);
  assert.match(whatHappens({ ...plan, tickets: 3, separate: true, place: "worktree" })[0], /3 new Agent terminals start, each in its own worktree of shop/);
  assert.match(whatHappens({ ...plan, task: "investigate", doc: true })[1], /as a doc/);
  assert.doesNotMatch(whatHappens({ ...plan, task: "plan" })[0], /branch/);
  assert.match(whatHappens({ ...plan, agent: "" })[0], /paste/);
});

test("the pill shows the furthest step, and Jira's pull requests when Dogumentor has none", () => {
  const pull = { number: 1, url: "u", state: "merged", draft: false, review: "", base: "staging" };
  assert.equal(stageLook({}, null), null);
  assert.equal(stageLook({}, { stage: "merged", pull })?.text, "Merged into staging");
  assert.equal(stageLook({ pulls: "open", pullCount: 2 }, { stage: "changes", pull: null })?.text, "2 PRs open");
  assert.equal(stageLook({ pulls: "open", pullCount: 1 }, { stage: "approved", pull })?.text, "PR approved");
  assert.equal(stageLook({}, { stage: "changes", pull: null })?.text, "Has changes");
});

test("story points are numbers, or nothing", () => {
  assert.deepEqual(["3", " 0,5 ", "", "0", "x", "-1", "1e3"].map(parsePoints), [3, 0.5, null, 0, undefined, undefined, undefined]);
});

test("initials", () => {
  assert.deepEqual(["Kim Berg", "Sam van der Berg", "kim", ""].map(initials), ["KB", "SB", "K", ""]);
});
