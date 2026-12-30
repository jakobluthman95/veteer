import { createElement } from "react";
import { mount as mountReact } from "virtual:vtr-adapter-react";
import frame from "veteer-native/frame";

export async function mount(el, Comp, setup, report, hints, context = []) {
  const fromFrame = new Set(["navigation", "route"]);
  const known = (hints || [])
    .filter((h) => !fromFrame.has(h.name))
    .map((h) => (h.name === "children" && h.shape.kind === "node" && h.sample === undefined ? { ...h, required: true, sample: "Sample text" } : h));
  const element = (C, props) =>
    frame.frame((screen) => createElement(C, { ...(screen.navigation ? screen : {}), ...props }), setup.user?.route, report);
  return mountReact(el, Comp, { ...setup, element }, report, hints && known, context);
}
