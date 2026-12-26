import type { Scene } from "./scene";
import type { Obj, State } from "./plan";
import { hasCamera, type FrameIR } from "./frameIR";

// Return measurements only: never publish content, resource URLs or notes.
const rgb = (color: string) => {
  if (!color.startsWith("rgb")) return;
  const parts = color.match(/[.\d]+/g)?.map(Number);
  if (!parts || parts.length < 3) return;
  return { values: parts, alpha: parts[3] ?? 1 };
};
function brightness(l: number[]) {
  const [r, g, b] = l.map((n) =>
    n / 255 <= 0.04045 ? n / 3294.6 : Math.pow((n / 255 + 0.055) / 1.055, 2.4),
  );
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
function ratio(c: string, bg: string) {
  const first = rgb(c),
    second = rgb(bg);
  if (!first || !second || first.alpha < 0.98 || second.alpha < 0.98) return 0;
  const a = brightness(first.values),
    b = brightness(second.values);
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}
export function observeFrame(
  scene: Scene,
  state: State,
  sid: string,
  view: string,
  events: Obj[],
  frame?: FrameIR,
) {
  const { width, height } = scene.deck,
    stage = scene.stage.getBoundingClientRect();
  const sx = stage.width / width,
    sy = stage.height / height;
  const paper = scene.stage.closest(".sheet")?.getBoundingClientRect();
  const scale = paper && paper.height ? stage.height / paper.height : 1;
  const items: Obj[] = [];
  if (sx > 0 && sy > 0)
    for (const [id, node] of scene.nodes) {
      const o = state.elements[id],
        g = scene.geo.get(id);
      if (!o || !g?.alpha || !node.offsetWidth || node.hidden) continue;
      const style = getComputedStyle(node);
      const filled = rgb(style.backgroundColor)?.alpha ?? 0;
      const d: Obj = {
        id,
        kind: o["x-kind"] ?? o.type,
        box: g.box,
        z: Number(node.style.zIndex) || 0,
        alpha: g.alpha,
        opaque:
          g.alpha > 0.94 &&
          filled > 0.94 &&
          o.shape !== "ellipse" &&
          o.shape !== "diamond",
        interactive:
          node.hasAttribute("data-handle") ||
          events.some((v) => v.on?.elementId === id || v.on?.targetId === id),
        keyboard: node.tabIndex >= 0,
        lines: [],
      };
      const size =
        Math.hypot(
          g.corners[3][0] - g.corners[0][0],
          g.corners[3][1] - g.corners[0][1],
        ) / Math.max(0.01, o.h);
      const range = document.createRange();
      const cursor = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
      let contrast = Infinity;
      for (
        let t = cursor.nextNode();
        t && d.lines.length < 256;
        t = cursor.nextNode()
      ) {
        const owner = t.parentElement;
        if (
          !owner ||
          !t.textContent?.trim() ||
          owner.closest(
            "style,script,title,svg,[aria-hidden=true],.katex-mathml",
          )
        )
          continue;
        const css = getComputedStyle(owner);
        if (css.visibility !== "visible" || Number(css.opacity) < 0.1) continue;
        range.selectNodeContents(t);
        for (const r of range.getClientRects()) {
          if (r.height <= 0 || r.width <= 0) continue;
          d.lines.push([
            (r.left - stage.x) / sx,
            (r.top - stage.y) / sy,
            r.width / sx,
            r.height / sy,
          ]);
          const px = parseFloat(css.fontSize);
          if (px > 0 && (!d.size || d.size > px)) {
            d.size = px;
            d.projected = px * size * scale;
            d.family = css.fontFamily.split(",")[0].replace(/["']/g, "");
          }
          const check = ratio(
            css.color,
            filled
              ? style.backgroundColor
              : getComputedStyle(scene.stage).backgroundColor,
          );
          if (check > 0) contrast = Math.min(contrast, check);
        }
      }
      if (isFinite(contrast) && g.alpha > 0.95) d.contrast = contrast;
      items.push(d);
    }
  const links: Obj[] = [];
  for (const edge of frame?.nodes ?? []) {
    if (
      edge.kind !== "edge" ||
      !edge.path ||
      edge.alpha < 0.12 ||
      (edge.draw ?? 1) < 0.999
    )
      continue;
    const [x, y, , , u, v] = edge.path;
    links.push({
      id: edge.id,
      from: edge.from,
      to: edge.to,
      ends: [x, y, u, v],
    });
  }
  return {
    links,
    misses: frame?.misses,
    scene: sid,
    view,
    camera: hasCamera(state.camera, width, height),
    width,
    height,
    items,
  };
}
