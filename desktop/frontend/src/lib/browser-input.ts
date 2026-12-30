/** Mouse and key events, as DevTools wants them. */
export type Input = { method: "Input.dispatchMouseEvent" | "Input.dispatchKeyEvent" | "Input.insertText"; event: Record<string, unknown> };

type Modifiers = { altKey: boolean; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean };
const modifiers = (e: Modifiers) => (e.altKey ? 1 : 0) | (e.ctrlKey ? 2 : 0) | (e.metaKey ? 4 : 0) | (e.shiftKey ? 8 : 0);
const buttons = ["left", "middle", "right", "back", "forward"];

type MouseLike = Modifiers & { button: number; buttons: number; detail: number };

export function mouseInput(type: "mousePressed" | "mouseReleased" | "mouseMoved", e: MouseLike, at: { x: number; y: number }): Input {
  const moving = type === "mouseMoved";
  const button = moving ? (e.buttons & 1 ? "left" : e.buttons & 2 ? "right" : e.buttons & 4 ? "middle" : "none") : buttons[e.button] ?? "left";
  return { method: "Input.dispatchMouseEvent", event: { type, ...at, button, buttons: e.buttons, clickCount: moving ? 0 : Math.max(1, e.detail), modifiers: modifiers(e) } };
}

export function wheelInput(e: Modifiers & { deltaX: number; deltaY: number; deltaMode: number }, at: { x: number; y: number }): Input {
  const unit = e.deltaMode === 1 ? 16 : 1;
  return { method: "Input.dispatchMouseEvent", event: { type: "mouseWheel", ...at, deltaX: e.deltaX * unit, deltaY: e.deltaY * unit, modifiers: modifiers(e) } };
}

/**
 * Keeps a scroll on a trackpad going in one direction at a time. A single slanted
 * step makes a carousel under the pointer hold on to the scroll, and the page stops.
 */
export function straightScroll() {
  let last = -Infinity;
  let x = 0;
  let y = 0;
  let axis: "x" | "y" | null = null;
  return (e: { deltaX: number; deltaY: number; timeStamp: number }) => {
    if (e.timeStamp - last > 200) {
      x = y = 0;
      axis = null;
    }
    last = e.timeStamp;
    x = x * 0.8 + Math.abs(e.deltaX);
    y = y * 0.8 + Math.abs(e.deltaY);
    if (!axis) axis = x > y ? "x" : "y";
    else if (axis === "x" ? y > 2 * x : x > 2 * y) axis = axis === "x" ? "y" : "x";
    return axis === "x" ? { deltaX: e.deltaX, deltaY: 0 } : { deltaX: 0, deltaY: e.deltaY };
  };
}

type KeyLike = Modifiers & { key: string; code: string; keyCode: number; repeat: boolean; location: number };

/** What an editing shortcut does; the page's own browser doesn't know the Mac's. */
const commands: Record<string, string> = { a: "selectAll", z: "undo", ArrowLeft: "moveToBeginningOfLine", ArrowRight: "moveToEndOfLine", ArrowUp: "moveToBeginningOfDocument", ArrowDown: "moveToEndOfDocument", Backspace: "deleteToBeginningOfLine" };

export function keyInput(type: "down" | "up", e: KeyLike): Input {
  const shortcut = e.metaKey || e.ctrlKey;
  const text = e.key === "Enter" ? "\r" : [...e.key].length === 1 && !shortcut ? e.key : "";
  const command = type === "down" && e.metaKey ? (e.shiftKey && e.key.toLowerCase() === "z" ? "redo" : commands[e.key]) : undefined;
  return {
    method: "Input.dispatchKeyEvent",
    event: {
      type: type === "up" ? "keyUp" : text ? "keyDown" : "rawKeyDown",
      key: e.key,
      code: e.code,
      windowsVirtualKeyCode: e.keyCode,
      modifiers: modifiers(e),
      autoRepeat: e.repeat,
      location: e.location,
      ...(type === "down" && text ? { text } : {}),
      ...(command ? { commands: [command] } : {}),
    },
  };
}

export type Box = { x: number; y: number; width: number; height: number };

/** The box between two corners, in either direction. */
export const boxBetween = (a: { x: number; y: number }, b: { x: number; y: number }): Box => ({
  x: Math.min(a.x, b.x),
  y: Math.min(a.y, b.y),
  width: Math.abs(a.x - b.x),
  height: Math.abs(a.y - b.y),
});
