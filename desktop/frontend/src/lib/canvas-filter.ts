/** Changes red, green and blue, each from 0 to 1. */
type ColourChange = (r: number, g: number, b: number) => [number, number, number];

const clamp = (v: number) => Math.min(1, Math.max(0, v));

const matrix =
  (m: number[]): ColourChange =>
  (r, g, b) => [clamp(m[0] * r + m[1] * g + m[2] * b), clamp(m[3] * r + m[4] * g + m[5] * b), clamp(m[6] * r + m[7] * g + m[8] * b)];

const steps: Record<string, (amount: number) => ColourChange> = {
  invert: (a) => (r, g, b) => [a + r * (1 - 2 * a), a + g * (1 - 2 * a), a + b * (1 - 2 * a)],
  saturate: (s) =>
    matrix([0.213 + 0.787 * s, 0.715 - 0.715 * s, 0.072 - 0.072 * s, 0.213 - 0.213 * s, 0.715 + 0.285 * s, 0.072 - 0.072 * s, 0.213 - 0.213 * s, 0.715 - 0.715 * s, 0.072 + 0.928 * s]),
  "hue-rotate": (degrees) => {
    const c = Math.cos((degrees * Math.PI) / 180);
    const s = Math.sin((degrees * Math.PI) / 180);
    return matrix([
      0.213 + 0.787 * c - 0.213 * s, 0.715 - 0.715 * c - 0.715 * s, 0.072 - 0.072 * c + 0.928 * s,
      0.213 - 0.213 * c + 0.143 * s, 0.715 + 0.285 * c + 0.14 * s, 0.072 - 0.072 * c - 0.283 * s,
      0.213 - 0.213 * c - 0.787 * s, 0.715 - 0.715 * c + 0.715 * s, 0.072 + 0.928 * c + 0.072 * s,
    ]);
  },
};

/** What a CSS filter does to a colour, or null for "none" and filters it doesn't know. */
export function colourChange(filter: string): ColourChange | null {
  const list = [...filter.matchAll(/([a-z-]+)\(([\d.]+)(%|deg)?\)/g)].map(([, name, n, unit]) => steps[name]?.(unit === "%" ? Number(n) / 100 : Number(n)));
  if (!list.length || list.some((s) => !s)) return null;
  return (r, g, b) => list.reduce<[number, number, number]>((c, step) => step!(...c), [r, g, b]);
}

const toHex = (parts: number[]) => `#${parts.map((v) => v.toString(16).padStart(2, "0")).join("")}`;

/** Changes a colour the way a canvas writes it: #rrggbb or rgba(r, g, b, a). */
export function changeColour(colour: string, change: ColourChange): string {
  const hex = /^#(..)(..)(..)$/.exec(colour);
  const parts = hex ? hex.slice(1).map((v) => parseInt(v, 16)) : (colour.match(/[\d.]+/g) ?? []).map(Number);
  if (parts.length < 3) return colour;
  const [r, g, b] = change(parts[0] / 255, parts[1] / 255, parts[2] / 255).map((v) => Math.round(v * 255));
  return parts.length < 4 ? toHex([r, g, b]) : `rgba(${r}, ${g}, ${b}, ${parts[3]})`;
}

export function changePixels(data: Uint8ClampedArray, change: ColourChange) {
  let from = -1;
  let to: [number, number, number] = [0, 0, 0];
  for (let i = 0; i < data.length; i += 4) {
    if (!data[i + 3]) continue;
    const colour = (data[i] << 16) | (data[i + 1] << 8) | data[i + 2];
    if (colour !== from) {
      from = colour;
      to = change(data[i] / 255, data[i + 1] / 255, data[i + 2] / 255);
    }
    data[i] = to[0] * 255;
    data[i + 1] = to[1] * 255;
    data[i + 2] = to[2] * 255;
  }
}

