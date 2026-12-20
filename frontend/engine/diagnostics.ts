import type { Scene } from "./scene";
import type { Obj, State } from "./plan";
import { fontStack, contentSize } from "./scene";

const generic =
  /^(system-ui|sans-serif|serif|monospace|cursive|math|emoji|fantasy|ui-monospace)$/i;
const metrics = new Map<string, boolean>();
export function available(family: string) {
  if (!family || generic.test(family) || family.includes(",")) return true;
  if (metrics.get(family)) return true;
  const ctx = document.createElement("canvas").getContext("2d");
  if (!ctx) return true;
  const width = (family: string) => {
    ctx.font = "48px " + family;
    return ctx.measureText("Wim.012漢字").width;
  };
  const found = ["monospace", "serif", "sans-serif"].some(
    (fallback) =>
      width(fallback) !== width(JSON.stringify(family) + "," + fallback),
  );
  if (found) metrics.set(family, true);
  return found;
}
export function diagnostics(scene: Scene, state: State) {
  const bounds: Record<string, number[]> = Object.create(null),
    layout: Obj[] = [],
    fonts: Obj[] = [];
  for (const [id, g] of scene.geo) {
    if (!g.alpha) continue;
    bounds[id] = g.box;
    const node = scene.nodes.get(id),
      o = state.elements[id];
    if (!node || !o) continue;
    const [x, y, w, h] = g.box;
    if (
      x < -1 ||
      y < -1 ||
      x + w > scene.deck.width + 1 ||
      y + h > scene.deck.height + 1
    )
      layout.push({ id, code: "OUTSIDE_PAGE" });
    const face = node.firstElementChild as HTMLElement;
    const needed = contentSize(node);
    if (
      needed.height > node.offsetHeight + 1 ||
      needed.width > node.offsetWidth + 1
    )
      layout.push({
        id,
        code: "CONTENT_OVERFLOW",
        width: needed.width,
        height: needed.height,
        box: [o.w, o.h],
      });
    const names = new Set<string>();
    if (o.style?.fontFamily) names.add(o.style.fontFamily);
    for (const span of face.querySelectorAll<HTMLElement>("[style]")) {
      if (span.style.fontFamily)
        names.add(span.style.fontFamily.replace(/^["']|["']$/g, ""));
    }
    for (const name of names)
      if (!available(name)) {
        fonts.push({
          id,
          code: "FONT_MISSING",
          family: name,
          fallback: fontStack().split(",")[0],
        });
      }
    if (face.querySelector(".katex-error"))
      layout.push({
        id,
        code: "INVALID_EQUATION",
        message: face.querySelector(".katex-error")?.getAttribute("title"),
      });
    if (
      face.querySelector("img:not([src])") ||
      Array.from(face.querySelectorAll("img")).some(
        (e) => e.complete && !e.naturalWidth,
      )
    )
      layout.push({ id, code: "MISSING_ASSET" });
  }
  return { bounds, layout, fonts };
}
