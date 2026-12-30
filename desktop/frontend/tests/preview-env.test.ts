import assert from "node:assert/strict";
import { test } from "node:test";
import { envHints, envNames, textEnums, watchEnv } from "../../../internal/preview/host/envreads.mjs";
import { decide, envOf, hideValues, looksSecret, mergeOptions, noEnv, sampleFor, toAsk } from "../src/lib/preview-env.ts";

test("names come from the code, without the build tools' own", () => {
  const code = `const a = process.env.API_URL; const b = import.meta.env['VITE_KEY'];
const { BRAND, REGION: region = "eu" } = process.env;
if (process.env.NODE_ENV === "test" || import.meta.env.DEV) {}`;
  assert.deepEqual(envNames(code).sort(), ["API_URL", "BRAND", "REGION", "VITE_KEY"]);
});

test("values that code expects are suggested", () => {
  const code = `const theme = themes[(Config.BRAND as Brand) || Brand.BLUE];
if (Config.BRAND === "red" || Config.BRAND !== Brand.GREEN) {}
switch (Config.REGION) { case "eu": { break; } case Region.US: break; }
switch (other) { case "no": break; }`;
  assert.deepEqual(envHints(code), {
    first: { BRAND: ["Brand.BLUE"] },
    cases: { REGION: ["eu", "Region.US"] },
    values: { BRAND: ["red", "Brand.GREEN"] },
    types: { BRAND: ["Brand"] },
  });
  assert.deepEqual(textEnums(`export enum Brand {\n  BLUE = "blue",\n  DARK_RED = 'darkRed',\n}\nenum N { A, B }`), { Brand: { BLUE: "blue", DARK_RED: "darkRed" } });
});

test("source files tell the page what they read", () => {
  const out = watchEnv("const a = import.meta.env.VITE_BRAND;\nif (import.meta.env.DEV) {}");
  assert.match(out, /^const a = globalThis\.__pvMeta\(import\.meta\.env\)\.VITE_BRAND;\nif \(import\.meta\.env\.DEV\)/);
  assert.equal(watchEnv("const a = 1;"), "const a = 1;");
  assert.match(watchEnv("a = process.env.BRAND", { native: true }), /__pvEnvUse\?\.\(\{"names":\["BRAND"\]\}\)/);
  assert.doesNotMatch(watchEnv(`<script>a = import.meta.env.X_Y === "a"</script>`, { vue: true }), /__pvEnvUse/);
});

test("secrets are recognized by name or value", () => {
  for (const n of ["API_KEY", "MAPS_APIKEY", "ACCESS_TOKEN", "DB_PASSWORD", "CLIENT_SECRET", "SENTRY_DSN"]) assert.ok(looksSecret(n), n);
  for (const n of ["BRAND", "API_URL", "MONKEY_NAME", "KEYBOARD", "AUTHOR"]) assert.ok(!looksSecret(n), n);
  assert.ok(looksSecret("DATABASE_URL", "postgres://me:pw@localhost/db"));
});

test("typed values are kept, but secrets only in memory", () => {
  const { saved, secrets } = decide(noEnv, { BRAND: "blue", API_KEY: "abc" }, ["BRAND", "API_KEY", "API_URL"], true);
  assert.deepEqual(saved, { values: { BRAND: "blue" }, samples: { API_URL: "https://example.com" }, skipped: [], auto: true });
  assert.deepEqual(secrets, { API_KEY: "abc" });
  assert.deepEqual(envOf(saved, secrets), { BRAND: "blue", API_KEY: "abc", API_URL: "https://example.com" });
  const cleared = decide(saved, {}, ["BRAND"], false).saved;
  assert.equal(cleared.auto, undefined);
  assert.deepEqual(cleared.skipped, ["BRAND"]);
  assert.deepEqual(toAsk(["BRAND", "NEW"], cleared, envOf(cleared, {})), ["NEW"]);
});

test("a version without suggestions doesn't remove the other's", () => {
  const known = { BRAND: { values: ["blue", "red"], sample: "blue" } };
  assert.deepEqual(mergeOptions(known, { BRAND: { values: [] } }), known);
  assert.deepEqual(mergeOptions({ BRAND: { values: [] } }, known), known);
});

test("a sample is a suggestion, an address or nothing for a switch", () => {
  assert.equal(sampleFor("BRAND", "blue"), "blue");
  assert.equal(sampleFor("E2E"), "");
  assert.equal(sampleFor("API_URL"), "https://example.com");
});

test("text for agents has names instead of values", () => {
  const saved = { values: { BRAND: "blue", MODE_X: "abc", ON: "true" }, samples: {}, skipped: [] };
  assert.equal(hideValues("no theme for blue, key s.1 abc true", saved, { API_KEY: "s.1" }), "no theme for <BRAND>, key <API_KEY> abc true");
});
