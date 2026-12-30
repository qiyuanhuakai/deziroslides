import type { Obj } from "../plan";
import { mix } from "./types";

export type CellPair = { key: [number, number]; value: [number, number] };
type Pose = Record<
  | "x"
  | "y"
  | "tx"
  | "ty"
  | "kx"
  | "ky"
  | "bw"
  | "height"
  | "base"
  | "scale"
  | "wheel"
  | "table"
  | "summary"
  | "cx"
  | "cy"
  | "inner"
  | "p"
  | "angle"
  | "step",
  number
>;
export interface DataPlot {
  ink: string;
  title: string;
  metric: string;
  keyId: string;
  valueId: string;
  maxLabel: string;
  from: string;
  form: string;
  highlight: number;
  domain: { min: number; max: number; unit: number; span: number };
  pos: Pose;
  items: {
    id: string;
    label: string;
    q: Pose;
    color: string;
    focus: boolean;
    present: boolean;
    size: number;
    content: string;
    v: number;
  }[];
}
const ns = "http://www.w3.org/2000/svg";
function attr(node: Element, data: Obj) {
  for (const k in data)
    if (node.getAttribute(k) !== String(data[k]))
      node.setAttribute(k, String(data[k]));
}
function append<K extends keyof SVGElementTagNameMap>(
  parent: Element,
  tag: K,
  attrs: Obj = {},
) {
  const node = document.createElementNS(ns, tag);
  attr(node, attrs);
  parent.append(node);
  return node;
}
let seq = 0;
export class DataShape {
  readonly svg = document.createElementNS(ns, "svg");
  private labels = append(this.svg, "g");
  private grid = append(this.svg, "g");
  private radial = append(this.svg, "g");
  private rows = append(this.svg, "g");
  private max = append(this.svg, "text", {
    "text-anchor": "middle",
    "font-weight": "600",
  });
  private values = new Map<string, ReturnType<typeof this.newValue>>();
  private key = "";
  constructor() {
    this.svg.classList.add("motion-chart");
    Object.assign(this.svg.style, {
      position: "absolute",
      inset: "0",
      width: "100%",
      height: "100%",
      overflow: "visible",
      pointerEvents: "none",
    });
    attr(this.svg, {
      role: "img",
      "text-anchor": "middle",
      "dominant-baseline": "central",
    });
  }
  private newValue(id: string) {
    const g = append(this.svg, "g", { "data-item": id });
    const ref = "motion-bar-" + ++seq;
    const grad = append(append(g, "defs"), "linearGradient", {
      id: ref,
      x1: "0%",
      x2: "0%",
      y1: "0%",
      y2: "100%",
    });
    const start = append(grad, "stop", {
      offset: 0,
      "stop-color": "currentColor",
      "stop-opacity": 0.86,
    });
    const end = append(grad, "stop", {
      offset: 1,
      "stop-color": "currentColor",
      "stop-opacity": 0.22,
    });
    const bar = append(g, "g");
    const box = append(bar, "rect", { fill: "url(#" + ref + ")" });
    const stripe = append(bar, "rect", { fill: "currentColor" });
    const value = append(g, "text", { "font-weight": "700", "data-value": id });
    const label = append(g, "text", { "data-key": id });
    return { g, bar, box, stripe, value, label, start, end };
  }
  draw(o: Obj, model: DataPlot, cells?: Map<string, CellPair>) {
    const { domain, ink, from, form, highlight, pos, title, metric, items } =
      model;
    const w = o.w,
      h = o.h,
      n = items.length;
    const rowHeight = (h * 0.94) / (n + 1);
    const dense =
      ["table", "summary"].includes(form) ||
      ["table", "summary"].includes(from);
    const tableInk = ink;
    const key = [
      dense,
      !!cells,
      title,
      metric,
      form,
      from,
      w,
      h,
      domain.min,
      domain.max,
      domain.unit,
      n,
      ink,
      items.map((s) => s.id).join(","),
    ].join("/");
    if (this.key !== key) {
      this.key = key;
      for (const item of this.values.values()) item.g.remove();
      this.values.clear();
      this.grid.replaceChildren();
      this.radial.replaceChildren();
      this.labels.replaceChildren();
      this.rows.replaceChildren();
      if (dense) {
        const lines = append(this.rows, "g", {
          stroke: tableInk,
          "stroke-opacity": 0.24,
        });
        for (let i = 0; i <= n; i++) {
          const y = h * 0.03 + (i + 1) * rowHeight;
          append(lines, "line", { x1: w * 0.024, x2: w * 0.976, y1: y, y2: y });
        }
        const table =
          form === "table" || (from === "table" && form !== "summary");
        if (table)
          append(lines, "line", {
            x1: w * 0.5,
            x2: w * 0.5,
            y1: h * 0.03,
            y2: h * 0.97,
          });
        else {
          const zero = w * (0.255 - (0.49 * domain.min) / domain.span);
          append(lines, "line", {
            x1: zero,
            x2: zero,
            y1: h * 0.03 + rowHeight,
            y2: h * 0.97,
            "stroke-opacity": 0.68,
          });
        }
        for (const [i, s] of [title, metric].entries()) {
          append(this.rows, "text", {
            x: w * (table ? [0.27, 0.73] : [0.133, 0.862])[i],
            y: h * 0.03 + 0.5 * rowHeight,
            "font-size": Math.min(rowHeight * 0.46, h * 0.05),
            "font-weight": 600,
            fill: ink,
          }).textContent = String(s ?? "");
        }
      }
      attr(this.svg, {
        viewBox: "0 0 " + w + " " + h,
        "aria-label": o["x-alt"] ?? o["x-dataset"]?.title ?? "Chart",
      });
      for (let j = 0; j <= 12; j++) {
        const v = domain.min + domain.unit * j;
        if (
          v > domain.max + domain.unit * 0.0001 ||
          (v === domain.max && domain.min === 0 && j > 3)
        )
          break;
        const y = pos.base - v * pos.scale;
        append(this.grid, "line", {
          x1: w * 0.082,
          x2: w * 0.918,
          y1: y,
          y2: y,
          stroke: ink,
          "stroke-opacity": v ? 0.22 : 0.5,
          "stroke-width": v === 0 ? 2 : 1,
        });
        append(this.grid, "text", {
          x: w * 0.067,
          y,
          fill: ink,
          opacity: 0.74,
          "font-size": h * 0.03051,
        }).textContent = String(+v.toPrecision(5));
      }
      for (const r of [pos.inner, pos.inner + h * 0.095, pos.inner + h * 0.19])
        append(this.radial, "circle", {
          cx: pos.cx,
          cy: pos.cy,
          r,
          fill: "none",
          stroke: ink,
          "stroke-opacity": 0.3,
        });
      append(this.radial, "text", {
        x: pos.cx,
        y: pos.cy,
        fill: ink,
        "font-size": h * 0.04,
      }).textContent = String(n);
    }
    attr(this.grid, { opacity: pos.p * (1 - pos.wheel) * (1 - pos.summary) });
    attr(this.rows, { opacity: pos.summary + (cells ? 0 : pos.table) });
    attr(this.radial, { opacity: pos.wheel });
    attr(this.max, { opacity: 0 });
    let announced = false;
    for (const [i, row] of items.entries()) {
      let v = this.values.get(row.id);
      if (!v) {
        v = this.newValue(row.id);
        this.values.set(row.id, v);
      }
      const { focus, color, present, size, content } = row;
      let q = row.q;
      const tabular = q.table + q.summary,
        top = Math.min(0, -q.height),
        len = Math.abs(q.height);
      // Native table cells and HTML table cells have different font metrics.
      // Apply only the measured offset at the table end of the Go pose.
      const cell = cells?.get(row.id);
      if (cell && q.table) {
        const dy = h * 0.03 + rowHeight * (1.5 + i);
        const tx = (cell.value[0] - w * 0.73) * q.table,
          ty = (cell.value[1] - dy) * q.table;
        q = {
          ...q,
          x: q.x + tx,
          y: q.y + ty,
          tx: q.tx + tx,
          ty: q.ty + ty,
          kx: q.kx + (cell.key[0] - w * 0.27) * q.table,
          ky: q.ky + (cell.key[1] - dy) * q.table,
        };
      }
      attr(v.g, { color, "data-numeric": present ? row.v : "missing" });
      attr(v.bar, {
        transform:
          "translate(" +
          q.x +
          " " +
          q.y +
          ") rotate(" +
          (q.angle * 180) / Math.PI +
          ")",
        opacity: present ? 1 - q.table : 0,
      });
      attr(v.box, {
        x: -q.bw / 2,
        y: top,
        width: q.bw,
        height: len,
        rx: Math.min(h * 0.02, len / 4, q.bw / 3),
      });
      attr(v.stripe, {
        x: -q.bw / 2,
        y: q.height >= 0 ? top : len - Math.min(3, len),
        width: q.bw,
        height: Math.min(3, len),
        rx: 1.5,
      });
      attr(v.value, {
        x: q.tx,
        y: q.ty,
        "font-size": size,
        fill:
          q.table > 0.35 || !present ? tableInk : q.p < 0.7 ? "#092335" : color,
        "paint-order": "stroke",
        stroke: q.p < 0.7 && present ? color : "#10293c",
        "stroke-width": q.p > 0.2 && q.p < 0.94 ? size * 0.135 : 0,
        "stroke-linejoin": "round",
      });
      attr(v.label, {
        x: q.kx,
        y: q.ky,
        fill: ink,
        "font-size": mix(
          Math.min(h * mix(0.0407, 0.0305, q.wheel), q.step * 0.24),
          Math.min(rowHeight * 0.49, h * 0.055),
          tabular,
        ),
        opacity: Math.max(0, 1 - 3.95 * q.wheel * (1 - q.wheel)),
      });
      if (v.value.textContent !== content) v.value.textContent = content;
      if (v.label.textContent !== row.label) v.label.textContent = row.label;
      v.value.style.filter =
        focus && highlight > 0
          ? "drop-shadow(0 0 " + highlight * 10 + "px " + color + ")"
          : "";
      if (focus && highlight > 0 && !announced) {
        announced = true;
        this.max.textContent = model.maxLabel;
        attr(this.max, {
          x: q.tx,
          y: q.ty - size * 1.22,
          fill: color,
          opacity: highlight * (1 - q.wheel) * (1 - tabular),
          "font-size": h * 0.032,
        });
      }
    }
  }
}
