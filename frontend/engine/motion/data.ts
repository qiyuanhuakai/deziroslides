import { clamp, mix, type MotionFrame } from "./types";
import { curve, staggered, dataStagger } from "./math";
import type { Obj } from "../plan";
import type { Dataset } from "../data";

// The baseline, scale and labels come from values in the source series.
// Never infer a value from the height of a rendered rectangle.
export function seriesFor(o: Obj, column?: string) {
  const d = o["x-dataset"] as Dataset | undefined;
  if (!d?.columns?.length) return [];
  const c = o["x-data"] ?? {},
    key = c.x ?? d.columns[0].id;
  const value = column ?? c.series?.[0] ?? d.columns[1]?.id;
  const col = d.columns.find((v) => v.id === value);
  const seen = new Set<string>();
  return d.rows
    .filter((r) => !c.filter || c.filter.includes(r.id))
    .map((row) => {
      const x = row.values?.[value],
        v = x == null || String(x).trim() === "" ? NaN : Number(x);
      const duplicate = seen.has(row.id);
      seen.add(row.id);
      return {
        id: row.id,
        label: String(row.values?.[key] ?? row.id),
        v,
        duplicate,
        unit: col?.unit ?? "",
        text: Number.isFinite(v) ? String(x) : "–",
      };
    });
}
export type DataPoint = ReturnType<typeof seriesFor>[number];
export function chartDomain(data: DataPoint[]) {
  const v = data.map((p) => p.v).filter(Number.isFinite);
  const min = Math.min(...v, 0),
    max = Math.max(...v, 0);
  const raw = Math.max(0.00000001, (max - min) / 5),
    power = 10 ** Math.floor(Math.log10(raw));
  const unit = ([1, 2, 2.5, 5, 10].find((x) => raw <= power * x) ?? 10) * power;
  const lo = Math.floor(min / unit) * unit,
    hi = Math.ceil(max / unit) * unit || (!min ? unit : 0);
  return {
    min: lo,
    max: hi,
    unit,
    span: hi - lo,
    peak: v.length ? Math.max(...v) : NaN,
  };
}
export type CellPair = { key: [number, number]; value: [number, number] };
export function dataPose(
  index: number,
  N: number,
  v: number,
  domain: ReturnType<typeof chartDomain>,
  form: string,
  from: string,
  r: number,
  w: number,
  h: number,
  cells?: CellPair,
) {
  const rowForm = (kind: string) => kind === "table" || kind === "summary";
  if (!rowForm(from) && !rowForm(form))
    return {
      ...polarPose(index, N, v, domain, form, from, r, w, h),
      table: 0,
      summary: 0,
    };
  const pose = (kind: string) => {
    const q = polarPose(index, N, v, domain, kind, kind, 1, w, h);
    const base = { ...q, table: 0, summary: 0 };
    if (!rowForm(kind)) return base;
    const pitch = (h * 0.94) / (N + 1);
    const y = h * 0.03 + pitch * (1.5 + index);
    if (kind === "table") {
      const [tx, ty] = cells?.value ?? [w * 0.73, y],
        [kx, ky] = cells?.key ?? [w * 0.27, y];
      return {
        ...base,
        table: 1,
        x: tx,
        y: ty + pitch * 0.36,
        bw: w * 0.39,
        height: pitch * 0.72,
        tx,
        ty,
        kx,
        ky,
        p: 0,
        angle: 0,
      };
    }
    const zero = w * (0.255 - (0.49 * domain.min) / domain.span);
    return {
      ...base,
      summary: 1,
      x: zero,
      y,
      bw: pitch * 0.58,
      height: (w * 0.49 * (Number.isFinite(v) ? v : 0)) / domain.span,
      angle: Math.PI / 2,
      tx: w * 0.862,
      ty: y,
      kx: w * 0.133,
      ky: y,
      p: 1,
    };
  };
  const start = pose(from),
    end = pose(form);
  if (r <= 0) return start;
  if (r >= 1) return end;
  for (const k of Object.keys(start) as (keyof typeof start)[])
    start[k] = mix(start[k], end[k], r);
  return start;
}

