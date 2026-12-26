import assert from "node:assert/strict";
import fs from "node:fs";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { pathToFileURL } from "node:url";
import { imageSize } from "../../../internal/preview/host/native.mjs";
import { defaultSetup } from "../../../internal/preview/host/setupgen.mjs";
import { tagSources } from "../../../internal/preview/host/srcmap.mjs";

const require = createRequire(import.meta.url);
const fromVite = createRequire(require.resolve("vite/package.json"));
const { parseAst } = await import(pathToFileURL(fromVite.resolve("rolldown/parseAst")).href);
const native = path.resolve(import.meta.dirname, "../../../internal/preview/host/native");

function standIns() {
  const exports: Record<string, any> = {};
  new Function("require", "exports", fs.readFileSync(path.join(native, "standin.js"), "utf8"))(require, exports);
  return exports;
}

test("a stand-in survives what apps do with a phone's own packages", async () => {
  const m = standIns().make("react-native-thing");
  assert.equal(m.isSupported(), false);
  assert.equal(`${m.getName()}`, "");
  const [value, setValue] = m.useThing();
  setValue(value.deep.path);
  await m.request("camera").then((r: any) => r.status.toLowerCase());
  const awaited = await m.fetchAll();
  assert.equal(awaited.then, undefined);
  new m.Client({ key: "a" }).on("x", () => {});
  const wrapped = () => null;
  assert.equal(m.withThing(wrapped), wrapped);
});

test("a stand-in component draws a labeled box with its children", () => {
  const m = standIns().make("react-native-video");
  const box = m.default({ style: [{ width: 100 }, null], children: "x" }, undefined);
  assert.equal(box.props["data-pv-standin"], "react-native-video");
  assert.equal(box.props.style.width, 100);
  assert.equal(box.props.children[0].props.children, "ReactNativeVideo");
  assert.equal(m.VideoProvider({ children: "inside" }, undefined), "inside");
});

test("React Native's own elements get their source line, others don't", () => {
  const code = `import { View, Text as T } from "react-native";
import Animated from "react-native-reanimated";
import { Card } from "./card";
export const A = () => (
  <View>
    <T>Hi</T>
    <Animated.View />
    <Card />
  </View>
);`;
  const out = tagSources({ code, rel: "a.tsx", kind: "jsx", parseAst, native: true });
  assert.match(out, /<View data-pv-src="a.tsx:5">/);
  assert.match(out, /<T data-pv-src="a.tsx:6">/);
  assert.match(out, /<Animated.View data-pv-src="a.tsx:7" \/>/);
  assert.match(out, /<Card \/>/);
  assert.equal(tagSources({ code, rel: "a.tsx", kind: "jsx", parseAst }), null);
});

test("the setup file takes the providers that can be used from outside", () => {
  const app = fs.mkdtempSync(path.join(os.tmpdir(), "native-"));
  const put = (f: string, s: string) => fs.writeFileSync(path.join(app, f), s);
  put("index.js", `import { AppRegistry } from "react-native";\nimport "./i18n";\nimport App from "./App";\nAppRegistry.registerComponent("x", () => App);`);
  put("i18n.ts", "");
  put("App.tsx", `import { Provider } from "react-redux";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { ThemeProvider } from "./theme";
import { store } from "./store";
export default function App() {
  const [theme] = useState("a");
  return <SafeAreaProvider><Provider store={store}><ThemeProvider value={theme}><Main /></ThemeProvider></Provider></SafeAreaProvider>;
}`);
  const resolve = (spec: string, from: string) => {
    if (!spec.startsWith(".")) return "";
    const base = path.resolve(path.dirname(from), spec);
    return ["", ".tsx", ".ts", ".js"].map((e) => base + e).find((f) => fs.existsSync(f)) ?? "";
  };
  const out = defaultSetup({ app, appName: "x", kind: "native", framework: "react", parseAst, setupFile: "", native: { entry: path.join(app, "index.js"), resolve } });
  assert.match(out, /<Provider store=\{store\}>\n\s+\{node\}\n\s+<\/Provider>/);
  assert.match(out, /import ".*\/i18n.ts";/);
  assert.match(out, /Left out.*ThemeProvider/);
  assert.doesNotMatch(out, /<SafeAreaProvider/);
  fs.rmSync(app, { recursive: true });
});

test("reads image sizes", () => {
  const png = Buffer.alloc(32);
  png.writeUInt32BE(0x89504e47, 0);
  png.writeUInt32BE(40, 16);
  png.writeUInt32BE(20, 20);
  assert.deepEqual(imageSize(png), [40, 20]);
  assert.deepEqual(imageSize(Buffer.from([0xff, 0xd8, 0xff, 0xe0, 0, 4, 0, 0, 0xff, 0xc0, 0, 17, 8, 0, 30, 0, 60, 3])), [60, 30]);
  assert.equal(imageSize(Buffer.from("nothing")), null);
});
