export type Palette = Record<(typeof tokens)[number], string>;
export type Appearance = { theme: string; design: string; font: string };

const tokens = [
  "background", "foreground", "card", "primary", "onPrimary", "muted",
  "mutedText", "accent", "border", "input", "sidebar", "sidebarAccent",
  "link", "success", "warning", "danger", "highlight",
] as const;

function palette(colors: string): Palette {
  return Object.fromEntries(colors.split(" ").map((c, i) => [tokens[i], c])) as Palette;
}

export const themes = [
  {
    id: "original",
    name: "Original",
    about: "Warm paper with a clear blue",
    light: palette(
      "#FEFAF4 #2B2118 #FFFFFF #005AED #FFFFFF #F5EDE1 " +
      "#6E5D4E #F3E7D6 #EADCC9 #E2D2BC #F8F1E7 #EFE3D2 " +
      "#005AED #487026 #895C00 #C02D00 #B87A2E",
    ),
    dark: palette(
      "#17130F #F3EBDF #1F1A15 #005AED #FFFFFF #241E18 " +
      "#A89886 #2A2119 #2E2620 #3A3028 #120F0C #241E18 " +
      "#5C9BFF #8DB86A #FFC700 #FF7A52 #E0A85A",
    ),
  },
  {
    id: "fjord",
    name: "Fjord",
    about: "Cool gray-blue with deep teal",
    light: palette(
      "#F6FAFB #12262E #FFFFFF #0B6478 #FFFFFF #E6EFF2 " +
      "#48616B #DAE8EC #CDDDE2 #B9CED5 #EBF3F5 #D6E5EA " +
      "#0B6478 #2C6E49 #835600 #B3261E #2F8FA3",
    ),
    dark: palette(
      "#0D181D #DDEBEF #13222A #5CC4D6 #06222A #182A33 " +
      "#8FAAB4 #1D333D #213740 #2C4752 #091216 #182A33 " +
      "#6FCFE0 #7CC79A #F0C04A #FF8A80 #5CC4D6",
    ),
  },
  {
    id: "juniper",
    name: "Juniper",
    about: "Soft greens on pale lichen",
    light: palette(
      "#F8FAF3 #1E2A1C #FFFFFF #2F6238 #FFFFFF #EAF0E0 " +
      "#536150 #DFE8D2 #D3DEC5 #C1CFB1 #F0F4E8 #DCE6CE " +
      "#2F6238 #2F6B2F #805800 #B02A1C #8A9A2B",
    ),
    dark: palette(
      "#10160F #E4ECDC #172016 #9CCB86 #12200E #1D281B " +
      "#9BAB93 #253322 #273424 #354531 #0B100A #1D281B " +
      "#A9D694 #9CCB86 #EDC55A #FF8F78 #C6CC5A",
    ),
  },
  {
    id: "heather",
    name: "Heather",
    about: "Muted purple with a golden highlight",
    light: palette(
      "#FBF8FC #2A1F30 #FFFFFF #74408F #FFFFFF #F1EAF4 " +
      "#665770 #EADFEF #E0D3E6 #D0BFD9 #F5EFF7 #E7DAED " +
      "#74408F #376A3B #865300 #B8243F #C08A1E",
    ),
    dark: palette(
      "#171219 #EEE5F1 #201923 #C79BE0 #26122F #281F2C " +
      "#AC9BB4 #33273A #33283A #46374E #110D13 #281F2C " +
      "#D0A9E6 #93C78D #F2C14E #FF8C9A #E3B552",
    ),
  },
  {
    id: "rosewood",
    name: "Rosewood",
    about: "Dusty rose and deep wine red",
    light: palette(
      "#FDF8F7 #2F1B1E #FFFFFF #98304C #FFFFFF #F6EAE8 " +
      "#725559 #F1DFDD #E8D2D0 #DABDBB #F9F0EE #EFDBD9 " +
      "#98304C #446B2C #865200 #B5280F #C4714A",
    ),
    dark: palette(
      "#1A1112 #F5E6E4 #241819 #F09AAC #36101A #2C1E20 " +
      "#B99B9D #382628 #392729 #4D3638 #130C0D #2C1E20 " +
      "#F5A8B8 #A3C47F #F5C255 #FF8566 #E39A70",
    ),
  },
  {
    id: "graphite",
    name: "Graphite",
    about: "Plain grays, only status colors stand out",
    light: palette(
      "#FAFAFA #1B1B1C #FFFFFF #262628 #FFFFFF #EFEFF0 " +
      "#5C5C61 #E6E6E8 #DEDEE0 #CBCBCF #F3F3F4 #E3E3E5 " +
      "#1F5FBF #2B6E3F #805800 #BE2A1E #7A7A82",
    ),
    dark: palette(
      "#131314 #EDEDEE #1B1B1D #EDEDEE #161617 #232325 " +
      "#A0A0A6 #2C2C2F #2D2D30 #3D3D41 #0D0D0E #232325 " +
      "#8AB4F8 #85C795 #EBC050 #FF8A7A #A9A9B2",
    ),
  },
  {
    id: "beacon",
    name: "Beacon",
    about: "High contrast with vivid accents",
    light: palette(
      "#FFFFFF #000000 #FFFFFF #0033B8 #FFFFFF #F0F0F0 " +
      "#333333 #DCE6FF #595959 #404040 #FFFFFF #DCE6FF " +
      "#0033B8 #004D1A #5C3A00 #990000 #B35900",
    ),
    dark: palette(
      "#000000 #FFFFFF #0A0A0A #FFE14D #000000 #1A1A1A " +
      "#D9D9D9 #333000 #A6A6A6 #BFBFBF #000000 #333000 " +
      "#8CC8FF #7CFF9B #FFE14D #FF9E94 #FFB84D",
    ),
  },
  {
    id: "marmalade",
    name: "Marmalade",
    about: "Apricot with burnt orange",
    light: palette(
      "#FFF9F2 #33200F #FFFFFF #A64200 #FFFFFF #FDEBD8 " +
      "#75563A #FBE0C4 #F2D3B3 #E3BD96 #FEF1E3 #FADDBF " +
      "#A64200 #3F6A1F #7D5200 #B3201A #F08A24",
    ),
    dark: palette(
      "#1C130B #FBEBDA #271B11 #FFA45C #331700 #32241A " +
      "#C2A58A #402C1C #43301F #594029 #150E08 #32241A " +
      "#FFB477 #A6C878 #F7C948 #FF8B7B #FFA02E",
    ),
  },
  {
    id: "blueprint",
    name: "Blueprint",
    about: "Drafting blue, deep blue when dark",
    light: palette(
      "#FFFFFF #0B2545 #FFFFFF #0A4C9A #FFFFFF #EAF2FB " +
      "#46607E #D9E8F8 #C3D8EE #A5C3E2 #F2F7FD #D6E6F7 " +
      "#0A4C9A #1F6A45 #7A5400 #B0251F #2F9BE0",
    ),
    dark: palette(
      "#0B2A4F #F0F7FF #103460 #A9DBFF #06203D #163C6B " +
      "#B4CCE6 #1D4678 #2D5688 #41699B #08223F #163C6B " +
      "#A9DBFF #92E0AE #FFD566 #FFB0A6 #63C1FF",
    ),
  },
  {
    id: "citron",
    name: "Citron",
    about: "Black and white with sharp yellow-green",
    light: palette(
      "#FFFFFF #14150F #FFFFFF #1D1F14 #FFFFFF #F2F3EA " +
      "#575A48 #ECEFD2 #DFE1D0 #C6C9B2 #F8F9F2 #E9EDC8 " +
      "#4A5A00 #2D6A2F #7A5400 #B3261E #B9D400",
    ),
    dark: palette(
      "#11120D #F4F6E8 #1A1C14 #D7F13A #1B1F00 #23261B " +
      "#A9AD97 #2E3222 #2F3325 #434836 #0B0C08 #262A1C " +
      "#D7F13A #8FD08A #FFCB52 #FF8F80 #D7F13A",
    ),
  },
  {
    id: "blossom",
    name: "Blossom",
    about: "Clear pink and magenta",
    light: palette(
      "#FFFAFC #331426 #FFFFFF #B01267 #FFFFFF #FCEAF3 " +
      "#7A5068 #F9DBEA #F2CDE0 #E3B0CB #FDF1F7 #F8D8E8 " +
      "#B01267 #2E6B45 #805000 #B3261E #F26BB0",
    ),
    dark: palette(
      "#1D0F18 #FCE8F3 #291622 #FF8CC6 #3A0522 #331C2B " +
      "#C6A0B5 #422439 #44283A #5C384F #150A11 #331C2B " +
      "#FF9FD0 #90CFA0 #F6C453 #FF9080 #FF6FB5",
    ),
  },
  {
    id: "cocoa",
    name: "Cocoa",
    about: "Milk-chocolate browns",
    light: palette(
      "#F9F4EF #2B1B12 #FFFDFB #6B3F26 #FFFFFF #EFE4DA " +
      "#6A5243 #E9DACC #DFCDBD #C9B19D #F3EAE1 #E6D5C5 " +
      "#7A4423 #416330 #764F00 #A82A17 #C98B4B",
    ),
    dark: palette(
      "#211610 #F4E7DB #2C1F17 #E0B48E #2A170B #38291F " +
      "#BFA692 #463327 #483529 #5F4838 #1A110C #38291F " +
      "#EBC29F #A9C98C #F2C660 #FF9A82 #D99A5B",
    ),
  },
];

