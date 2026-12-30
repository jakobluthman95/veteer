import assert from "node:assert/strict";
import { test } from "node:test";
import { boxBetween, keyInput, mouseInput, straightScroll } from "../src/lib/browser-input.ts";

const none = { altKey: false, ctrlKey: false, metaKey: false, shiftKey: false };
const key = (k: string, more = {}) => ({ ...none, key: k, code: "", keyCode: 0, repeat: false, location: 0, ...more });

test("letters are typed, and shortcuts aren't", () => {
  assert.equal(keyInput("down", key("å")).event.text, "å");
  assert.equal(keyInput("down", key("Enter")).event.text, "\r");
  assert.equal(keyInput("down", key("Tab")).event.type, "rawKeyDown");
  const all = keyInput("down", key("a", { metaKey: true })).event;
  assert.deepEqual([all.text, all.commands, all.modifiers], [undefined, ["selectAll"], 4]);
  assert.equal("text" in keyInput("up", key("a")).event, false);
});

test("dragging keeps the button down while moving", () => {
  const e = { ...none, button: 0, buttons: 1, detail: 0 };
  assert.equal(mouseInput("mouseMoved", e, { x: 1, y: 2 }).event.button, "left");
  assert.equal(mouseInput("mousePressed", { ...e, detail: 2 }, { x: 1, y: 2 }).event.clickCount, 2);
});

test("an area can be dragged in any direction", () => {
  assert.deepEqual(boxBetween({ x: 50, y: 10 }, { x: 20, y: 40 }), { x: 20, y: 10, width: 30, height: 30 });
});

test("a scroll goes in one direction at a time", () => {
  const scroll = (...moves: [number, number, number?][]) => {
    const straight = straightScroll();
    let now = 0;
    return moves.map(([deltaX, deltaY, wait = 16]) => {
      const by = straight({ deltaX, deltaY, timeStamp: (now += wait) });
      return [by.deltaX, by.deltaY];
    });
  };
  assert.deepEqual(scroll([2, 20], [-3, 25], [3, 4], [1, 0]), [[0, 20], [0, 25], [0, 4], [0, 0]]);
  assert.deepEqual(scroll([20, 2], [25, -3]), [[20, 0], [25, 0]]);
  assert.deepEqual(scroll([10, 10], [12, 9]), [[0, 10], [0, 9]]);
  assert.deepEqual(scroll([0, 20], [20, 1, 500]), [[0, 20], [20, 0]]);
  assert.deepEqual(scroll([0, 20], [30, 0], [30, 0]).at(-1), [30, 0]);
});
