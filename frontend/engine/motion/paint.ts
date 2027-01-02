import type { Obj } from "../plan";
import type { BrowserFrame as Frame } from "../browser";
import type { Scene } from "../scene";
import { clamp, mix, type MotionFrame } from "./types";
import { PartPainter, type StyleWrite } from "./parts";
import { DataShape, type CellPair } from "./plot";
import { drawSVG, vector, vectorProgram, linePath } from "./shape";
import { mediaKey, renderMedia } from "../media";
import { rich } from "../content";

const px = (x: number) => x + "px";
// Use a locally generated, non-scriptable alpha mask. Only rounded numbers
// and one of four built-in paths enter the SVG, never document markup.
function softMask(o: Obj, v: Obj) {
  const w = Math.max(1, Math.round(o.w)),
    h = Math.max(1, Math.round(o.h));
  const blur = Math.max(0, Math.round(v.feather ?? 0)) / 2;
  const shape =
    v.mask === "ellipse"
      ? '<ellipse cx="50%" cy="50%" rx="50%" ry="50%"/>'
      : v.mask === "round"
        ? '<rect width="100%" height="100%" rx="' +
          Math.max(0, Math.round(v.radius ?? 20)) +
          '"/>'
        : '<polygon points="' +
          (v.mask === "hexagon"
            ? [w / 4, 0, 0.75 * w, 0, w, h / 2, 0.75 * w, h, w / 4, h, 0, h / 2]
            : [w / 2, 0, w, h / 2, w / 2, h, 0, h / 2]
          ).join(" ") +
          '"/>';
  const svg =
    '<svg xmlns="http://www.w3.org/2000/svg" width="' +
    w +
    '" height="' +
    h +
    '"><defs><filter id="b"><feGaussianBlur stdDeviation="' +
    blur +
    '"/></filter><mask id="m"><rect width="100%" height="100%" fill="' +
    (v.invert ? "white" : "black") +
    '"/><g fill="' +
    (v.invert ? "black" : "white") +
    '" filter="url(#b)">' +
    shape +
    '</g></mask></defs><rect width="100%" height="100%" mask="url(#m)"/></svg>';
  return 'url("data:image/svg+xml,' + encodeURIComponent(svg) + '")';
}
function inset(direction: string, r: number) {
  const size = (1 - clamp(r)) * 100 + "%";
  return (
    "inset(" +
    (direction === "right"
      ? "0 0 0 " + size
      : direction === "down"
        ? size + " 0 0 0"
        : direction === "up"
          ? "0 0 " + size + " 0"
          : "0 " + size + " 0 0") +
    ")"
  );
}
const full = {
  position: "absolute",
  inset: "0",
  width: "100%",
  height: "100%",
  overflow: "visible",
  pointerEvents: "none",
};
function composeText(
  face: HTMLElement,
  to: Obj,
  m: MotionFrame,
  style: StyleWrite,
) {
  const layer = document.createElement("div");
  layer.className = "face";
  layer.innerHTML = rich(
    to.content ?? to.text ?? "",
    false,
    to.style?.mathSyntax === "typst",
  );
  Object.assign(layer.style, full, {
    height: "auto",
    top: "50%",
    bottom: "auto",
    transform: "translateY(-50%)",
  });
  const groups = (el: HTMLElement) => {
    if (m.a.match === "paragraph" || m.a.match === "group")
      return [...el.querySelectorAll<HTMLElement>("p,li")];
    if (el.querySelector(".dzs-math,img")) return [];
    const segmenter = new Intl.Segmenter(undefined, {
      granularity: m.a.match === "glyph" ? "grapheme" : "word",
    });
    const parts: HTMLElement[] = [];
    const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    const texts: Text[] = [];
    while (walk.nextNode()) texts.push(walk.currentNode as Text);
    for (const text of texts) {
      const nodes = [...segmenter.segment(text.data)].map(({ segment }) => {
        const n = document.createElement("span");
        n.textContent = segment;
        parts.push(n);
        return n;
      });
      text.replaceWith(...nodes);
    }
    return parts;
  };
  const source = face.cloneNode(true) as HTMLElement;
  const before = groups(source),
    after = groups(layer);
  const parent = document.createElement("div");
  Object.assign(parent.style, full, { display: "flex", alignItems: "center" });
  parent.append(source, layer);
  const used = new Set<number>();
  if (!before.length || !after.length || before.length + after.length > 1024) {
    source.style.opacity = String(1 - m.r);
    layer.style.opacity = String(m.r);
    parent.dataset.fallback = "text";
  } else {
    const explicit = m.a.pairs as Obj[] | undefined;
    for (const [i, n] of before.entries()) {
      const id = explicit?.find((p) => p.from === String(i))?.to;
      const j =
        id == null
          ? after.findIndex(
              (t, index) => !used.has(index) && t.textContent === n.textContent,
            )
          : Number(id);
      if (j < 0 || !after[j] || used.has(j)) {
        n.style.opacity = String(1 - m.r);
        continue;
      }
      used.add(j);
      const a = after[j];
      a.style.opacity = "0";
      n.style.display = "inline-block";
      // Read offsets after attachment without ever changing the editable face.
      n.dataset.match = String(j);
    }
    after.forEach((n, i) => {
      if (!used.has(i)) n.style.opacity = String(m.r);
    });
  }
  style(face, "visibility", "hidden");
  face.parentElement!.append(parent);
  // Use opposite arcs when words cross on a line. Ignore the whitespace
  // segments: their logical indices still count for author-supplied pairs.
  const order = before.map((el) =>
    el.textContent?.trim() ? Number(el.dataset.match) : NaN,
  );
  const crossing = new Set<number>();
  let high = -1,
    low = Infinity;
  for (let i = 0; i < order.length; i++) {
    const j = order.length - 1 - i;
    if (order[i] < high) crossing.add(i);
    if (order[j] > low) crossing.add(j);
    if (Number.isFinite(order[i])) high = Math.max(high, order[i]);
    if (Number.isFinite(order[j])) low = Math.min(low, order[j]);
  }
  const progress = Math.max(0, Math.min(1, m.r));
  for (const [i, node] of before.entries()) {
    if (node.dataset.match == null) continue;
    const target = after[Number(node.dataset.match)];
    const dx = target.offsetLeft - node.offsetLeft,
      dy = target.offsetTop - node.offsetTop;
    const arc =
      crossing.has(i) && Math.abs(dy) < node.offsetHeight * 0.5
        ? -Math.sign(dx) *
          Math.min(Math.abs(dx) * 0.36, node.offsetHeight * 1.05) *
          Math.sin(Math.PI * progress)
        : 0;
    const shift = (r: number) =>
      "translate(" + px(dx * r) + "," + px(dy * r + arc) + ")";
    node.style.transform = shift(progress);
    if (node.textContent !== target.textContent) {
      node.style.opacity = String(1 - progress);
      target.style.opacity = String(progress);
      target.style.display = "inline-block";
      target.style.transform = shift(progress - 1);
    }
  }
  return parent;
}
export class MotionPainter {
  private cleanups: (() => void)[] = [];
  private charts = new WeakMap<HTMLElement, DataShape>();
  private alternatives = new WeakMap<
    HTMLElement,
    { key: string; asset: Obj; face: HTMLElement }
  >();
  private selected = new WeakMap<HTMLElement, string>();
  private uid = 0;
  constructor(readonly scene: Scene) {}
  private parts = new PartPainter();
  clear() {
    this.parts.clear();
    for (let j = this.cleanups.length - 1; j >= 0; j--) this.cleanups[j]();
    this.cleanups.length = 0;
  }
  private style: StyleWrite = (el, k, v) => {
    const old = el.style.getPropertyValue(k);
    if (old === v) return;
    this.cleanups.push(() => {
      if (old) el.style.setProperty(k, old);
      else el.style.removeProperty(k);
    });
    el.style.setProperty(k, v);
  };
  private add(parent: Element, el: Element) {
    parent.append(el);
    this.cleanups.push(() => el.remove());
  }
  private focus(node: HTMLElement, o: Obj, x: Obj, amount: number) {
    const cx = (x?.x ?? 0) + (x?.w ?? o.w) / 2,
      cy = (x?.y ?? 0) + (x?.h ?? o.h) / 2;
    const gradient =
      "radial-gradient(ellipse " +
      px((x?.w ?? o.w) * 0.6) +
      " " +
      px((x?.h ?? o.h) * 0.6) +
      " at " +
      px(cx) +
      " " +
      px(cy) +
      ",transparent 72%,rgba(0,0,0," +
      clamp(amount) +
      ") 100%)";
    const shade = document.createElement("div");
    Object.assign(shade.style, full, {
      background: gradient,
      borderRadius: "inherit",
    });
    this.add(node, shade);
  }
  private appearance(node: HTMLElement, o: Obj, v: Obj, quality: number) {
    const style = this.style;
    if (v.radius != null) {
      style(node, "border-radius", px(v.radius));
      style(node, "overflow", "hidden");
    }
    if (v.stroke)
      style(
        node,
        "outline",
        px(v.stroke) + " solid " + (v.strokeColor ?? "#519fcf"),
      );
    if (v.gradient)
      style(
        node,
        "background-image",
        "linear-gradient(" +
          (v.angle ?? 110) +
          "deg," +
          (v.color ?? o.style?.bg ?? "transparent") +
          "," +
          v.gradient +
          ")",
      );
    if (v.shadow && quality < 2)
      style(
        node,
        "box-shadow",
        "0 " + px(v.shadow * 0.4) + " " + px(v.shadow) + " #09182d38",
      );
    if (v.blur && quality < 2)
      style(node, "backdrop-filter", "blur(" + px(v.blur) + ")");
    if (v.glow && quality < 2)
      style(
        node,
        "filter",
        "drop-shadow(0 0 " + px(v.glow) + " " + (v.color ?? "#5cbeff") + ")",
      );
    if (v.mask && v.mask !== "none") {
      if (v.feather || v.invert) {
        style(node, "mask-image", softMask(o, v));
        style(node, "mask-size", "100% 100%");
      } else
        style(
          node,
          "clip-path",
          v.mask === "ellipse"
            ? "ellipse(50% 50%)"
            : v.mask === "diamond"
              ? "polygon(50% 0,100% 50%,50% 100%,0 50%)"
              : v.mask === "hexagon"
                ? "polygon(25% 0,75% 0,100% 50%,75% 100%,25% 100%,0 50%)"
                : "inset(0 round " + px(v.radius ?? 20) + ")",
        );
    }
    if (v.spotlight) this.focus(node, o, v.focus, v.spotlight);
  }
  private compare(
    node: HTMLElement,
    face: HTMLElement,
    frame: Frame,
    m: MotionFrame,
  ) {
    const key = Array.isArray(m.a.to) ? m.a.to[0] : m.a.to;
    const reference = key ? this.scene.nodes.get(key) : undefined;
    const other = reference?.firstElementChild;
    if (reference && reference !== node)
      this.style(reference, "visibility", "hidden");
    const next = other ? (other.cloneNode(true) as HTMLElement) : undefined;
    const layer = next ?? (face.cloneNode(true) as HTMLElement);
    Object.assign(layer.style, full, { height: "100%" });
    if (!next) layer.style.filter = "grayscale(1)";
    const bar = document.createElement("input");
    bar.type = "range";
    bar.min = "0";
    bar.max = "100";
    bar.step = "1";
    bar.className = "motion-divider";
    bar.dataset.localWheel = "";
    bar.setAttribute("aria-label", m.a.label ?? "对照 / Compare");
    bar.value =
      this.selected.get(node) ??
      String(Math.round(100 * m.r * (m.a.pivot ?? 0.5)));
    const refresh = () => {
      layer.style.clipPath = "inset(0 0 0 " + bar.value + "%)";
      bar.style.setProperty("--fraction", bar.value + "%");
    };
    bar.oninput = () => {
      this.selected.set(node, bar.value);
      refresh();
    };
    bar.onpointerdown = bar.onkeydown = (e: Event) => e.stopPropagation();
    refresh();
    this.add(node, layer);
    this.add(node, bar);
  }
  private object(
    frame: Frame,
    node: HTMLElement,
    id: string,
    o: Obj,
    items: MotionFrame[],
  ) {
    const style = this.style,
      face = node.firstElementChild as HTMLElement;
    const assets = this.scene.deck.plan.document.meta["x-assets"] ?? {};
    if (o["x-appearance"])
      this.appearance(node, o, o["x-appearance"], frame.quality ?? 0);
    this.parts.collect(face, items);
    const plot = frame.paint.get(id)?.plot;
    if (plot) {
      let chart = this.charts.get(node);
      if (!chart) {
        chart = new DataShape();
        this.charts.set(node, chart);
      }
      const actual = face.querySelector<HTMLTableElement>(".data-table");
      const tableWeight = actual ? plot.pos.table : 0;
      // Leave the original table intact at its stable pose, including merged
      // cells and the columns that were not bound to this numeric series.
      if (tableWeight < 1) {
        let cells: Map<string, CellPair> | undefined;
        if (tableWeight > 0 && actual) {
          cells = new Map();
          style(face, "opacity", String(tableWeight));
          const key = plot.keyId,
            value = plot.valueId;
          const centre = (cell: HTMLTableCellElement): [number, number] => {
            let x = cell.offsetWidth / 2,
              y = cell.offsetHeight / 2;
            for (
              let cur: HTMLElement | null = cell;
              cur && cur !== node;
              cur = cur.offsetParent as HTMLElement | null
            ) {
              x += cur.offsetLeft;
              y += cur.offsetTop;
            }
            return [x, y];
          };
          for (const row of actual.rows) {
            if (!row.dataset.item) continue;
            const k = [...row.cells].find((c) => c.dataset.column === key);
            const v = [...row.cells].find((c) => c.dataset.column === value);
            if (!k || !v || k === v) continue;
            cells.set(row.dataset.item, { key: centre(k), value: centre(v) });
            for (const c of [k, v]) style(c, "color", "transparent");
          }
        } else style(face, "visibility", "hidden");
        chart.draw(o, plot, cells);
        this.add(node, chart.svg);
      }
    }
    for (const m of items) {
      const { a, r } = m,
        k = a.kind,
        color = a.color ?? "#ffc465";
      const intensity =
        (a.hold ? r : Math.sin(Math.PI * m.raw)) * (a.intensity ?? 1);
      if (k === "wipe" || k === "reveal")
        style(node, "clip-path", inset(a.direction ?? "left", r));
      if (k === "underline")
        style(
          face,
          "box-shadow",
          "inset 0 -" + px(3 * intensity) + " " + color,
        );
      if (k === "indicate" || k === "surround") {
        const p = a.padding ?? 8;
        const mark = document.createElement("div");
        mark.className = "motion-outline";
        Object.assign(mark.style, {
          position: "absolute",
          pointerEvents: "none",
          inset: -p + "px",
          border:
            px((a.amount ?? 3) * Math.min(1, intensity)) + " solid " + color,
          borderRadius: a.effect === "rect" ? "6px" : "50%",
          opacity: clamp(intensity),
          boxShadow: a.effect === "glow" ? "0 0 18px " + color : "none",
        });
        this.add(node, mark);
      }
      if (k === "glow" && !(frame.quality! >= 2))
        style(
          node,
          "filter",
          "drop-shadow(0 0 " + px(12 * intensity) + " " + color + ")",
        );
      if (k === "shadow" && !(frame.quality! >= 2))
        style(
          node,
          "box-shadow",
          "0 " + px(6 * intensity) + " " + px(18 * intensity) + " #0004",
        );
      if (
        k === "blur" &&
        !(frame.quality! >= 2) &&
        (!o["x-kind"] ? o.type !== "text" : o["x-kind"] !== "equation")
      )
        style(node, "filter", "blur(" + px(Math.min(24, 4 * intensity)) + ")");
      if (k === "spotlight") {
        if (a.rect) this.focus(node, o, a.rect, 0.68 * intensity);
        else {
          const box = this.scene.geo.get(id)?.box;
          if (box) {
            const [x, y, w, h] = box,
              shade = document.createElement("div");
            Object.assign(shade.style, {
              position: "absolute",
              pointerEvents: "none",
              zIndex: 2147483090,
              left: px(x - 10),
              top: px(y - 10),
              width: px(w + 20),
              height: px(h + 20),
              borderRadius: "10px",
              boxShadow:
                "0 0 0 12000px rgba(0,0,0," + clamp(0.55 * intensity) + ")",
            });
            this.add(this.scene.stage, shade);
          }
        }
      }
      if (k === "magnify") {
        const img = face.querySelector("img");
        if (img) {
          const b = a.rect ?? {
            x: o.w * 0.25,
            y: o.h * 0.25,
            w: o.w * 0.5,
            h: o.h * 0.5,
          };
          const zoom =
            1 +
            (Math.max(
              1,
              Math.min(o.w / (b.w || 1), o.h / (b.h || 1), a.amount ?? 4),
            ) -
              1) *
              Math.sin(Math.PI * m.raw) ** 2;
          style(
            img,
            "transform-origin",
            px(b.x + (b.w ?? 0) / 2) + " " + px(b.y + (b.h ?? 0) / 2),
          );
          style(img, "transform", "scale(" + zoom + ")");
        }
      }
      if (k === "mask") {
        const q = a.reverse ? 1 - r : r;
        if (a.effect === "ellipse" || a.effect === "circle" || a.feather) {
          const b = a.rect ?? { x: 0, y: 0, w: o.w, h: o.h };
          const x = b.x + (b.w ?? 0) / 2,
            y = b.y + (b.h ?? 0) / 2;
          const rad = Math.hypot(b.w ?? o.w, b.h ?? o.h) * 0.5 * q;
          const f = a.feather ?? 0;
          style(
            node,
            "mask-image",
            "radial-gradient(circle at " +
              px(x) +
              " " +
              px(y) +
              (a.invert ? ",transparent " : ",black ") +
              px(Math.max(0, rad - f)) +
              (a.invert ? ",black " : ",transparent ") +
              px(rad) +
              ")",
          );
        } else
          style(
            node,
            "clip-path",
            inset(
              a.invert
                ? (
                    {
                      left: "right",
                      right: "left",
                      up: "down",
                      down: "up",
                    } as Obj
                  )[a.direction ?? "left"]
                : (a.direction ?? "left"),
              a.invert ? 1 - q : q,
            ),
          );
      }
      if (k === "compare" && !m.future) this.compare(node, face, frame, m);
      if (
        a.destination ||
        k === "trace" ||
        k === "write" ||
        a.controlPoints?.length
      ) {
        if (a.destination && o["x-kind"] !== "svg") {
          const el = composeText(face, a.destination, m, style);
          this.cleanups.push(() => el.remove());
          continue;
        }
        if (!a.destination && r === 1 && !a.reverse && o["x-kind"] === "svg")
          continue;
        const target = assets[a.destination?.["x-assetId"]];
        const plan =
          a.destination && !target
            ? null
            : vectorProgram(assets[o["x-assetId"]], target, a.pairs);
        if (plan) {
          const drawing = drawSVG(plan, m, o.w, o.h);
          style(face, "visibility", "hidden");
          Object.assign(drawing.style, full);
          this.add(node, drawing);
        } else if (a.destination && target) {
          // An invisible target may have an empty DOM face. Keep both
          // full images when a gradient, text or mask prevents morphing.
          const key = mediaKey(a.destination, "", false);
          let alt = this.alternatives.get(node);
          if (!alt || alt.key !== key || alt.asset !== target) {
            const layer = document.createElement("div");
            layer.className = "face";
            Object.assign(layer.style, full);
            renderMedia(
              layer,
              a.destination,
              "",
              this.scene.deck.plan.document.meta,
            );
            alt = { key, asset: target, face: layer };
            this.alternatives.set(node, alt);
          }
          alt.face.style.opacity = String(r);
          style(face, "opacity", String(1 - r));
          this.add(node, alt.face);
        } else if (o.type === "shape" || a.controlPoints?.length) {
          const ink = m.ink;
          if (ink?.contour) {
            const path = node.querySelector<SVGPathElement>(
              ":scope > .shape-outline > path",
            );
            if (path) {
              style(
                path,
                "stroke",
                ink.progress > 0 && ink.width > 0 ? ink.color : "transparent",
              );
              style(path, "stroke-width", String(ink.width));
              style(path, "stroke-linecap", ink.cap);
              style(path, "stroke-linejoin", ink.join);
              if (ink.progress > 0 && ink.progress < 1) {
                path.setAttribute("pathLength", "1");
                this.cleanups.push(() => path.removeAttribute("pathLength"));
                style(path, "stroke-dasharray", ink.progress + " 1");
              }
            }
            continue;
          }
          if (!ink || ink.progress <= 0 || ink.width <= 0) continue;
          // The node's CSS padding can exceed the box of a near-horizontal
          // stroke. A viewBox would recenter it in the enlarged DOM rectangle.
          // Draw directly in local coordinates and allow caps past either end.
          const root = vector("svg", {});
          Object.assign(root.style, full);
          const attrs = {
            fill: "none",
            stroke: ink.color,
            "stroke-width": ink.width,
            "stroke-linecap": ink.cap,
            "stroke-linejoin": ink.join,
            ...(ink.progress < 1
              ? { pathLength: 1, "stroke-dasharray": ink.progress + " 1" }
              : {}),
          };
          root.append(
            a.controlPoints?.length
              ? vector("path", { d: linePath(a.controlPoints), ...attrs })
              : o.shape === "circle" || o.shape === "ellipse"
                ? vector("ellipse", {
                    cx: o.w / 2,
                    cy: o.h / 2,
                    rx: o.w / 2,
                    ry: o.h / 2,
                    ...attrs,
                  })
                : vector("rect", {
                    width: o.w,
                    height: o.h,
                    rx: o.style?.radius ?? 10,
                    ...attrs,
                  }),
          );
          this.add(node, root);
        } else if (k === "write" || k === "trace")
          style(node, "clip-path", inset("left", a.reverse ? 1 - r : r));
      }
    }
  }
  draw(frame: Frame) {
    for (const id of frame.state.order) {
      const o = frame.state.elements[id],
        items = frame.motion?.get(id);
      if (!items && !o["x-appearance"]) continue;
      const el = this.scene.nodes.get(id);
      if (el && el.style.display !== "none" && el.dataset.batched === undefined)
        this.object(frame, el, id, o, items ?? []);
      const line = this.scene.lines.get(id);
      if (!line || line.style.display === "none") continue;
      const path = line.firstElementChild as SVGPathElement;
      const appearance = o["x-appearance"];
      if (appearance?.dash)
        this.style(
          path,
          "stroke-dasharray",
          appearance.dash / Math.max(1, path.getTotalLength()) + "",
        );
      if (appearance?.glow && !(frame.quality! >= 2))
        this.style(
          path,
          "filter",
          "drop-shadow(0 0 " +
            px(appearance.glow) +
            " " +
            (appearance.color ?? "currentColor") +
            ")",
        );
      if (appearance?.gradient) {
        const key =
          "stroke" + ++this.uid + "-" + id.replace(/[^a-z0-9_-]/gi, "");
        const grad = vector("linearGradient", {
          id: key,
          gradientUnits: "userSpaceOnUse",
          x1: 0,
          y1: 0,
          x2: this.scene.deck.width,
          y2: 0,
        });
        grad.append(
          vector("stop", {
            offset: 0,
            "stop-color": appearance.color ?? o.style?.color ?? "#528ee7",
          }),
          vector("stop", { offset: 1, "stop-color": appearance.gradient }),
        );
        this.add(line, grad);
        this.style(path, "stroke", "url(#" + key + ")");
      }
      for (const m of items ?? []) {
        const { a, r } = m;
        if (a.kind === "flow") {
          const step = (a.dash ?? 8) / Math.max(1, path.getTotalLength());
          this.style(path, "stroke-dasharray", step + " " + step);
          this.style(
            path,
            "stroke-dashoffset",
            String((a.reverse ? 1 : -1) * r * (a.rate ?? 1)),
          );
        }
        if (a.kind === "glow")
          this.style(
            path,
            "filter",
            "drop-shadow(0 0 " +
              px((a.intensity ?? 1) * 8) +
              " " +
              (a.color ?? "#5ecbff") +
              ")",
          );
      }
    }
    this.parts.commit(this.style);
  }
}
