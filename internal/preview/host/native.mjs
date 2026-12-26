// The parts of the preview host that draw React Native components in a
// browser: how files and packages are found, and what stands in for the
// parts that only exist on a phone.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const images = /\.(png|jpe?g|gif|webp|bmp)$/i;
const assets = /\.(png|jpe?g|gif|webp|bmp|svg|ttf|otf|woff2?|mp[34]|m4a|wav|mov|webm|riv|lottie|caf|db|pdf|html)$/i;
const runtime = 'dogumentor-native';
const single = new Set(['react', 'react-dom', 'react-native-web', 'scheduler']);

const packageOf = (spec) => spec.split('/').slice(0, spec.startsWith('@') ? 2 : 1).join('/');
// listings are the files of each folder looked in: one read a folder is much
// faster than asking for every ending a file may have. Each build starts
// them over.
const listings = new Map();
const isFile = (p) => {
  const dir = path.dirname(p);
  let files = listings.get(dir);
  if (!files) {
    files = new Set();
    try {
      for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
        if (e.isFile() || e.isSymbolicLink() && fs.statSync(path.join(dir, e.name), { throwIfNoEntry: false })?.isFile()) files.add(e.name);
      }
    } catch {}
    listings.set(dir, files);
  }
  return files.has(path.basename(p));
};
const identifier = (n) => /^[A-Za-z_$][\w$]*$/.test(n) && n !== 'default';

function writeRuntime(here, kit) {
  const put = (dir, name, files) => {
    fs.mkdirSync(dir, { recursive: true });
    const all = { 'package.json': JSON.stringify({ name, version: '0.0.0', main: 'index.js' }), ...files };
    for (const [f, text] of Object.entries(all)) {
      const to = path.join(dir, f);
      if (fs.existsSync(to) && fs.readFileSync(to, 'utf8') === text) continue;
      const tmp = `${to}.${process.pid}`;
      fs.writeFileSync(tmp, text);
      fs.renameSync(tmp, to);
    }
  };
  const read = (n) => fs.readFileSync(path.join(here, 'native', n), 'utf8');
  put(path.join(kit, 'node_modules', 'react-native'), 'react-native', { 'index.js': read('react-native.js') });
  put(path.join(kit, 'node_modules', runtime), runtime, { 'index.js': read('index.js'), 'standin.js': read('standin.js'), 'frame.js': read('frame.js') });
}

export function imageSize(b) {
  if (b.length > 24 && b.readUInt32BE(0) === 0x89504e47) return [b.readUInt32BE(16), b.readUInt32BE(20)];
  if (b.length > 10 && b.toString('latin1', 0, 3) === 'GIF') return [b.readUInt16LE(6), b.readUInt16LE(8)];
  if (b.length > 30 && b.toString('latin1', 8, 12) === 'WEBP') {
    const kind = b.toString('latin1', 12, 16);
    if (kind === 'VP8X') return [1 + b.readUIntLE(24, 3), 1 + b.readUIntLE(27, 3)];
    if (kind === 'VP8 ') return [b.readUInt16LE(26) & 0x3fff, b.readUInt16LE(28) & 0x3fff];
    if (kind === 'VP8L') {
      const n = b.readUInt32LE(21);
      return [1 + (n & 0x3fff), 1 + ((n >> 14) & 0x3fff)];
    }
  }
  if (b.length > 4 && b[0] === 0xff && b[1] === 0xd8) {
    for (let i = 2; i + 9 < b.length; ) {
      if (b[i] !== 0xff) {
        i++;
        continue;
      }
      const m = b[i + 1];
      if (m >= 0xc0 && m <= 0xcf && ![0xc4, 0xc8, 0xcc].includes(m)) return [b.readUInt16BE(i + 7), b.readUInt16BE(i + 5)];
      if (m === 0xff || (m >= 0xd0 && m <= 0xd9)) i += m === 0xff ? 1 : 2;
      else i += 2 + b.readUInt16BE(i + 2);
    }
  }
  return null;
}