function polarPose(
  index: number,
  N: number,
  v: number,
  domain: ReturnType<typeof chartDomain>,
  form: string,
  from: string,
  r: number,
  w: number,
  h: number,
) {
  const n = Math.max(1, N),
    step = (w * 0.83125) / n;
  const width = Math.min(step * 0.865, h * 0.202);
  const bars = (s: string) =>
    s === "bars" || s === "radial" || s === "summary" ? 1 : 0;
  const wheel = mix(+(from === "radial"), +(form === "radial"), r);
  const p = mix(bars(from), bars(form), r),
    value = Number.isFinite(v) ? v : 0;
  const scale = (h * 0.79661) / domain.span,
    base = h * 0.79661 + domain.min * scale;
  const cx = w / 2,
    cy = h * 0.48814;
  const a = (index - (n - 1) / 2) * ((Math.PI * 2) / n),
    angle = a * wheel;
  const inner =
    Math.min(h * 0.14068, w * 0.17) + (-domain.min / domain.span) * h * 0.14;
  // Evaluate the near-flat limit without dividing by an epsilon. Even
  // sub-frame seeks near 0 or 1 must never collapse bars into the centre.
  const radius = mix((step * n) / (2 * Math.PI), inner, wheel);
  const x = wheel
    ? cx + (Math.sin(angle) / wheel) * radius
    : cx + (index - (n - 1) / 2) * step;
  const y = wheel
    ? mix(base, cy - inner, wheel) -
      Math.min(h * 0.22034, w * 0.097) * Math.sin(Math.PI * wheel) +
      radius * ((2 * Math.sin(angle / 2) ** 2) / wheel)
    : mix(h * 0.54237, base, p);
  const height = mix(
    mix(h * 0.18983, scale * value, p),
    (Math.min(h * 0.19153, w * 0.15) * value) / domain.span,
    wheel,
  );
  const bw = mix(
    mix(width, Math.min(step * 0.587, h * 0.135), p),
    Math.min((inner * 4) / n, h * 0.05424),
    wheel,
  );
  const sign = value < 0 ? -1 : 1;
  const offset = mix(-h * 0.09492, h * 0.05254 * sign, p);
  const dist = height + offset;
  const tx = x + Math.sin(angle) * dist,
    ty = y - Math.cos(angle) * dist;
  // At the two horizontal extremes a numeric label and the key share
  // a baseline. Reserve a small gutter, even for the longest bar.
  const l = Math.min(h * (0.42373 + 0.025 * Math.sin(a) ** 4), w * 0.41);
  const kx = mix(x, cx + Math.sin(a) * l, wheel),
    ky = mix(y + h * 0.07627, cy - Math.cos(a) * l, wheel);
  return {
    x,
    y,
    bw,
    height,
    angle,
    tx,
    ty,
    kx,
    ky,
    wheel,
    p,
    base,
    scale,
    inner,
    cx,
    cy,
    step,
  };
}
// Positions, labels, colors and easing are shared by the HTML and MyGo
// painters. Rendering never estimates data from projected bar heights.
export function chartMotion(
  o: Obj,
  frames: MotionFrame[],
  cells?: Map<string, CellPair>,
) {
  const shape = frames.findLast((m) => m.a.kind === "dataMorph");
  if (!shape) return;
  const { a } = shape,
    w = o.w,
    h = o.h;
  const d = seriesFor(o, a.columnId),
    domain = chartDomain(d);
  const n = d.length,
    ink = o.style?.color ?? "#334155";
  const from = a.fromForm ?? "cards",
    form = a.form ?? "bars";
  const max = frames.findLast((m) => m.a.kind === "max");
  const highlight = max
    ? max.a.hold
      ? max.r
      : Math.sin(Math.PI * max.raw)
    : 0;
  const peak = domain.peak;
  const selected = o["x-data"]?.colors ?? {};
  const pos = dataPose(0, n, 0, domain, form, from, shape.r, w, h);
  const rowHeight = (h * 0.94) / (n + 1),
    dense =
      ["table", "summary"].includes(form) ||
      ["table", "summary"].includes(from);
  const tableInk = ink;
  const raw = o["x-dataset"] as Dataset | undefined;
  const cols = raw?.columns ?? [];
  const title = cols.find((c) => c.id === o["x-data"]?.x) ?? cols[0];
  const metric =
    cols.find((c) => c.id === (a.columnId ?? o["x-data"]?.series?.[0])) ??
    cols[1];

  const items = d.map((row, i) => {
    const r = a.dataOrder?.length
      ? dataStagger(a, row.id, shape.raw, shape.duration)
      : curve(
          a,
          staggered(shape.raw, shape.duration, i, n, a.staggerMs ?? 0),
          true,
        );
    const q = dataPose(
      i,
      n,
      row.v,
      domain,
      form,
      from,
      r,
      w,
      h,
      cells?.get(row.id),
    );
    const tabular = q.table + q.summary;
    const top = Math.min(0, -q.height),
      len = Math.abs(q.height);
    const focus = row.v === peak && Number.isFinite(row.v);
    const color = focus
      ? (max?.a.color ?? a.endColor ?? "#ffb950")
      : (selected[row.id] ?? a.color ?? "#2373b9");
    const present = Number.isFinite(row.v);
    const size = mix(
      Math.min(h * mix(0.05763, 0.03898, q.wheel), q.step * 0.28),
      Math.min(rowHeight * 0.52, h * 0.06),
      tabular,
    );
    const content = present
      ? (a.precision == null ? row.text : row.v.toFixed(a.precision)) +
        (a.unit ?? row.unit)
      : "–";

    return {
      id: row.id,
      label: row.label,
      q,
      tabular,
      top,
      len,
      focus,
      color,
      present,
      size,
      content,
    };
  });
  return {
    d,
    domain,
    n,
    ink,
    from,
    form,
    highlight,
    pos,
    rowHeight,
    dense,
    tableInk,
    title,
    metric,
    w,
    h,
    max,
    items,
  };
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
  draw(o: Obj, frames: MotionFrame[], cells?: Map<string, CellPair>) {
    const model = chartMotion(o, frames, cells);
    if (!model) return;
    const {
      d,
      domain,
      n,
      ink,
      from,
      form,
      highlight,
      pos,
      rowHeight,
      dense,
      tableInk,
      title,
      metric,
      w,
      h,
      max,
      items,
    } = model;
    const key = [
      dense,
      !!cells,
      title?.title,
      metric?.title,
      form,
      from,
      w,
      h,
      domain.min,
      domain.max,
      domain.unit,
      n,
      ink,
      d.map((s) => s.id).join(","),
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
        for (const [i, s] of [title?.title, metric?.title].entries()) {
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
    for (const [i, row] of d.entries()) {
      let v = this.values.get(row.id);
      if (!v) {
        v = this.newValue(row.id);
        this.values.set(row.id, v);
      }
      const { q, tabular, top, len, focus, color, present, size, content } =
        items[i];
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
        this.max.textContent = max?.a.label ?? "MAX";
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
