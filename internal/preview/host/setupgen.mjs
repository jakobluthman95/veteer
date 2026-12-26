import fs from 'node:fs';
import path from 'node:path';

// defaultSetup writes the first version of an app's preview setup file: what
// the app's entry file puts around its root component (React providers, Vue
// plugins), so a component previews inside the same context as in the app.
export function defaultSetup({ app, appName, kind, framework, parseAst, setupFile, native }) {
  const head = [
    `// Preview setup for ${appName}. Dogumentor runs this around every component`,
    `// it previews in this app. Edit it freely; Dogumentor doesn't overwrite it.`,
    `// For a custom theme system, export setTheme(theme) and handle "light", "dark",`,
    `// or null to restore the app default.`,
  ];
  if (kind === 'native') {
    const found = native?.entry && parseAst ? nativeProviders(native.entry, parseAst, native.resolve) : null;
    return [
      ...head,
      `// The safe area, a navigation container with one screen, and gestures are`,
      `// there already. Add what else the app puts around its screens.`,
      ...(found?.from ? [`// Taken from ${path.relative(app, found.from)}.`] : []),
      ``,
      `import type { ReactNode } from "react";`,
      ...(found?.imports || []),
      ``,
      `export function wrap(node: ReactNode) {`,
      found?.providers.length ? `  return (\n${indent(nest(found.providers), 4)}\n  );` : `  return node;`,
      `}`,
      ...(found?.left.length ? [``, `// Left out, since they need values from inside the app: ${found.left.join(', ')}.`] : []),
      ``,
      `// The route the component sees with useRoute(), and gets as a screen.`,
      `export const route = { name: "Preview", params: {} };`,
      ``,
    ].join('\n');
  }
  if (kind === 'nuxt') {
    return [
      ...head,
      `// Nuxt plugins, the router, i18n and global CSS already run, as in the app.`,
      ``,
      `import type { App } from "vue";`,
      ``,
      `export async function install(app: App) {}`,
      ``,
      `// Classes for the box the component sits in, e.g. a page's width and padding.`,
      `// Use classes the app already uses: Tailwind only builds those.`,
      `export const container = "";`,
      ``,
    ].join('\n');
  }
  const entry = entryFile(app);
  const found = entry && parseAst ? fromEntry(entry, framework, parseAst, setupFile) : null;
  const from = entry ? `// Taken from ${path.relative(app, entry)}.` : null;
  if (framework === 'react') {
    return [
      ...head,
      ...(found ? [from] : []),
      ``,
      `import type { ReactNode } from "react";`,
      ...(found ? found.imports : []),
      ``,
      `export function wrap(node: ReactNode) {`,
      found ? `  return (\n${indent(found.body, 4)}\n  );` : `  return node;`,
      `}`,
      ``,
      `// Classes for the box the component sits in, e.g. a page's width and padding.`,
      `// Use classes the app already uses: Tailwind only builds those.`,
      `export const container = "";`,
      ``,
    ].join('\n');
  }
  if (framework === 'vue') {
    return [
      ...head,
      ...(found ? [from] : []),
      ``,
      `import type { App } from "vue";`,
      ...(found ? found.imports : []),
      ``,
      `export async function install(app: App) {`,
      ...(found ? found.body.split('\n').map((l) => '  ' + l) : []),
      `}`,
      ``,
      `// Classes for the box the component sits in, e.g. a page's width and padding.`,
      `// Use classes the app already uses: Tailwind only builds those.`,
      `export const container = "";`,
      ``,
    ].join('\n');
  }
  return [...head, ``, `// Classes for the box the component sits in. Use classes the app already uses.`, `export const container = "";`, ``].join('\n');
}

const indent = (text, n) => text.split('\n').map((l) => ' '.repeat(n) + l).join('\n');

