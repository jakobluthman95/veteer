import assert from "node:assert/strict";
import { test } from "node:test";
import { moveOldStorage, renamedKey } from "../src/lib/old-storage.ts";

test("keys from Dogumentor get Veteer's names", () => {
  assert.equal(renamedKey("dgm.section"), "vtr.section");
  assert.equal(renamedKey("dgm-pv-env:app"), "vtr-pv-env:app");
  assert.equal(renamedKey("dogumentor:appearance"), "veteer:appearance");
  assert.equal(renamedKey("theme"), null);
  assert.equal(renamedKey("vtr.section"), null);
});

test("saved settings are moved, and newer ones win", () => {
  const data: Record<string, string> = { "dgm.section": "docs", "dogumentor:a11y": "old", "veteer:a11y": "new", theme: "dark" };
  const methods = {
    getItem: (k: string) => data[k] ?? null,
    setItem: (k: string, v: string) => void (data[k] = v),
    removeItem: (k: string) => void delete data[k],
  };
  const storage = new Proxy(methods, { ownKeys: () => Object.keys(data), getOwnPropertyDescriptor: () => ({ enumerable: true, configurable: true }) });
  moveOldStorage(storage as unknown as Storage);
  assert.deepEqual(data, { "vtr.section": "docs", "veteer:a11y": "new", theme: "dark" });
});