export const designs = [
  { id: "classic", name: "Classic", about: "Rounded boxes and thin outlines" },
  { id: "folio", name: "Folio", about: "Square corners and ruled lines, like a printed page" },
  { id: "index-card", name: "Index card", about: "Stacked cards and buttons with an edge" },
  { id: "marker", name: "Marker", about: "Comment bubbles and highlighter" },
  { id: "pebble", name: "Pebble", about: "Soft fills and round shapes" },
];

const mono = 'ui-monospace, "SF Mono", Menlo, monospace';

export const fonts = [
  { id: "geist", name: "Geist", about: "New York for headings", heading: '"New York", ui-serif, Georgia, serif', sans: '"Geist Variable", sans-serif', mono },
  { id: "source", name: "Source", about: "Source Serif for headings", heading: '"Source Serif 4 Variable", Georgia, serif', sans: '"Source Sans 3 Variable", sans-serif', mono: `"Source Code Pro Variable", ${mono}` },
  { id: "plex", name: "IBM Plex", about: "Zilla Slab for headings", heading: '"Zilla Slab", Rockwell, serif', sans: '"IBM Plex Sans Variable", sans-serif', mono: `"IBM Plex Mono", ${mono}` },
  { id: "instrument", name: "Instrument Sans", about: "Familjen Grotesk for headings", heading: '"Familjen Grotesk Variable", sans-serif', sans: '"Instrument Sans Variable", sans-serif', mono: `"JetBrains Mono Variable", ${mono}` },
  { id: "figtree", name: "Figtree", about: "The same font everywhere", heading: '"Figtree Variable", sans-serif', sans: '"Figtree Variable", sans-serif', mono: `"DM Mono", ${mono}` },
];

