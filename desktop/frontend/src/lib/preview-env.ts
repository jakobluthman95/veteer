// The variables a preview runs with. Values that look secret are never
// saved: they live in the open preview only.
export type SavedEnv = {
  values: Record<string, string>;
  // samples are made-up values.
  samples: Record<string, string>;
  // skipped are the variables the user left empty, so they aren't asked for again.
  skipped: string[];
  // auto: the user chose sample values, so later variables get one too.
  auto?: boolean;
};

// EnvOptions are the values the code expects, and one that always works.
export type EnvOptions = Record<string, { values: string[]; sample?: string }>;

export const noEnv: SavedEnv = { values: {}, samples: {}, skipped: [] };

// mergeOptions adds what one version of the component expects to what the
// other does.
export function mergeOptions(a: EnvOptions, b: EnvOptions): EnvOptions {
  const out = { ...a };
  for (const [n, o] of Object.entries(b)) {
    out[n] = { values: [...new Set([...(a[n]?.values ?? []), ...o.values])], sample: a[n]?.sample ?? o.sample };
  }
  return out;
}

const secretName =
  /(^|_)((API|APP|ACCESS|PRIVATE|SIGNING|ENCRYPTION|LICENSE)?KEYS?|\w*TOKENS?|\w*SECRETS?|\w*PASS(WORD|PHRASE|WD)?|PWD|CREDENTIALS?|PRIVATE|SALT|DSN|CERT(IFICATE)?|SIGNATURE|WEBHOOK|COOKIE|AUTH)(_|$)/i;
const secretValue = /:\/\/[^/\s]*:[^/\s]*@|^(sk|pk|rk|gh[a-z]|github_pat|glpat|xox[a-z]|AKIA|AIza|eyJ)[\w-]{8,}|-----BEGIN/;

export const looksSecret = (name: string, value = "") => secretName.test(name) || secretValue.test(value);

export function sampleFor(name: string, expected?: string): string {
  if (expected) return expected;
  if (looksSecret(name)) return "sample";
  if (/(^|_)(E2E|DEBUG|IS|HAS|USE|ENABLED?|DISABLED?)(_|$)/.test(name)) return "";
  if (/(^|_)(URL|URI|ENDPOINT|ORIGIN)(_|$)/.test(name)) return "https://example.com";
  if (/(^|_)(HOST|DOMAIN)(_|$)/.test(name)) return "example.com";
  if (/(^|_)(PORT|TIMEOUT|LIMIT|COUNT|SIZE|MS)(_|$)/.test(name)) return "1000";
  return "sample";
}

// envOf is what the preview gets.
export const envOf = (saved: SavedEnv, secrets: Record<string, string>): Record<string, string> => ({ ...saved.samples, ...saved.values, ...secrets });

// toAsk are the variables the component reads that the user hasn't decided on.
export const toAsk = (missing: string[], saved: SavedEnv, env: Record<string, string>) =>
  missing.filter((n) => env[n] === undefined && !saved.skipped.includes(n));

// decide takes what the user typed for the variables that were shown.
// Empty ones get a sample value, or are left unset.
export function decide(saved: SavedEnv, typed: Record<string, string>, shown: string[], samples: boolean, options: EnvOptions = {}) {
  const next: SavedEnv = {
    values: { ...saved.values },
    samples: { ...saved.samples },
    skipped: saved.skipped.filter((n) => !shown.includes(n)),
    ...(samples && { auto: true }),
  };
  const secrets: Record<string, string> = {};
  for (const n of shown) {
    delete next.values[n];
    delete next.samples[n];
    const value = typed[n] ?? "";
    if (value !== "") {
      if (looksSecret(n, value)) secrets[n] = value;
      else next.values[n] = value;
    } else if (samples || n in saved.samples) next.samples[n] = saved.samples[n] ?? sampleFor(n, options[n]?.sample);
    else next.skipped.push(n);
  }
  return { saved: next, secrets };
}

const storeKey = (app: string) => `dgm-pv-env:${app}`;

export function loadEnv(app: string): SavedEnv {
  if (!app) return noEnv;
  try {
    const got = JSON.parse(localStorage.getItem(storeKey(app)) ?? "null");
    return got ? { ...noEnv, ...got } : noEnv;
  } catch {
    return noEnv;
  }
}

export function saveEnv(app: string, saved: SavedEnv) {
  if (!app) return;
  if (!Object.keys(saved.values).length && !Object.keys(saved.samples).length && !saved.skipped.length) localStorage.removeItem(storeKey(app));
  else localStorage.setItem(storeKey(app), JSON.stringify(saved));
}

// hideValues replaces the values the user typed with their variables' names,
// for text that an agent may get.
export function hideValues(text: string, saved: SavedEnv, secrets: Record<string, string>): string {
  const typed = Object.entries({ ...saved.values, ...secrets })
    .filter(([n, v]) => v.length >= (n in secrets ? 1 : 4) && !/^(true|false)$/i.test(v))
    .sort((a, b) => b[1].length - a[1].length);
  if (!typed.length) return text;
  const names = new Map(typed.map(([n, v]) => [v, n]));
  const any = new RegExp(typed.map(([, v]) => v.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|"), "g");
  return text.replace(any, (v) => `<${names.get(v)}>`);
}