// fontName reads the name iOS knows a font by; Android uses the file's name.
export function fontName(b) {
  try {
    const tables = b.readUInt16BE(4);
    for (let i = 0; i < tables; i++) {
      const at = 12 + i * 16;
      if (b.toString('latin1', at, at + 4) !== 'name') continue;
      const name = b.readUInt32BE(at + 8);
      const count = b.readUInt16BE(name + 2);
      const strings = name + b.readUInt16BE(name + 4);
      for (let j = 0; j < count; j++) {
        const r = name + 6 + j * 12;
        if (b.readUInt16BE(r + 6) !== 6) continue;
        const from = strings + b.readUInt16BE(r + 10);
        const raw = b.subarray(from, from + b.readUInt16BE(r + 8));
        return raw.toString('latin1').replace(/\0/g, '');
      }
    }
  } catch {}
  return '';
}

export async function createNative({ cfg, here, esbuild, readSource, overlay, transform, entry }) {
  const { native, repo, app } = cfg;
  const kit = fs.realpathSync(native.dir);
  writeRuntime(here, kit);
  const kitFile = path.join(kit, 'index.js');
  const appFile = path.join(app, 'index.js');
  const { modules } = native;
  const replaced = new Set(native.standIns || []);
  const newer = new Set(native.newer || []);
  const exists = (p) => overlay.has(p) || isFile(p);
  const phoneExts = { ios: modules.exts, android: modules.exts.map((e) => (e.startsWith('.ios.') ? e.replace('.ios.', '.android.') : e.startsWith('.android.') ? e.replace('.android.', '.ios.') : e)) };
  function sourceFile(p, os = 'ios') {
    const exts = phoneExts[os];
    if (exists(p)) return p;
    const image = images.exec(p);
    if (image) {
      const stem = p.slice(0, image.index);
      for (const s of ['@2x', '@3x', '.ios', '.ios@2x', '.android', '@1x', '@4x']) if (exists(stem + s + image[0])) return stem + s + image[0];
    }
    for (const e of exts) if (exists(p + e)) return p + e;
    for (const e of exts) if (exists(path.join(p, 'index' + e))) return path.join(p, 'index' + e);
    return '';
  }
  // local finds the file in the repo an import stands for; the same rules
  // as Modules.Resolve in modules.go.
  function local(spec, from, os = 'ios') {
    if (spec.startsWith('.')) return sourceFile(path.resolve(path.dirname(from), spec), os);
    if (path.isAbsolute(spec)) return sourceFile(spec, os);
    for (const a of modules.paths || []) {
      let rest = '';
      if (a.name.endsWith('*')) {
        if (!spec.startsWith(a.name.slice(0, -1))) continue;
        rest = spec.slice(a.name.length - 1);
      } else if (a.name !== spec) continue;
      for (const to of a.to) {
        const f = sourceFile(to.replace('*', rest), os);
        if (f) return f;
      }
    }
    const pkg = modules.packages[packageOf(spec)];
    if (pkg) {
      const name = packageOf(spec);
      if (spec === name) {
        if (pkg.entry) return pkg.entry;
      } else {
        const sub = spec.slice(name.length + 1);
        for (const d of [pkg.dir, path.join(pkg.dir, 'src')]) {
          const f = sourceFile(path.join(d, sub), os);
          if (f) return f;
        }
      }
    }
    for (const b of modules.bases || []) {
      const f = sourceFile(path.join(b, spec), os);
      if (f && !f.includes('/node_modules/')) return f;
    }
    return '';
  }

  const need = (from) => createRequire(from);
  const found = (spec) => {
    for (const from of [appFile, kitFile]) {
      try {
        return need(from).resolve(spec);
      } catch {}
    }
    return '';
  };
  const installed = (pkg) => {
    for (let d = app; ; d = path.dirname(d)) {
      if (isFile(path.join(d, 'node_modules', pkg, 'package.json'))) return 'project';
      if (d === repo || d === path.dirname(d)) break;
    }
    return isFile(path.join(kit, 'node_modules', pkg, 'package.json')) ? 'kit' : '';
  };

  // packageFile finds a file inside an installed package by its path, which
  // Metro allows for packages that don't list it in their exports.
  function packageFile(spec) {
    const pkg = packageOf(spec);
    for (const top of [app, repo, kit]) {
      const dir = path.join(top, 'node_modules', pkg);
      if (spec !== pkg && isFile(path.join(dir, 'package.json'))) return sourceFile(path.join(dir, spec.slice(pkg.length + 1)));
    }
    return '';
  }
  const usesWorklets = installed('react-native-reanimated') || installed('react-native-worklets');
  let babel;
  let worklets;
  const loadBabel = () => (babel ??= need(kitFile)('@babel/core'));
  const workletPlugin = () => {
    if (worklets !== undefined) return worklets;
    const major = (() => {
      try {
        return parseInt(need(found('react-native-reanimated/package.json'))('./package.json').version, 10);
      } catch {
        return 0;
      }
    })();
    return (worklets = found(major >= 4 ? 'react-native-worklets/plugin' : 'react-native-reanimated/plugin') || null);
  };
  function compileWorklets(code, id) {
    if (!usesWorklets || !/worklet|useAnimated|useDerivedValue|useFrameCallback|runOnUI|\bGesture\b|\bwith(?:Timing|Spring|Decay|Repeat|Sequence|Delay)\b/.test(code) || !workletPlugin()) return code;
    try {
      const out = loadBabel().transformSync(code, { filename: id, babelrc: false, configFile: false, compact: false, retainLines: true, sourceMaps: false, plugins: [workletPlugin()], parserOpts: { plugins: ['jsx', ...(/\.tsx?$/.test(id) ? ['typescript'] : [])] } });
      return out?.code || code;
    } catch (e) {
      process.stderr.write(`worklets in ${id}: ${e.message}\n`);
      return code;
    }
  }
  const stripFlow = (code, id) => {
    try {
      return loadBabel().transformSync(code, { filename: id, babelrc: false, configFile: false, compact: false, sourceMaps: false, plugins: [need(kitFile).resolve('@babel/plugin-transform-flow-strip-types')], parserOpts: { plugins: ['jsx', 'flow'] } }).code;
    } catch {
      return code;
    }
  };

  function svgComponent(file) {
    const src = readSource(file).replace(/<\?xml[^>]*>|<!DOCTYPE[^>]*>|<!--[\s\S]*?-->/g, '').trim();
    const open = /<svg\b([^>]*)>/.exec(src);
    if (!open) return 'export default () => null;';
    const inner = src.slice(open.index + open[0].length, src.lastIndexOf('</svg>'));
    const attrs = Object.fromEntries([...open[1].matchAll(/([\w:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g)].map((m) => [m[1], m[2] ?? m[3]]).filter(([k]) => !/^xmlns|^(class|style|id|version)$/.test(k)));
    return `import { createElement } from "react";
import { StyleSheet } from "react-native";
const attrs = ${JSON.stringify(attrs)};
const inner = { __html: ${JSON.stringify(inner)} };
export default function Svg({ style, color, accessibilityLabel, accessible, testID, title, ...props }) {
  const label = props["aria-label"] || accessibilityLabel || title;
  const own = {};
  for (const k of ["width", "height", "fill", "stroke", "strokeWidth", "opacity", "viewBox", "preserveAspectRatio"]) if (props[k] !== undefined) own[k] = props[k];
  const { "stroke-width": sw, ...rest } = attrs;
  return createElement("svg", { ...rest, ...(sw ? { strokeWidth: sw } : {}), ...own, ...(label ? { role: "img", "aria-label": label } : { "aria-hidden": true }), "data-testid": testID, style: { flexShrink: 0, ...(color ? { color } : {}), ...StyleSheet.flatten(style) }, dangerouslySetInnerHTML: inner });
}`;
  }

  const fsPath = (abs) => '/@fs' + (abs.startsWith('/') ? '' : '/') + encodeURI(abs.split(path.sep).join('/'));
  function imageModule(file) {
    const m = /(@(\d)x)?\.\w+$/.exec(file);
    let use = file;
    for (const s of ['@3x', '@2x']) {
      const better = file.slice(0, m.index) + s + path.extname(file);
      if (isFile(better)) {
        use = better;
        break;
      }
    }
    const scale = Number(/@(\d)x\.\w+$/.exec(use)?.[1] || 1);
    const size = imageSize(fs.readFileSync(use));
    return `export default Object.defineProperty(${JSON.stringify({ uri: fsPath(use), ...(size ? { width: size[0] / scale, height: size[1] / scale } : {}) })}, "__dgmImage", { value: true });`;
  }

  const inRepo = (id) => id.startsWith(repo + path.sep) && !id.includes('/node_modules/');
  const loaded = new Map();
  async function loadSource(file) {
    const code = readSource(file);
    const had = loaded.get(file);
    if (had && had.code === code) return had.result;
    let out = await transform(code, file);
    if (/@flow\b/.test(code.slice(0, 600))) out = stripFlow(out, file);
    out = compileWorklets(out, file);
    const result = { contents: out, loader: { '.ts': 'ts', '.mts': 'ts', '.cts': 'ts', '.tsx': 'tsx' }[path.extname(file)] || 'jsx', resolveDir: path.dirname(file) };
    loaded.set(file, { code, result });
    return result;
  }

  // namesTaken are the names a file takes from a package that's replaced.
  function namesTaken(importer, spec) {
    const out = new Set();
    let code;
    try {
      code = importer === cfg.setup || path.isAbsolute(importer) ? readSource(importer) : '';
    } catch {
      return [];
    }
    for (const m of code.matchAll(/(?:import|export)\s+(?:type\s+)?([\w$*{}\s,]*?)\s*from\s*["']([^"']+)["']/g)) {
      if (m[2] !== spec) continue;
      for (const n of (/\{([^}]*)\}/.exec(m[1])?.[1] || '').split(',')) out.add(n.trim().split(/\s+/)[0]);
      const all = /\*\s*as\s+([\w$]+)/.exec(m[1])?.[1];
      if (all) for (const u of code.matchAll(new RegExp(`\\b${all.replace(/\$/g, '\\$')}\\.([\\w$]+)`, 'g'))) out.add(u[1]);
    }
    return [...out].filter(identifier);
  }

  const passesAllOn = (importer, spec) => {
    try {
      return [...readSource(importer).matchAll(/export\s*\*\s*from\s*["']([^"']+)["']/g)].some((m) => m[1] === spec);
    } catch {
      return false;
    }
  };
  // namesNear are the names that files around importer take from it, for a
  // file that passes on all of a replaced package.
  function namesNear(importer) {
    const stem = path.basename(importer).replace(/(\.(ios|android|native|web))?\.\w+$/, '');
    const out = new Set();
    const take = new RegExp(`import\\s*\\{([^}]*)\\}\\s*from\\s*["'][^"']*/${stem.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}["']`, 'g');
    const visit = (dir, depth) => {
      for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
        const p = path.join(dir, e.name);
        if (e.isDirectory()) {
          if (depth < 3 && e.name !== 'node_modules') visit(p, depth + 1);
        } else if (/\.[jt]sx?$/.test(e.name)) {
          for (const m of readSource(p).matchAll(take)) for (const n of m[1].split(',')) out.add(n.trim().split(/\s+/)[0]);
        }
      }
    };
    visit(path.dirname(path.dirname(importer)), 0);
    return [...out].filter(identifier);
  }

  const there = new Map();
  const resolver = (os) => ({
    name: 'dogumentor-native',
    setup(build) {
      const known = new Map();
      const stub = (args) => ({ path: args.path, namespace: 'dgm-standin', pluginData: { importer: args.importer, required: args.kind.startsWith('require') }, suffix: `?${args.importer}?${args.kind}` });
      const inside = async (args, spec, dirs) => {
        for (const dir of dirs) {
          const key = [spec, dir, args.kind].join('\0');
          if (!known.has(key)) {
            const r = await build.resolve(spec, { importer: path.join(dir, 'index.js'), resolveDir: dir, kind: args.kind, pluginData: { dgm: true } });
            known.set(key, r.errors.length || !r.path ? null : !path.isAbsolute(r.path) ? { path: spec, namespace: 'dgm-empty' } : { path: r.path, namespace: r.namespace, sideEffects: r.sideEffects });
          }
          if (known.get(key)) return known.get(key);
        }
        const direct = packageFile(spec);
        return direct ? { path: direct } : null;
      };
      build.onResolve({ filter: /.*/ }, async (args) => {
        const spec = args.path;
        if (args.pluginData?.dgm || /^(data|https?):/.test(spec)) return null;
        if (args.kind === 'entry-point') return { path: spec, namespace: 'dgm-entry' };
        const virtual = args.namespace.startsWith('dgm-');
        const own = virtual || inRepo(args.importer) || args.importer === cfg.setup;
        const pkg = packageOf(spec);
        if (spec === 'react-native') return inside(args, own ? runtime : spec, [kit]);
        if (single.has(pkg)) return inside(args, spec, [kit]);
        if (pkg === runtime) return inside(args, spec, [kit]);
        if (spec.startsWith('virtual:')) return { path: spec, namespace: 'dgm-host' };
        if (own) {
          if (pkg === 'react-native-config' || spec === '@env') return { path: spec, namespace: 'dgm-env', pluginData: { importer: args.importer }, suffix: `?${args.importer}` };
          let wanted = spec;
          const fromSetup = virtual || args.importer === cfg.setup;
          if (fromSetup && cfg.setupHome && cfg.setupHome !== repo && spec.startsWith(cfg.setupHome + '/')) wanted = repo + spec.slice(cfg.setupHome.length);
          const f = wanted === cfg.setup ? wanted : local(wanted, fromSetup ? appFile : args.importer, os);
          if (f) return { path: f };
          if (spec.startsWith('.') || path.isAbsolute(spec)) return stub(args);
        } else if (spec.startsWith('.')) {
          const at = path.resolve(args.resolveDir, spec);
          if (!there.has(at)) there.set(at, isFile(at) || extensions.some((e) => isFile(at + e) || isFile(path.join(at, 'index' + e))) || isFile(path.join(at, 'package.json')));
          return there.get(at) ? null : stub(args);
        } else if (!/^[\w@]/.test(spec)) return null;
        if (pkg === 'react-native-linear-gradient') return inside(args, 'react-native-web-linear-gradient', [kit]);
        if (replaced.has(pkg) || pkg === 'react-native' || pkg === 'react-native-config') return stub(args);
        if (newer.has(pkg)) {
          const r = await inside(args, spec, [kit]);
          if (r) return r;
        }
        const dirs = own ? [virtual || args.importer === cfg.setup ? app : path.dirname(args.importer), app, kit] : args.importer.includes(`/${runtime}/`) ? [app, kit] : [args.resolveDir, kit];
        return (await inside(args, spec, dirs)) || stub(args);
      });
      build.onLoad({ filter: /.*/, namespace: 'dgm-entry' }, (args) => entry(new URLSearchParams(args.path)).then((contents) => ({ contents, loader: 'js', resolveDir: kit })));
      build.onLoad({ filter: /.*/, namespace: 'dgm-host' }, (args) => ({ contents: fs.readFileSync(path.join(here, args.path === 'virtual:dgm-setup' ? 'setup.js' : path.join('adapters', args.path.slice('virtual:dgm-adapter-'.length) + '.js')), 'utf8') + (args.path === 'virtual:dgm-setup' ? '\nexport default (user) => makeSetup({ i18n: null, pinia: null, user });' : ''), loader: 'js', resolveDir: kit }));
      build.onLoad({ filter: /.*/, namespace: 'dgm-standin' }, (args) => {
        const { importer, required } = args.pluginData;
        if (required) return { contents: `module.exports=require("${runtime}/standin").make(${JSON.stringify(args.path)});`, loader: 'js', resolveDir: kit };
        const list = namesTaken(importer, args.path);
        if (passesAllOn(importer, args.path)) {
          const all = [...new Set([...list, ...namesNear(importer)])];
          return { contents: `const m=require("${runtime}/standin").make(${JSON.stringify(args.path)});exports.default=m;\n${all.map((n) => `exports[${JSON.stringify(n)}]=m[${JSON.stringify(n)}];`).join('\n')}`, loader: 'js', resolveDir: kit };
        }
        return { contents: `import {make} from "${runtime}/standin";const m=make(${JSON.stringify(args.path)});export default m;\n${list.map((n, i) => `const s${i}=m[${JSON.stringify(n)}];export{s${i} as ${n}};`).join('\n')}`, loader: 'js', resolveDir: kit };
      });
      build.onLoad({ filter: /.*/, namespace: 'dgm-empty' }, () => ({ contents: 'module.exports={};', loader: 'js' }));
      build.onLoad({ filter: /.*/, namespace: 'dgm-env' }, (args) => {
        const list = namesTaken(args.pluginData.importer, args.path).filter((n) => n !== 'Config');
        return { contents: `const env=window.__pvEnv;export default env;export const Config=env;\n${list.map((n) => `export const ${n}=env[${JSON.stringify(n)}];`).join('\n')}`, loader: 'js' };
      });
      build.onLoad({ filter: /.*/, namespace: 'file' }, async (args) => {
        const file = args.path;
        if (inRepo(file) || file === cfg.setup) {
          if (/\.[cm]?[jt]sx?$/.test(file)) return loadSource(file);
          if (images.test(file)) return { contents: imageModule(file), loader: 'js' };
          if (native.svg && file.endsWith('.svg')) return { contents: svgComponent(file), loader: 'jsx', resolveDir: kit };
          if (assets.test(file)) return { contents: `module.exports=${JSON.stringify(fsPath(file))};`, loader: 'js' };
          if (overlay.has(file)) return { contents: overlay.get(file), loader: 'default' };
          return null;
        }
        if (!/\.jsx?$/.test(file)) return null;
        const code = fs.readFileSync(file, 'utf8');
        return /@flow\b/.test(code.slice(0, 800)) ? { contents: stripFlow(code, file), loader: 'jsx' } : null;
      });
    },
  });

  const platformFiles = (order) => order.flatMap((p) => ['.mjs', '.js', '.jsx', '.ts', '.tsx'].map((e) => p + e));
  const extensions = [...platformFiles(['.web', '', '.native', '.ios', '.android']), '.json'];
  const plugins = { ios: resolver('ios'), android: resolver('android') };
  const bundles = new Map();
  const times = (inputs) =>
    inputs.map((f) => {
      try {
        return fs.statSync(f).mtimeMs;
      } catch {
        return 0;
      }
    }).join();

  // bundle builds the page's script: the setup file, the component and all
  // they use. It's built again once one of the source files changed.
  async function bundle(key) {
    const had = bundles.get(key);
    if (had && !had.building && times(had.inputs) === had.times) {
      bundles.delete(key);
      bundles.set(key, had);
      return had.code;
    }
    if (had?.building) return had.building;
    const os = new URLSearchParams(key).get('platform') === 'android' ? 'android' : 'ios';
    if (![...bundles.values()].some((b) => b.building)) listings.clear();
    const building = esbuild.build({
      entryPoints: [key],
      absWorkingDir: kit,
      bundle: true,
      write: false,
      outfile: 'bundle.js',
      format: 'iife',
      platform: 'browser',
      target: 'es2022',
      logLevel: 'silent',
      metafile: true,
      legalComments: 'none',
      keepNames: true,
      jsx: 'automatic',
      jsxDev: false,
      tsconfigRaw: '{"compilerOptions":{"experimentalDecorators":true}}',
      resolveExtensions: extensions,
      mainFields: ['browser', 'module', 'main'],
      loader: { '.js': 'jsx', '.css': 'empty', '.ttf': 'dataurl', '.otf': 'dataurl', '.png': 'dataurl', '.jpg': 'dataurl', '.gif': 'dataurl', '.webp': 'dataurl', '.svg': 'dataurl', '.html': 'text', '.node': 'empty' },
      define: { global: 'globalThis', __DEV__: 'true', 'process.env.NODE_ENV': '"development"' },
      plugins: [plugins[os]],
    }).then((r) => {
      const inputs = Object.keys(r.metafile.inputs).filter((f) => !/^dgm-/.test(f)).map((f) => path.resolve(kit, f)).filter((f) => inRepo(f) || f === cfg.setup);
      bundles.set(key, { code: r.outputFiles[0].contents, inputs, times: times(inputs) });
      while (bundles.size > 8) bundles.delete(bundles.keys().next().value);
      return r.outputFiles[0].contents;
    }, (e) => {
      const list = (e.errors || []).slice(0, 5).map((x) => `${x.location ? `${path.relative(repo, path.resolve(kit, x.location.file))}:${x.location.line}: ` : ''}${x.text}`);
      const inputs = (e.errors || []).map((x) => x.location && path.resolve(kit, x.location.file)).filter(Boolean);
      const code = `window.__pvFail(${JSON.stringify("This component couldn't be built.\n" + (list.join('\n') || e.message))});`;
      bundles.set(key, { code, inputs, times: times(inputs) });
      return code;
    });
    bundles.set(key, { building, inputs: [] });
    return building;
  }
  const changed = (key) => {
    const had = bundles.get(key);
    return !!had && !had.building && times(had.inputs) !== had.times;
  };

  const types = { '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.gif': 'image/gif', '.webp': 'image/webp', '.svg': 'image/svg+xml', '.ttf': 'font/ttf', '.otf': 'font/otf', '.woff2': 'font/woff2', '.mp4': 'video/mp4', '.mp3': 'audio/mpeg' };
  // asset serves an image, font or other media file of the repo.
  function asset(url, res) {
    const file = path.normalize(decodeURIComponent(url.slice('/@fs'.length)));
    let real;
    try {
      real = fs.realpathSync(file);
    } catch {
      return false;
    }
    if (!assets.test(real) || !fs.statSync(real).isFile() || !real.startsWith(fs.realpathSync(repo) + path.sep)) return false;
    res.setHeader('content-type', types[path.extname(real).toLowerCase()] || 'application/octet-stream');
    res.end(fs.readFileSync(real));
    return true;
  }

  const fonts = () => {
    const seen = new Set();
    const out = [];
    for (const f of native.fonts || []) {
      let b;
      try {
        b = fs.readFileSync(f);
      } catch {
        continue;
      }
      for (const n of [path.basename(f, path.extname(f)), fontName(b)]) {
        if (!n || seen.has(n)) continue;
        seen.add(n);
        out.push(`@font-face{font-family:${JSON.stringify(n)};src:url(${JSON.stringify(fsPath(f))});font-weight:1 1000;font-style:normal}`);
      }
    }
    return out.join('\n').replace(/<\/style/gi, '');
  };
  const expo = () => {
    try {
      const j = JSON.parse(fs.readFileSync(path.join(app, 'app.json'), 'utf8'));
      return j.expo ? JSON.stringify(j.expo) : '';
    } catch {
      return '';
    }
  };
  const styles = fonts();
  const manifest = expo();
  function head(params) {
    const os = params.get('platform') === 'android' ? 'android' : 'ios';
    const screen = /screen/i.test(path.basename(params.get('file') || '') + (params.get('export') || ''));
    const text = `window.global=window;window.__DEV__=true;(() => {
const env=window.__pvSetEnv(${JSON.stringify(cfg.env || {})},{NODE_ENV:'development',EXPO_OS:'${os}',JEST_WORKER_ID:undefined,APP_MANIFEST:${JSON.stringify(manifest)}});
window.process={env,nextTick:(f,...a)=>queueMicrotask(()=>f(...a)),version:'',versions:{},platform:'browser',cwd:()=>'/'};
})();`;
    return `<script>${text.replace(/</g, '\\u003c')}</script><style>${styles}
html,body{height:100%}body{margin:0}#pv-root{${screen ? 'padding:0!important' : ''};--pv-height:${screen ? '100vh' : 'calc(100vh - 32px)'}}*{-webkit-tap-highlight-color:transparent}</style>`;
  }

  return { bundle, changed, asset, head, resolveLocal: local };
}
