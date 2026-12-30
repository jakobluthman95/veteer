const React = require("react");

const seen = new Map();
const words = (s) => s.replace(/^@[^/]+\//, "").split(/[^A-Za-z0-9]+/).filter(Boolean);
const componentName = (s) => words(s).map((w) => w[0].toUpperCase() + w.slice(1)).join("");
const plain = (v) => !!v && typeof v === "object" && (Object.getPrototypeOf(v) === Object.prototype || Object.getPrototypeOf(v) === null);
const used = (pkg) => typeof window !== "undefined" && window.__pvStandIn && window.__pvStandIn(pkg);
// React calls a component with its props and one more argument.
const rendersWith = (args) => args.length === 2 && plain(args[0]) && (args[1] === undefined || plain(args[1]));

function flat(style) {
  return Array.isArray(style) ? Object.assign({}, ...style.map(flat)) : plain(style) ? style : {};
}

function box(pkg, label, props) {
  used(pkg);
  const { width, height, flex, aspectRatio, borderRadius, margin, marginTop, marginBottom, alignSelf } = flat(props.style);
  const nested = typeof props.children === "function" ? null : props.children;
  if (nested && /Provider$|^Gesture|Root/.test(label)) return nested;
  return React.createElement(
    "div",
    {
      "data-pv-standin": pkg,
      style: {
        width, height, aspectRatio, borderRadius, margin, marginTop, marginBottom, alignSelf, flex,
        boxSizing: "border-box", minHeight: 44, minWidth: 44, display: "flex", flexDirection: "column", alignItems: "stretch", justifyContent: "center",
        border: "1px dashed #6b7280", background: "repeating-linear-gradient(45deg,#f3f4f6 0 8px,#e5e7eb 8px 16px)", color: "#374151", font: "12px/1.4 system-ui,sans-serif", overflow: "hidden",
      },
    },
    React.createElement("span", { key: "l", style: { padding: 6, textAlign: "center", background: "#f9fafb", alignSelf: "center", borderRadius: 4 } }, label),
    nested,
  );
}

function standIn(pkg, path, last, resolved) {
  const id = pkg + "\0" + path + "\0" + (resolved ? 1 : 0);
  if (seen.has(id)) return seen.get(id);
  const component = path === "" || /^[A-Z][a-z0-9]/.test(last);
  const label = path === "" ? componentName(pkg) : last;
  const own = new Map();
  const proxy = new Proxy(function () {}, {
    get(target, k) {
      if (own.has(k)) return own.get(k);
      if (k === "prototype") return target.prototype;
      if (k === "__esModule") return true;
      if (k === "__vtrStandIn") return pkg;
      if (k === "default") return standIn(pkg, path, last, resolved);
      if (k === "displayName" || k === "name") return label;
      if (k === "length") return 0;
      if (k === "toString" || k === "toLocaleString" || k === "valueOf" || k === Symbol.toPrimitive) return () => "";
      if (k === "toJSON") return () => undefined;
      if (k === Symbol.iterator) {
        return function* () {
          for (let i = 0; i < 3; i++) yield standIn(pkg, path + "[]", "", true);
        };
      }
      if (typeof k === "symbol" || k === "$$typeof" || k === "then" && (resolved || !/\(\)$/.test(path))) return undefined;
      if (k === "then") return (ok) => Promise.resolve(standIn(pkg, path, last, true)).then(ok);
      if (/^(contextTypes|contextType|childContextTypes|defaultProps|propTypes|getDerivedStateFromProps|getDerivedStateFromError)$/.test(k)) return undefined;
      return standIn(pkg, path ? path + "." + k : k, k, false);
    },
    set(_, k, v) {
      own.set(k, v);
      return true;
    },
    apply(_, __, args) {
      if (component && rendersWith(args)) return box(pkg, label, args[0]);
      if (/^use[A-Z]/.test(last)) used(pkg);
      if (/^(is|has|can|should|supports|was)([A-Z]|$)/.test(last)) return false;
      if ((/^(with|wrap)([A-Z]|$)/.test(last) || /Component$/.test(last)) && typeof args[0] === "function") return args[0];
      return standIn(pkg, path + "()", last, false);
    },
    construct() {
      return standIn(pkg, path + "()", last, true);
    },
  });
  seen.set(id, proxy);
  return proxy;
}

exports.make = (pkg) => standIn(pkg, "", "", false);
exports.component = (pkg, name) => (props) => box(pkg, name, props);
