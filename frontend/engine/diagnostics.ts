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

// Inspect rendered runs after font loading and auto-fit. Empty containers,
// hidden labels and unused default sizes must not fail the minimum.
export function smallText(scene: Scene, threshold: number) {
  const issues: Obj[] = [];
  if (!(threshold > 0)) return issues;
  const range = document.createRange();
  for (const [id, node] of scene.nodes) {
    if (!scene.geo.get(id)?.alpha) continue;
    let smallest = Infinity;
    const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
    for (let text = walker.nextNode(); text; text = walker.nextNode()) {
      const parent = text.parentElement;
      if (
        !parent ||
        !text.textContent?.trim() ||
        parent.closest("style,script,title,desc,.katex-mathml")
      )
        continue;
      const css = getComputedStyle(parent);
      const size = parseFloat(css.fontSize);
      if (
        !(size < Math.min(smallest, threshold)) ||
        css.visibility !== "visible"
      )
        continue;
      let hidden = false;
      for (
        let a: Element | null = parent;
        a && a !== node;
        a = a.parentElement
      ) {
        if (Number(getComputedStyle(a).opacity) === 0) {
          hidden = true;
          break;
        }
      }
      if (hidden) continue;
      range.selectNodeContents(text);
      if (
        Array.from(range.getClientRects()).some(
          (r) => r.width > 0 && r.height > 0,
        )
      )
        smallest = size;
    }
    if (smallest < threshold)
      issues.push({
        code: "FONT_TOO_SMALL",
        id,
        sizePx: smallest,
        minPx: threshold,
      });
  }
  return issues;
}

// Restrict preflight to actual text runs. Two caption boxes may intersect
// without covering any of the letters. Read only after the preview settles.
export function visibleTextOverlaps(scene: Scene, state: State, limit = 64) {
  const lines: { id: string; rect: DOMRect }[] = [];
  const range = document.createRange();
  const viewport = scene.stage.getBoundingClientRect();
  for (const [id, node] of scene.nodes) {
    const item = state.elements[id];
    if (
      !item ||
      item.type !== "text" ||
      (scene.geo.get(id)?.alpha ?? 0) < 0.12 ||
      node.offsetWidth === 0
    )
      continue;
    const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
    for (
      let t = walker.nextNode();
      t && lines.length < 4096;
      t = walker.nextNode()
    ) {
      if (
        !t.textContent?.trim() ||
        t.parentElement?.closest(
          'style,script,svg,[aria-hidden="true"],.katex-mathml',
        )
      )
        continue;
      const style = getComputedStyle(t.parentElement!);
      if (style.visibility !== "visible" || Number(style.opacity) < 0.12)
        continue;
      range.selectNodeContents(t);
      for (const rect of range.getClientRects()) {
        if (
          rect.width > 1 &&
          rect.height > 1 &&
          rect.bottom > viewport.top &&
          rect.top < viewport.bottom &&
          rect.left < viewport.right &&
          rect.right > viewport.left
        )
          lines.push({ id, rect });
      }
    }
  }
  const pairs: Obj[] = [];
  lines.sort((a, b) => a.rect.top - b.rect.top);
  for (let i = 0; i < lines.length && pairs.length < limit; i++) {
    const { id, rect: a } = lines[i];
    for (let j = i + 1; j < lines.length && pairs.length < limit; j++) {
      const { id: other, rect: b } = lines[j];
      if (b.top >= a.bottom) break;
      if (id === other) continue;
      const w = Math.min(a.right, b.right) - Math.max(a.left, b.left);
      const h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
      if (
        w > 2 &&
        h > Math.min(a.height, b.height) * 0.25 &&
        !pairs.some(
          (p) =>
            (p.id === id && p.other === other) ||
            (p.id === other && p.other === id),
        )
      ) {
        pairs.push({
          id,
          other,
          code: "TEXT_OVERLAP",
          fraction:
            Math.round(
              (1000 * w * h) / Math.min(a.width * a.height, b.width * b.height),
            ) / 1000,
        });
      }
    }
  }
  return pairs;
}
