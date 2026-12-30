import assert from "node:assert/strict";
import { test } from "node:test";
import { filterTickets, groupTickets, isTicketNumber, narrow, narrowOptions, noFilter, noNarrow, parseView, people, sortTickets } from "../src/lib/ticket-list.ts";

const ticket = (key: string, status: string, category: string, summary = "", labels: string[] | null = []) => ({
  key,
  status,
  category,
  summary,
  labels,
  project: key.split("-")[0],
});
const list = [
  ticket("APP-1", "To Do", "To Do", "Fix the header", ["web"]),
  ticket("APP-2", "In Review", "In Progress", "Header colors"),
  ticket("OPS-3", "In Progress", "In Progress", "Move the server", null),
  ticket("APP-4", "In Review", "In Progress", "Footer"),
];

test("tickets in progress come before the ones to do", () => {
  assert.deepEqual(
    groupTickets(list).map((g) => [g.status, g.tickets.map((t) => t.key)]),
    [
      ["In Review", ["APP-2", "APP-4"]],
      ["In Progress", ["OPS-3"]],
      ["To Do", ["APP-1"]],
    ],
  );
});

test("filters combine, and every word has to match", () => {
  const keys = (f: Partial<typeof noFilter>) => filterTickets(list, { ...noFilter, ...f }).map((t) => t.key);
  assert.deepEqual(keys({}), ["APP-1", "APP-2", "OPS-3", "APP-4"]);
  assert.deepEqual(keys({ query: "header" }), ["APP-1", "APP-2"]);
  assert.deepEqual(keys({ query: "WEB header" }), ["APP-1"]);
  assert.deepEqual(keys({ query: "ops-3" }), ["OPS-3"]);
  assert.deepEqual(keys({ status: "In Review", project: "APP", query: "foot" }), ["APP-4"]);
});

test("tickets filter by who has them", () => {
  const board = [
    { ...list[0], assignee: "Kim", assigneeId: "k" },
    { ...list[1], assignee: "Alex", assigneeId: "a" },
    { ...list[2], assignee: "", assigneeId: "" },
    { ...list[3], assignee: "Kim", assigneeId: "k" },
  ];
  assert.deepEqual(people(board), [{ id: "a", name: "Alex", count: 1 }, { id: "k", name: "Kim", count: 2 }]);
  assert.deepEqual(filterTickets(board, { ...noFilter, person: "k" }).map((t) => t.key), ["APP-1", "APP-4"]);
  assert.deepEqual(filterTickets(board, { ...noFilter, person: "none" }).map((t) => t.key), ["OPS-3"]);
});

test("a view of a board that isn't followed gives your own tickets", () => {
  const boards = [{ id: 1, type: "scrum" }, { id: 2, type: "kanban" }];
  assert.deepEqual(parseView("backlog:1", boards), { kind: "backlog", board: 1 });
  assert.deepEqual(parseView("board:2", boards), { kind: "board", board: 2 });
  for (const v of ["mine", "board:3", "backlog:2", "x:1", ""]) assert.equal(parseView(v, boards).kind, "mine");
});

const backlog = [
  { ...list[0], type: "Bug", priority: "Low", parent: { key: "APP-9", summary: "Mobile" }, points: 3, created: "2026-03-01", assignee: "Kim", assigneeId: "k" },
  { ...list[1], type: "Sub-task", priority: "Highest", parent: { key: "APP-1", summary: "Fix" }, points: null, created: "2026-01-01", due: "2026-12-01" },
  { ...list[2], type: "Task", priority: "Medium", points: 8, created: "2026-02-01" },
  { ...list[3], type: "Task", priority: "High", points: 3, created: "2026-04-01", due: "2026-11-01" },
];

test("a backlog narrows down by any value of a kind, and by every kind", () => {
  const keys = (n: Partial<typeof noNarrow>) => narrow(backlog, { ...noNarrow, ...n }).map((t) => t.key);
  assert.deepEqual(keys({ type: ["Bug", "Task"] }), ["APP-1", "OPS-3", "APP-4"]);
  assert.deepEqual(keys({ type: ["Bug", "Task"], assignee: ["none"] }), ["OPS-3", "APP-4"]);
  assert.deepEqual(keys({ query: "mobile" }), ["APP-1"]);
  assert.deepEqual(keys({ epic: ["none"] }), ["APP-2", "OPS-3", "APP-4"]);
  assert.deepEqual(keys({ label: ["web", "none"], query: "header" }), ["APP-1", "APP-2"]);
});

test("the values to pick from have counts, and priorities go from high to low", () => {
  assert.deepEqual(narrowOptions(backlog, "priority").map((o) => o.name), ["Highest", "High", "Medium", "Low"]);
  assert.deepEqual(narrowOptions(backlog, "epic").map((o) => [o.value, o.count]), [["none", 3], ["APP-9", 1]]);
});

test("sorting keeps Jira's order between equal tickets", () => {
  const keys = (by: Parameters<typeof sortTickets>[1]) => sortTickets(backlog, by).map((t) => t.key).join(" ");
  assert.equal(keys("rank"), "APP-1 APP-2 OPS-3 APP-4");
  assert.equal(keys("points"), "OPS-3 APP-1 APP-4 APP-2");
  assert.equal(keys("priority"), "APP-2 APP-4 OPS-3 APP-1");
  assert.equal(keys("oldest"), "APP-2 OPS-3 APP-1 APP-4");
  assert.equal(keys("due"), "APP-4 APP-2 APP-1 OPS-3");
});

test("ticket numbers", () => {
  assert.deepEqual(["APP-12", " 12 ", "app-1", "12 apples", "fix"].map(isTicketNumber), [true, true, true, false, false]);
});
