import { invoke } from "../wasm";
import type { Obj } from "../plan";
import { type MotionFrame } from "./types";

// Hash an individual paragraph, not its position in the text box. Duplicate
// occurrences are disambiguated within the same object. Never split the model.
function hash(text: string) {
  let n = 2166136261;
  for (const c of text) n = Math.imul(n ^ c.codePointAt(0)!, 16777619);
  return (n >>> 0).toString(36);
}
export function paragraphNodes(face: HTMLElement, levels = false) {
  const list = Array.from(
    face.querySelectorAll<HTMLElement>("p,li,h1,h2,h3,h4,h5,h6,blockquote,pre"),
  ).filter(
    (el) =>
      !el.closest(".dzs-math") &&
      (!el.matches("p") || !el.closest("li")) &&
      (!el.matches("blockquote") || !el.querySelector("p")),
  );
  const seen = new Map<string, number>();
  return (list.length ? list : [face]).map((node) => {
    const text = node.textContent?.trim() || "";
    const id = node.dataset.paragraphId || hash(text);
    const occurrence = seen.get(id) ?? 0;
    seen.set(id, occurrence + 1);
    let level = 0;
    for (let n = node.parentElement; n && n !== face; n = n.parentElement)
      if (n.matches("li")) level++;
    return {
      node,
      text,
      key: levels ? "level" + level : id + "." + occurrence,
    };
  });
}
export type StyleWrite = (
  el: HTMLElement | SVGElement,
  prop: string,
  value: string,
) => void;
type Part = { node: HTMLElement | SVGElement; key: string };
// DOM layout determines the part keys. Send all keys for this pane together
// so the animation clock and easing remain in the shared Go sampler.
export class PartPainter {
  private work: { items: Part[]; m: MotionFrame }[] = [];
  clear() {
    this.work.length = 0;
  }
  collect(face: HTMLElement, frames: MotionFrame[]) {
    if (face.dataset.kind === "chart") return;
    for (const m of frames) {
      const k = m.a.kind;
      if (k === "paragraphs" || k === "levels" || k === "dim") {
        this.work.push({ m, items: paragraphNodes(face, k === "levels") });
      } else if (k === "rows" || k === "columns" || k === "rowHighlight") {
        const items = Array.from(
          face.querySelectorAll<HTMLElement | SVGElement>(
            k === "columns" ? "[data-column],g[data-series]" : "[data-item]",
          ),
          (node) => ({
            node,
            key:
              (k === "columns"
                ? (node.dataset.column ?? node.dataset.series)
                : node.dataset.item) ?? "",
          }),
        );
        if (items.length) this.work.push({ m, items });
      }
    }
  }
  commit(style: StyleWrite) {
    if (!this.work.length) return;
    const queries = this.work.map(({ items, m: { a, raw, r, duration } }) => {
      const keys = items.map((p) => p.key);
      // Every cell in a column shares the same position in the sequence.
      return {
        a,
        raw,
        r,
        duration,
        keys: a.kind === "columns" ? [...new Set(keys)] : keys,
      };
    });
    const masks = invoke<number[][]>("parts", 0, queries);
    this.work.forEach(({ items, m: { a } }, step) => {
      const indices =
        a.kind === "columns"
          ? new Map(queries[step].keys.map((k, i) => [k, i]))
          : null;
      items.forEach(({ node, key }, i) => {
        const strength = masks[step][indices?.get(key) ?? i];
        if (strength < 0) return;
        if (a.kind === "rowHighlight") {
          const tone = a.color ?? "#ffd265";
          if (node instanceof SVGElement)
            style(
              node,
              "filter",
              "drop-shadow(0 0 " + 6 * strength + "px " + tone + ")",
            );
          else
            for (const child of node.children)
              style(
                child as HTMLElement,
                "box-shadow",
                "inset 0 0 0 100vmax color-mix(in srgb," +
                  tone +
                  " " +
                  strength * 46 +
                  "%,transparent)",
              );
        } else if (a.kind === "levels" && node.querySelector("li")) {
          style(node, "visibility", strength ? "visible" : "hidden");
        } else style(node, "opacity", String(strength));
      });
    });
    this.clear();
  }
}