export const defaultAppearance: Appearance = { theme: themes[0].id, design: designs[0].id, font: fonts[0].id };

export function parseAppearance(raw: string | null): Appearance {
  let saved: Partial<Appearance> = {};
  try {
    const v = JSON.parse(raw ?? "{}");
    if (v && typeof v === "object") saved = v;
  } catch {}
  const pick = (list: { id: string }[], id: unknown) => (list.find((x) => x.id === id) ?? list[0]).id;
  return { theme: pick(themes, saved.theme), design: pick(designs, saved.design), font: pick(fonts, saved.font) };
}

export function mix(a: string, b: string, share: number): string {
  const part = (h: string, i: number) => parseInt(h.slice(i, i + 2), 16);
  return "#" + [1, 3, 5].map((i) => Math.round(part(a, i) * share + part(b, i) * (1 - share)).toString(16).padStart(2, "0")).join("").toUpperCase();
}

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5]
    .map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function contrast(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

function visibleOn(color: string, p: Palette): string {
  let share = 1;
  while (share > 0 && contrast(mix(color, p.foreground, share), p.background) < 3.1) share -= 0.05;
  return mix(color, p.foreground, share);
}

export function themeVars(p: Palette): Record<string, string> {
  return {
    background: p.background,
    foreground: p.foreground,
    card: p.card,
    "card-foreground": p.foreground,
    popover: p.card,
    "popover-foreground": p.foreground,
    primary: p.primary,
    "primary-foreground": p.onPrimary,
    secondary: p.accent,
    "secondary-foreground": p.foreground,
    muted: p.muted,
    "muted-foreground": p.mutedText,
    accent: p.accent,
    "accent-foreground": p.foreground,
    destructive: p.danger,
    border: p.border,
    input: p.input,
    ring: p.link,
    "chart-1": p.link,
    "chart-2": visibleOn(p.highlight, p),
    "chart-3": p.success,
    "chart-4": p.mutedText,
    "chart-5": p.danger,
    sidebar: p.sidebar,
    "sidebar-foreground": p.foreground,
    "sidebar-primary": p.primary,
    "sidebar-primary-foreground": p.onPrimary,
    "sidebar-accent": p.sidebarAccent,
    "sidebar-accent-foreground": p.foreground,
    "sidebar-border": p.border,
    "sidebar-ring": p.link,
    link: p.link,
    success: p.success,
    warning: p.warning,
    danger: p.danger,
    info: p.link,
    highlight: visibleOn(p.highlight, p),
    marker: p.highlight,
    "diff-add": p.success,
    "diff-remove": p.danger,
    "diff-add-bg": mix(p.success, p.background, 0.1),
    "diff-remove-bg": mix(p.danger, p.background, 0.1),
    "code-comment": p.mutedText,
    "code-string": p.success,
    "code-keyword": p.warning,
    "code-number": p.foreground,
    "code-type": p.link,
    "code-function": mix(p.link, p.foreground, 0.5),
    "code-attribute": mix(p.warning, p.foreground, 0.6),
  };
}

const block = (selector: string, vars: Record<string, string>) =>
  `${selector} {${Object.entries(vars).map(([k, v]) => `--${k}: ${v};`).join("")}}`;

export function appearanceCss(a: Appearance): string {
  const out: string[] = [];
  const theme = themes.find((t) => t.id === a.theme);
  if (theme && theme !== themes[0]) {
    out.push(block(":root[data-palette]", themeVars(theme.light)), block(":root[data-palette].dark", themeVars(theme.dark)));
  }
  const font = fonts.find((f) => f.id === a.font);
  if (font && font !== fonts[0]) {
    out.push(block(":root[data-font]", { "app-font-heading": font.heading, "app-font-sans": font.sans, "app-font-mono": font.mono }));
  }
  return out.join("\n");
}
