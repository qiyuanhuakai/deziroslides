import { rich } from "../content";
import type { Obj } from "../plan";
import { clamp, type MotionFrame } from "./types";
import { curve, staggered } from "./math";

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
      !el.closest(".katex") &&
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
export function paragraphKeys(o: Obj, levels = false) {
  const div = document.createElement("div");
  div.innerHTML = rich(
    o.type === "markdown" ? o.source : (o.content ?? o.text ?? ""),
    o.type === "markdown",
  );
  return [...new Set(paragraphNodes(div, levels).map((p) => p.key))];
}
export type StyleWrite = (
  el: HTMLElement | SVGElement,
  prop: string,
  value: string,
) => void;

export function paintParts(
  face: HTMLElement,
  frames: MotionFrame[],
  style: StyleWrite,
) {
  const inputs = frames.filter((m) =>
    [
      "rows",
      "columns",
      "paragraphs",
      "levels",
      "dim",
      "rowHighlight",
      "grow",
      "max",
      "line",
      "count",
    ].includes(m.a.kind),
  );
  if (!inputs.length) return;
  for (const m of inputs) {
    const { a, r } = m,
      k = a.kind;
    if (k === "paragraphs" || k === "levels" || k === "dim") {
      const parts = paragraphNodes(face, k === "levels");
      const keyed =
        a.partKey !== undefined && parts.some((p) => p.key === a.partKey);
      for (const [i, p] of parts.entries()) {
        if (a.partKey != null && (!keyed || p.key !== a.partKey)) continue;
        if (a.index != null && i !== a.index) continue;
        if (p.node.querySelector("li") && k === "levels") {
          // Hide a parent marker without suppressing its child list layout.
          style(p.node, "visibility", r ? "visible" : "hidden");
          continue;
        }
        const t =
          a.partKey != null || a.index != null
            ? r
            : curve(
                a,
                staggered(
                  m.raw,
                  m.duration,
                  i,
                  parts.length,
                  a.staggerMs || Math.round((m.duration / parts.length) * 0.68),
                ),
                true,
              );
        style(
          p.node,
          "opacity",
          String(k === "dim" ? 1 - t * (1 - (a.intensity ?? 0.4)) : t),
        );
      }
    } else if (k === "rows" || k === "columns" || k === "rowHighlight") {
      const items = [
        ...face.querySelectorAll<HTMLElement | SVGElement>(
          k === "columns" ? "[data-column],g[data-series]" : "[data-item]",
        ),
      ];
      const key = (n: HTMLElement | SVGElement) =>
        k === "columns"
          ? (n.dataset.column ?? n.dataset.series)
          : n.dataset.item;
      const keys = [...new Set(items.map(key))];
      for (const node of items) {
        const id = key(node),
          i = keys.indexOf(id);
        if (
          (a.rowId != null || a.columnId != null) &&
          id !== (a.rowId ?? a.columnId)
        )
          continue;
        if (a.index != null && a.index !== i) continue;
        if (k === "rowHighlight") {
          if (a.rowId == null && a.index == null && i !== 0) continue;
          const tone = a.color ?? "#ffd265";
          const strength = a.hold ? r : Math.sin(Math.PI * r);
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
        } else {
          const t =
            a.index != null || a.rowId || a.columnId
              ? r
              : curve(
                  a,
                  staggered(
                    m.raw,
                    m.duration,
                    i,
                    keys.length,
                    a.staggerMs ||
                      Math.round((m.duration / keys.length) * 0.68),
                  ),
                  true,
                );
          style(node, "opacity", String(t));
        }
      }
    } else if (k === "max") {
      const values = [
        ...face.querySelectorAll<SVGGElement>("g[data-item][data-numeric]"),
      ].filter(
        (g) =>
          (!a.columnId || g.dataset.series === a.columnId) &&
          g.getAttribute("opacity") !== "0",
      );
      const peak = values.reduce(
        (n, g) => Math.max(n, Number(g.dataset.numeric)),
        -Infinity,
      );
      const q = a.hold ? r : Math.sin(Math.PI * r);
      for (const g of values) {
        if (Number(g.dataset.numeric) !== peak) continue;
        const c = a.color ?? "#ffb950";
        style(g, "filter", "drop-shadow(0 0 " + q * 7 + "px " + c + ")");
        for (const shape of g.querySelectorAll<SVGElement>(
          "rect,circle,path",
        )) {
          style(shape, "stroke", c);
          style(shape, "stroke-width", String(3 * q));
        }
      }
    } else if (k === "grow" || k === "line") {
      const items = [...face.querySelectorAll<SVGGElement>("g[data-item]")];
      for (const [i, g] of items.entries()) {
        if (
          (a.rowId && a.rowId !== g.dataset.item) ||
          (a.columnId && a.columnId !== g.dataset.series)
        )
          continue;
        const t = curve(
          a,
          staggered(m.raw, m.duration, i, items.length, a.staggerMs),
          true,
        );
        if (k === "grow" && g.dataset.zero) {
          const base = Number(g.dataset.zero);
          for (const bar of g.querySelectorAll("rect")) {
            style(bar, "transform-origin", "0 " + base + "px");
            style(bar, "transform", "scaleY(" + t + ")");
          }
          for (const value of g.querySelectorAll("text"))
            style(value, "opacity", String(t));
        } else style(g, "opacity", String(clamp(r * items.length - i)));
      }
      if (k === "line")
        for (const line of face.querySelectorAll<SVGPathElement>(
          "svg path[fill=none]",
        )) {
          const len = line.getTotalLength();
          style(line, "stroke-dasharray", len + " " + len);
          style(line, "stroke-dashoffset", String(len * (1 - r)));
        }
    }
  }
}
export function countText(text: string, r: number, m: MotionFrame) {
  return text.replace(
    /(<[^>]*>)|([-+−]?\d[\d,]*(?:\.\d+)?)/g,
    (original, tag, number) => {
      if (tag || r >= 1) return original;
      const value = Number(number.replace("−", "-").replaceAll(",", ""));
      if (!Number.isFinite(value)) return original;
      const digits = m.a.precision ?? number.split(".")[1]?.length ?? 0;
      const v = (m.a.fromValue ?? 0) * (1 - r) + value * r;
      return number.includes(",")
        ? v.toLocaleString("en-US", {
            minimumFractionDigits: digits,
            maximumFractionDigits: digits,
          })
        : v.toFixed(Math.min(18, digits));
    },
  );
}