function changedPicture(source: CanvasImageSource, width: number, height: number, change: ColourChange) {
  const canvas = document.createElement("canvas");
  canvas.width = Math.ceil(width);
  canvas.height = Math.ceil(height);
  const c = canvas.getContext("2d", { willReadFrequently: true })!;
  c.drawImage(source, 0, 0, canvas.width, canvas.height);
  const pixels = c.getImageData(0, 0, canvas.width, canvas.height);
  changePixels(pixels.data, change);
  c.putImageData(pixels, 0, 0);
  return canvas;
}

/** The colours used on dark boards, by what they were drawn as. */
const drawnAs = new Map<string, string>();
const turn = steps["hue-rotate"](180);

/** The colour that looks like this one on a dark board, for picking a colour from it. */
export function colourBeforeDark(r: number, g: number, b: number): string {
  const used = drawnAs.get(toHex([r, g, b]));
  if (used) return used;
  return toHex(turn(r / 255, g / 255, b / 255).map((v) => Math.round(clamp((0.93 - v) / 0.86) * 255)));
}

/** Makes one canvas draw with its filter. */
function drawWithFilter(ctx: CanvasRenderingContext2D) {
  const own = CanvasRenderingContext2D.prototype;
  const stack: string[] = [];
  let filter = "none";
  let change: ColourChange | null = null;
  const set = (value: string) => {
    filter = value;
    change = colourChange(value);
  };
  const coloured =
    <A extends unknown[]>(property: "fillStyle" | "strokeStyle", draw: (...args: A) => void) =>
    (...args: A) => {
      const colour = ctx[property];
      if (!change || typeof colour !== "string") return draw.apply(ctx, args);
      const changed = changeColour(colour, change);
      if (colour.startsWith("#")) drawnAs.set(changed, colour);
      ctx[property] = changed;
      draw.apply(ctx, args);
      ctx[property] = colour;
    };
  Object.defineProperty(ctx, "filter", { configurable: true, get: () => filter, set });
  Object.assign(ctx, {
    save() {
      stack.push(filter);
      own.save.call(ctx);
    },
    restore() {
      set(stack.pop() ?? "none");
      own.restore.call(ctx);
    },
    fill: coloured("fillStyle", own.fill as (...args: unknown[]) => void),
    fillRect: coloured("fillStyle", own.fillRect),
    fillText: coloured("fillStyle", own.fillText),
    stroke: coloured("strokeStyle", own.stroke as (...args: unknown[]) => void),
    strokeRect: coloured("strokeStyle", own.strokeRect),
    strokeText: coloured("strokeStyle", own.strokeText),
    drawImage(source: CanvasImageSource, ...at: number[]) {
      const draw = own.drawImage as (...args: unknown[]) => void;
      if (!change || !(source instanceof HTMLImageElement || source instanceof HTMLCanvasElement)) return draw.call(ctx, source, ...at);
      const image = source instanceof HTMLImageElement;
      const width = image ? source.naturalWidth : source.width;
      const height = image ? source.naturalHeight : source.height;
      if (!width || !height) return draw.call(ctx, source, ...at);
      const box = at.length > 2 ? at : [at[0], at[1], image ? source.width : width, image ? source.height : height];
      draw.call(ctx, changedPicture(source, width, height, change), ...box);
    },
  });
}

/**
 * Adds canvas filters where the browser has none, as in the app's web view on a
 * Mac. Excalidraw draws dark boards with them.
 */
export function addCanvasFilters() {
  Object.assign(globalThis, { colourBeforeDark });
  if (typeof CanvasRenderingContext2D === "undefined" || "filter" in CanvasRenderingContext2D.prototype) return;
  Object.defineProperty(CanvasRenderingContext2D.prototype, "filter", {
    configurable: true,
    get: () => "none",
    set(this: CanvasRenderingContext2D, value: string) {
      if (!colourChange(value)) return;
      drawWithFilter(this);
      this.filter = value;
    },
  });
}
