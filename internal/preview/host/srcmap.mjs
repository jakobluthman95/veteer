// tagSources adds data-pv-src="file:line" to the plain HTML elements of a
// component's template or JSX, so the a11y check and the replay can point at
// source lines. Components are left alone: the attribute would fall through
// to their root element. Text is only inserted inside lines, so line numbers
// and stack traces stay right.
// With native, React Native's own elements are tagged too: they're the plain
// elements there.
export function tagSources({ code, rel, kind, parseAst, vueParse, native }) {
  const inserts = [];
  const lineAt = lineIndex(code);
  const attr = (offset) => ` data-pv-src="${rel}:${lineAt(offset)}"`;
  if (kind === 'vue') {
    if (!vueParse || /<template[^>]*\blang=["'](?!html)/.test(code)) return null;
    let ast;
    try {
      ast = vueParse(code, { parseMode: 'sfc' });
    } catch {
      return null;
    }
    const template = ast.children.find((c) => c.type === 1 && c.tag === 'template');
    if (!template) return null;
    const visit = (n) => {
      if (n.type !== 1) return;
      if (n.tagType === 0 && !n.props.some((p) => p.name === 'data-pv-src')) {
        const at = n.loc.start.offset + 1 + n.tag.length;
        if (code.slice(n.loc.start.offset, at) === '<' + n.tag) inserts.push([at, attr(n.loc.start.offset)]);
      }
      if (n.props.some((p) => p.type === 7 && p.name === 'pre')) return;
      (n.children || []).forEach(visit);
    };
    (template.children || []).forEach(visit);
  } else if (kind === 'jsx') {
    if (!parseAst) return null;
    let ast;
    try {
      ast = parseAst(code, { lang: 'tsx' });
    } catch {
      try {
        ast = parseAst(code, { lang: 'jsx' });
      } catch {
        return null;
      }
    }
    const own = native ? nativeNames(ast) : null;
    const plain = (name) => {
      if (name.type === 'JSXIdentifier') return own ? own.has(name.name) : /^[a-z]/.test(name.name);
      return !!own && name.type === 'JSXMemberExpression' && own.has(`${name.object.name}.${name.property.name}`);
    };
    const walk = (n) => {
      if (!n || typeof n !== 'object') return;
      if (n.type === 'JSXOpeningElement' && plain(n.name)) {
        if (!n.attributes.some((a) => a.type === 'JSXAttribute' && a.name?.name === 'data-pv-src')) inserts.push([n.name.end, attr(n.start)]);
      }
      for (const k in n) {
        const v = n[k];
        if (Array.isArray(v)) v.forEach(walk);
        else if (v && typeof v === 'object' && typeof v.type === 'string') walk(v);
      }
    };
    walk(ast);
  }
  if (!inserts.length) return null;
  inserts.sort((a, b) => b[0] - a[0]);
  let out = code;
  for (const [at, text] of inserts) out = out.slice(0, at) + text + out.slice(at);
  return out;
}

const nativeElements = new Set(['View', 'Text', 'TextInput', 'Image', 'ImageBackground', 'Pressable', 'TouchableOpacity', 'TouchableHighlight', 'TouchableWithoutFeedback', 'TouchableNativeFeedback', 'Switch', 'ScrollView', 'SafeAreaView', 'KeyboardAvoidingView', 'ActivityIndicator']);

function nativeNames(ast) {
  const out = new Set();
  for (const st of ast.body) {
    if (st.type !== 'ImportDeclaration' || !/^react-native(-reanimated)?$/.test(st.source.value)) continue;
    for (const s of st.specifiers) {
      const name = s.type === 'ImportSpecifier' ? (s.imported.name ?? s.imported.value) : '';
      if (st.source.value === 'react-native' && nativeElements.has(name)) out.add(s.local.name);
      if (name === 'Animated' || s.type === 'ImportDefaultSpecifier') for (const n of ['View', 'Text', 'Image']) out.add(`${s.local.name}.${n}`);
    }
  }
  return out;
}

function lineIndex(code) {
  const starts = [0];
  for (let i = 0; i < code.length; i++) if (code.charCodeAt(i) === 10) starts.push(i + 1);
  return (offset) => {
    let lo = 0;
    let hi = starts.length - 1;
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1;
      if (starts[mid] <= offset) lo = mid;
      else hi = mid - 1;
    }
    return lo + 1;
  };
}