function entryFile(app) {
  const html = path.join(app, 'index.html');
  if (!fs.existsSync(html)) return null;
  const m = /<script[^>]+type=["']module["'][^>]+src=["']([^"']+)["']/i.exec(fs.readFileSync(html, 'utf8'));
  if (!m) return null;
  const file = path.join(app, m[1].replace(/^\//, ''));
  return fs.existsSync(file) ? file : null;
}

function walk(node, visit) {
  if (!node || typeof node !== 'object') return;
  if (visit(node) === false) return;
  for (const k in node) {
    const v = node[k];
    if (Array.isArray(v)) v.forEach((x) => walk(x, visit));
    else if (v && typeof v === 'object' && typeof v.type === 'string') walk(v, visit);
  }
}

function fromEntry(entry, framework, parseAst, setupFile) {
  const src = fs.readFileSync(entry, 'utf8');
  let ast;
  try {
    ast = parseAst(src, { lang: /\.tsx$/.test(entry) ? 'tsx' : /\.jsx$/.test(entry) ? 'jsx' : 'ts' });
  } catch {
    return null;
  }
  const imports = ast.body.filter((s) => s.type === 'ImportDeclaration');
  const rootName = imports.find((s) => s.source.value.startsWith('.') && s.specifiers.some((x) => x.type === 'ImportDefaultSpecifier'))?.specifiers.find((x) => x.type === 'ImportDefaultSpecifier')?.local.name;
  const body = framework === 'react' ? reactTree(ast, src, rootName) : framework === 'vue' ? vuePlugins(ast, src) : null;
  if (!body) return null;
  const out = [];
  for (const st of imports) {
    const source = st.source.value;
    const spec = source.startsWith('.') ? path.resolve(path.dirname(entry), source) : source;
    if (!st.specifiers.length) {
      if (/\.(css|scss|sass|less|styl|pcss)$/.test(source)) out.push(`import ${JSON.stringify(spec)};`);
      continue;
    }
    const used = st.specifiers.filter((x) => x.local.name !== rootName && new RegExp(`\\b${x.local.name}\\b`).test(body));
    if (!used.length) continue;
    const def = used.find((x) => x.type === 'ImportDefaultSpecifier');
    const ns = used.find((x) => x.type === 'ImportNamespaceSpecifier');
    const named = used.filter((x) => x.type === 'ImportSpecifier').map((x) => {
      const imported = x.imported.name ?? x.imported.value;
      return imported === x.local.name ? imported : `${imported} as ${x.local.name}`;
    });
    const parts = [];
    if (def) parts.push(def.local.name);
    if (ns) parts.push(`* as ${ns.local.name}`);
    if (named.length) parts.push(`{ ${named.join(', ')} }`);
    out.push(`import ${parts.join(', ')} from ${JSON.stringify(spec)};`);
  }
  return { imports: out, body };
}

const nest = (list) => {
  if (!list.length) return '{node}';
  const [{ name, open }, ...rest] = list;
  return `${open}\n${indent(nest(rest), 2)}\n</${name}>`;
};

const builtIn = /^(SafeAreaProvider|NavigationProvider|KeyboardProvider|PersistGate)$/;

// nativeProviders follows the app from its entry file to its screens and
// collects the providers on the way whose props can be used from outside.
function nativeProviders(entry, parseAst, resolve) {
  const out = { imports: [], providers: [], left: [], from: null };
  const parse = (file) => {
    const src = fs.readFileSync(file, 'utf8');
    for (const lang of ['tsx', 'ts', 'jsx']) {
      try {
        return { file, src, ast: parseAst(src, { lang }), imports: new Map() };
      } catch {}
    }
    return null;
  };
  const load = (file) => {
    const m = parse(file);
    if (!m) return null;
    for (const st of m.ast.body) {
      if (st.type !== 'ImportDeclaration' || st.importKind === 'type') continue;
      for (const s of st.specifiers) m.imports.set(s.local.name, { spec: st.source.value, imported: s.type === 'ImportDefaultSpecifier' ? 'default' : s.type === 'ImportNamespaceSpecifier' ? '*' : (s.imported.name ?? s.imported.value) });
    }
    return m;
  };
  const specOf = (spec, from) => (spec.startsWith('.') ? resolve(spec, from) || path.resolve(path.dirname(from), spec) : spec);
  const added = new Set();
  const addImport = (m, name) => {
    const im = m.imports.get(name);
    const spec = JSON.stringify(specOf(im.spec, m.file));
    const line = im.imported === 'default' ? `import ${name} from ${spec};` : im.imported === '*' ? `import * as ${name} from ${spec};` : `import { ${im.imported === name ? name : `${im.imported} as ${name}`} } from ${spec};`;
    if (!added.has(line)) out.imports.push(line);
    added.add(line);
  };
  const jsxOf = (m, name) => {
    let fn = null;
    walk(m.ast, (n) => {
      if (fn) return false;
      if (n.type === 'FunctionDeclaration' && n.id?.name === name) fn = n;
      if (n.type === 'VariableDeclarator' && n.id?.name === name) fn = n.init;
      if (name === 'default' && n.type === 'ExportDefaultDeclaration') fn = n.declaration;
    });
    for (let i = 0; fn && i < 5; i++) {
      if (fn.type === 'Identifier') return m.imports.has(fn.name) ? { ref: fn.name } : jsxOf(m, fn.name);
      if (fn.type !== 'CallExpression') break;
      fn = fn.arguments.find((a) => /Function|Identifier|CallExpression/.test(a.type));
    }
    let tree = null;
    walk(fn, (n) => {
      if (/^JSX(Element|Fragment)$/.test(n.type)) {
        if (!tree || n.end - n.start > tree.end - tree.start) tree = n;
        return false;
      }
    });
    return tree && { tree };
  };
  const nameOf = (m, el) => (el.openingElement ? m.src.slice(el.openingElement.name.start, el.openingElement.name.end) : '');
  const usable = (m, el) => {
    const used = new Set();
    let ok = true;
    for (const a of el.openingElement.attributes) {
      if (a.type !== 'JSXAttribute') return null;
      if (!a.value || a.value.type === 'Literal') continue;
      walk(a.value, (n) => {
        if (n.type === 'MemberExpression' && !n.computed) {
          walk(n.object, (o) => void (o.type === 'Identifier' && used.add(o.name)));
          return false;
        }
        if (n.type === 'Property' && !n.computed) {
          walk(n.value, (o) => void (o.type === 'Identifier' && used.add(o.name)));
          return false;
        }
        if (/Function|JSXElement/.test(n.type)) ok = false;
        if (n.type === 'Identifier') used.add(n.name);
      });
    }
    return ok && [...used].every((u) => m.imports.has(u)) ? [...used] : null;
  };
  const visited = new Set();
  const follow = (m, name, depth) => {
    if (!m || depth > 4 || visited.has(m.file + name)) return;
    visited.add(m.file + name);
    const got = jsxOf(m, name);
    if (!got) return;
    if (got.ref) return into(m, got.ref, depth);
    let el = got.tree;
    while (el) {
      const tag = nameOf(m, el);
      const root = tag.split('.')[0];
      if (/Provider$/.test(tag) && !builtIn.test(tag) && m.imports.has(root)) {
        const uses = usable(m, el);
        if (uses) {
          out.from ||= m.file;
          [root, ...uses].forEach((n) => addImport(m, n));
          out.providers.push({ name: tag, open: m.src.slice(el.openingElement.start, el.openingElement.end).replace(/\s+/g, ' ').replace(/\s*\/>$/, '>') });
        } else out.left.push(tag);
      }
      if (tag === 'NavigationContainer') return;
      const kids = (el.children || []).filter((c) => /^JSX(Element|Fragment)$/.test(c.type));
      if (!kids.length) return root ? into(m, root, depth) : undefined;
      const text = (k) => m.src.slice(k.start, k.end);
      el = kids.find((k) => /Provider\b|<NavigationContainer/.test(text(k))) || kids.sort((a, b) => text(b).length - text(a).length)[0];
    }
  };
  const into = (m, name, depth) => {
    const im = m.imports.get(name);
    if (!im) return follow(m, name, depth + 1);
    const file = resolve(im.spec, m.file);
    if (file && /\.[jt]sx?$/.test(file)) follow(load(file), im.imported === '*' ? 'default' : im.imported, depth + 1);
  };
  const m = load(entry);
  if (!m) return null;
  for (const st of m.ast.body) {
    if (st.type === 'ImportDeclaration' && !st.specifiers.length && resolve(st.source.value, entry)) out.imports.push(`import ${JSON.stringify(specOf(st.source.value, entry))};`);
  }
  let start = null;
  walk(m.ast, (n) => {
    if (start || n.type !== 'CallExpression') return;
    const callee = m.src.slice(n.callee.start, n.callee.end);
    const arg = /registerComponent$/.test(callee) ? n.arguments[1] : /registerRootComponent$/.test(callee) ? n.arguments[0] : null;
    if (!arg) return;
    walk(arg, (x) => {
      if (start) return false;
      if (x.type === 'JSXOpeningElement' && x.name.type === 'JSXIdentifier') start = x.name.name;
      if (x.type === 'Identifier') start = x.name;
    });
  });
  follow(m, start && !m.imports.has(start) ? start : 'default', 0);
  if (start && m.imports.has(start)) into(m, start, 0);
  return out;
}

const unwrapped = /^(StrictMode|React\.StrictMode|\w*ErrorBoundary)$/;

// reactTree prints the JSX the entry renders, with the root component
// replaced by {node} and StrictMode and error boundaries left out.
function reactTree(ast, src, rootName) {
  let tree = null;
  walk(ast, (n) => {
    if (tree) return false;
    if (n.type === 'CallExpression' && n.callee?.type === 'MemberExpression' && n.callee.property?.name === 'render') {
      const arg = n.arguments[0];
      if (arg && (arg.type === 'JSXElement' || arg.type === 'JSXFragment')) tree = arg;
    }
  });
  if (!tree) return null;
  const nameOf = (el) => src.slice(el.openingElement.name.start, el.openingElement.name.end);
  let hasRoot = false;
  const print = (n) => {
    if (n.type === 'JSXText') return n.value.trim() ? n.value.trim() : '';
    if (n.type === 'JSXExpressionContainer') return src.slice(n.start, n.end);
    if (n.type === 'JSXFragment') return n.children.map(print).filter(Boolean).join('\n');
    if (n.type !== 'JSXElement') return src.slice(n.start, n.end);
    const name = nameOf(n);
    if (name === rootName || (!rootName && name === 'App')) {
      hasRoot = true;
      return '{node}';
    }
    const kids = n.children.map(print).filter(Boolean);
    if (unwrapped.test(name)) return kids.join('\n');
    const open = src.slice(n.openingElement.start, n.openingElement.end).replace(/\s+/g, ' ');
    if (!n.closingElement) return open;
    return `${open}\n${indent(kids.join('\n'), 2)}\n</${name}>`;
  };
  let out = print(tree);
  if (!hasRoot) return null;
  if (tree.type === 'JSXFragment' || out.split('\n').filter((l) => /^<\w/.test(l)).length > 1) out = `<>\n${indent(out, 2)}\n</>`;
  return out;
}

// vuePlugins collects the .use(...) calls the entry makes on its app.
function vuePlugins(ast, src) {
  const uses = [];
  walk(ast, (n) => {
    if (n.type === 'CallExpression' && n.callee?.type === 'MemberExpression' && n.callee.property?.name === 'use' && n.arguments.length) {
      uses.push(`app.use(${n.arguments.map((a) => src.slice(a.start, a.end)).join(', ')});`);
    }
  });
  return uses.length ? uses.reverse().join('\n') : null;
}
