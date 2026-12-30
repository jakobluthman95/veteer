// Finds the variables that source code reads from its environment, by name,
// so a preview can ask for the ones that aren't set.
const own = new Set(['NODE_ENV', 'MODE', 'DEV', 'PROD', 'SSR', 'CI', 'TEST', 'VITEST', 'JEST_WORKER_ID', 'EXPO_OS', 'APP_MANIFEST']);
const plain = /^[A-Z][A-Z0-9_]+$/;

const direct = /\b(?:process\??\.env|import\.meta\.env)(?:\??\.([A-Za-z_]\w*)|\??\.?\[\s*(['"])(\w+)\2\s*\])/g;
const taken = /\{([^{}]*)\}\s*=\s*(?:process\.env|import\.meta\.env)\b(?!\s*[.[?])/g;

// envNames lists the variables that code reads from process.env and
// import.meta.env.
export function envNames(code) {
  const out = new Set();
  for (const m of code.matchAll(direct)) out.add(m[1] || m[3]);
  for (const m of code.matchAll(taken)) {
    for (const part of m[1].split(',')) {
      const name = part.trim().split(/[\s:=]/)[0];
      if (name) out.add(name);
    }
  }
  return [...out].filter((n) => plain.test(n) && !own.has(n));
}

const value = String.raw`(?:(['"])([\w./:-]{1,40})\2|([A-Z]\w*)\.([A-Za-z_]\w*))`;
const compared = new RegExp(String.raw`\b([A-Z][A-Z0-9_]+)\s*(?:===?|!==?)\s*${value}`, 'g');
const fallback = new RegExp(String.raw`\b([A-Z][A-Z0-9_]+)(?:\s+as\s+\w+)?\s*\)?\s*(?:\|\||\?\?)\s*${value}`, 'g');
const cast = /\b([A-Z][A-Z0-9_]+)\s+as\s+([A-Z]\w*)/g;
const switched = /\bswitch\s*\(\s*(?:[\w.]+\.)?([A-Z][A-Z0-9_]+)(?:\s+as\s+\w+)?\s*\)\s*\{/g;
const cases = new RegExp(String.raw`(\bcase)\s+${value}\s*:`, 'g');
const enums = /\benum\s+([A-Z]\w*)\s*\{([^}]*)\}/g;
const members = /([A-Za-z_]\w*)\s*=\s*(['"])([^'"]{1,40})\2/g;

function block(code, from) {
  let depth = 1;
  for (let i = from; i < code.length; i++) {
    if (code[i] === '{') depth++;
    else if (code[i] === '}' && --depth === 0) return code.slice(from, i);
  }
  return code.slice(from);
}

// envHints are the values that code expects a variable to have, to suggest:
// what it falls back to ("first"), the cases it switches between and what it's
// compared with, as texts or members of an enum, and the enums it's read as.
export function envHints(code) {
  const out = { first: {}, cases: {}, values: {}, types: {} };
  const add = (list, name, v) => {
    if (own.has(name)) return;
    list[name] ??= [];
    if (!list[name].includes(v)) list[name].push(v);
  };
  const take = (list, name, [text, type, member]) => add(list, name, text ?? `${type}.${member}`);
  for (const m of code.matchAll(fallback)) take(out.first, m[1], [m[3], m[4], m[5]]);
  for (const m of code.matchAll(compared)) take(out.values, m[1], [m[3], m[4], m[5]]);
  for (const m of code.matchAll(switched)) {
    for (const c of block(code, m.index + m[0].length).matchAll(cases)) take(out.cases, m[1], [c[3], c[4], c[5]]);
  }
  for (const m of code.matchAll(cast)) add(out.types, m[1], m[2]);
  return out;
}

// textEnums are the enums a file declares, with their texts.
export function textEnums(code) {
  const out = {};
  for (const [, name, body] of code.matchAll(enums)) {
    const list = Object.fromEntries([...body.matchAll(members)].map((m) => [m[1], m[3]]));
    if (Object.keys(list).length) out[name] = list;
  }
  return out;
}

const reads = /\bprocess\??\.env\b|\bimport\.meta\.env\b|['"](?:react-native-config|@env)['"]|\b(?:[Cc]onfig|env|ENV)\.[A-Z][A-Z0-9_]+\b/;
const meta = /\bimport\.meta\.env\b(?!\s*\??\.\s*(?:DEV|PROD|MODE|SSR|BASE_URL)\b)/g;

// watchEnv makes a source file tell the page which variables it reads.
export function watchEnv(code, { vue = false, native = false } = {}) {
  const read = reads.test(code);
  const out = native || !read ? code : code.replace(meta, 'globalThis.__pvMeta(import.meta.env)');
  if (vue) return out;
  const use = {};
  if (read) {
    const names = native ? envNames(code) : [];
    if (names.length) use.names = names;
    for (const [k, v] of Object.entries(envHints(code))) if (Object.keys(v).length) use[k] = v;
  }
  const declared = textEnums(code);
  if (Object.keys(declared).length) use.enums = declared;
  if (!Object.keys(use).length) return out;
  // First in the file, so it counts even if the rest fails, but a comment
  // that sets how JSX is built has to stay first.
  const call = `globalThis.__pvEnvUse?.(${JSON.stringify(use)});`;
  return /@jsx/.test(out) ? `${out}\n;${call}` : call + out;
}
