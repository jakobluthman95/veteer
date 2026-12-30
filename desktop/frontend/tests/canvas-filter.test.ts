import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import { edits } from "../scripts/excalidraw-images.ts";
import { changeColour, colourBeforeDark, colourChange } from "../src/lib/canvas-filter.ts";

const theme = colourChange("invert(93%) hue-rotate(180deg)")!;

test("dark mode turns white into its dark background and black into light", () => {
  assert.equal(changeColour("#ffffff", theme), "#121212");
  assert.equal(changeColour("#000000", theme), "#ededed");
  assert.equal(changeColour("rgba(255, 255, 255, 0.5)", theme), "rgba(18, 18, 18, 0.5)");
});

test("a colour picked from a dark board looks the same when it's used", () => {
  for (const drawn of [[18, 18, 18], [90, 46, 46], [86, 162, 232]]) {
    const again = changeColour(colourBeforeDark(drawn[0], drawn[1], drawn[2]), theme).match(/\w\w/g)!.map((v) => parseInt(v, 16));
    drawn.forEach((v, i) => assert.ok(Math.abs(v - again[i]) <= 2, `${drawn} became ${again}`));
  }
});

test("this version of Excalidraw can leave images alone in dark mode", () => {
  const dir = "node_modules/@excalidraw/excalidraw/dist/prod/";
  const code = fs.readdirSync(dir).filter((f) => f.endsWith(".js")).map((f) => fs.readFileSync(dir + f, "utf8")).join("\n");
  for (const { what, find } of edits) assert.equal(code.match(find)?.length ?? 0, 1, what);
});

test("no filter and unknown filters change nothing", () => {
  assert.equal(colourChange("none"), null);
  assert.equal(colourChange("blur(4px)"), null);
  assert.equal(changeColour("transparent", theme), "transparent");
});
