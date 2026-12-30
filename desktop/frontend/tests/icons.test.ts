import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

const src = join(import.meta.dirname, "..", "src");

test("each icon has one job", () => {
  const jobs = new Map<string, string>();
  const icons = readFileSync(join(src, "components/icons.tsx"), "utf8").matchAll(/export const (\w+) = .*\(P\.(\w+)/g);
  for (const [, job, glyph] of icons) {
    assert.equal(jobs.get(glyph), undefined, `${job} and ${jobs.get(glyph)} both use ${glyph}`);
    jobs.set(glyph, job);
  }
  assert.ok(jobs.size > 50);
});

test("icons only come from the shared icons file", () => {
  for (const file of readdirSync(src, { recursive: true, encoding: "utf8" })) {
    if (!/\.tsx?$/.test(file) || file.endsWith("icons.tsx")) continue;
    assert.doesNotMatch(readFileSync(join(src, file), "utf8"), /from "(@phosphor-icons\/react|lucide-react)"/, file);
  }
});
