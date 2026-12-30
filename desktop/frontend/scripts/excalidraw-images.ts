import type { Plugin } from "vite";

/** Excalidraw's dark mode, as a filter. */
const dark = "invert(93%) hue-rotate(180deg)";

/**
 * Excalidraw shows a dark board by inverting the finished drawing, images too.
 * These edits give everything but images its dark colours while it's drawn
 * instead, so an image keeps the exact colours it has. The board's canvas is
 * then shown as it is (see index.css).
 */
export const edits: { what: string; find: RegExp; put: string }[] = [
  {
    what: "SVG images are images too",
    find: /(\w+)=(\(e,t,n\)=>n\.theme===\w+\.DARK&&\w+\(e\)&&!\w+\(e,t\))&&t\.imageCache\.get\(e\.fileId\)\?\.mimeType!==\w+\.svg/g,
    put: "$1=$2",
  },
  {
    what: "the picture kept of each element",
    find: /(\w+)\((\w+,\w+,(\w+))\)&&\((\w+)\.filter=\w+\)/g,
    put: `$3.theme==="dark"&&!$1($2)&&($4.filter="${dark}")`,
  },
  {
    what: "the board's background and grid",
    find: /(\w+)&&(\w+)===\w+\.DARK&&\((\w+)\.filter=\w+\)/g,
    put: `($3.filter=$2==="dark"?"${dark}":"none")`,
  },
  {
    what: "putting the kept pictures on the board",
    find: /(\w+)\.save\(\),\1\.scale\(1\/window\.devicePixelRatio,1\/window\.devicePixelRatio\)/g,
    put: '$&,$1.filter="none"',
  },
  {
    what: "frames",
    find: /case"magicframe":case"frame":\{(\w+)\.frameRendering\.enabled&&\1\.frameRendering\.outline&&\((\w+)\.save\(\)/g,
    put: `$&,$1.theme==="dark"&&($2.filter="${dark}")`,
  },
  {
    what: "images in an SVG",
    find: /,\w+\.exportWithDarkMode&&\w+\.mimeType!==\w+\.svg&&\w+\.setAttribute\("filter",\w+\);/g,
    put: ";",
  },
  {
    what: "picking a colour from the board",
    find: /(\(\w+-(\w+)\.offsetTop\)\*window\.devicePixelRatio,1,1\)\.data;return )(\w+\((\w+)\[0\],\4\[1\],\4\[2\]\))/g,
    put: '$1$2.theme==="dark"?globalThis.colourBeforeDark($4[0],$4[1],$4[2]):$3',
  },
];

export function excalidrawImages(): Plugin {
  const done = new Map<string, number>();
  return {
    name: "excalidraw-images",
    buildStart: () => done.clear(),
    transform(code, id) {
      if (!/@excalidraw\/excalidraw\/dist\/prod\/[^/]+\.js/.test(id)) return;
      let out = code;
      for (const { what, find, put } of edits) {
        const found = out.match(find)?.length ?? 0;
        if (!found) continue;
        done.set(what, (done.get(what) ?? 0) + found);
        out = out.replace(find, put);
      }
      return out === code ? undefined : { code: out, map: null };
    },
    buildEnd(error) {
      if (error) return;
      const wrong = edits.filter((e) => done.get(e.what) !== 1).map((e) => `${e.what} (${done.get(e.what) ?? 0})`);
      if (wrong.length) this.error(`Excalidraw's code has changed; images would lose their colours in dark mode. Each of these should be found once: ${wrong.join(", ")}`);
    },
  };
}
