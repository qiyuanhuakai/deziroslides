import type { DisplayData } from "../../engine/data";
import type { Dataset, Column, Row } from "../../engine/data";
import type { Obj } from "./plan";
import { curve, staggered, dataStagger } from "./motion/math";
import { clamp, type MotionFrame } from "../../engine/motion/types";

const fallback = [
  "#2257b5",
  "#087f71",
  "#b95718",
  "#8653be",
  "#408ba6",
  "#a34069",
];
function paint(c: unknown, def: string) {
  return typeof c === "string" &&
    (typeof CSS !== "undefined"
      ? CSS.supports("color", c)
      : /^(?:#[0-9a-f]{3,8}|[a-z]+|rgba?\([\d,. %]+\))$/i.test(c)) &&
    !c.includes("var(")
    ? c
    : def;
}
function numberText(n: number) {
  if (n === 0) return "0";
  return Math.abs(n) >= 1e5 || Math.abs(n) < 0.001
    ? n.toExponential(1)
    : String(+n.toPrecision(4));
}
// The same chart geometry feeds the standalone player and MyGo. Labels are
// always plain text. The native SVG adapter never imports user markup.
type Graphic = { tag: string; attrs: Obj; children: Graphic[]; text?: string };
function put(
  parent: Graphic | undefined,
  tag: string,
  attrs: Obj,
  text?: string,
): Graphic {
  const g: Graphic = { tag, attrs, text, children: [] };
  parent?.children.push(g);
  return g;
}
export function chart(o: Obj, data: Dataset, config: Obj) {
  const build = (g: Graphic): SVGElement => {
    const node = document.createElementNS("http://www.w3.org/2000/svg", g.tag);
    for (const [k, v] of Object.entries(g.attrs))
      node.setAttribute(k, String(v));
    if (g.text != null) node.textContent = g.text;
    for (const child of g.children) node.append(build(child));
    return node as SVGElement;
  };
  return build(plot(o, data, config)) as SVGSVGElement;
}
export function chartSVG(
  o: Obj,
  data: Dataset,
  config: Obj,
  frames?: MotionFrame[],
  observer?: Observer,
) {
  const escape = (t: unknown) =>
    String(t)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;");
  const write = (g: Graphic): string => {
    if (g.tag === "title") return "";
    const attrs = Object.entries(g.attrs)
      .filter(
        ([k]) => !k.startsWith("data-") && k !== "aria-label" && k !== "role",
      )
      .map(([k, v]) => " " + k + '="' + escape(v) + '"')
      .join("");
    return (
      "<" +
      g.tag +
      attrs +
      ">" +
      (g.text == null ? "" : escape(g.text)) +
      g.children.map(write).join("") +
      "</" +
      g.tag +
      ">"
    );
  };
  const model = plot(o, data, config, observer);
  if (observer && observer.noImage) return "";
  if (frames?.length) applyChartMotion(model, frames);
  model.attrs.xmlns = "http://www.w3.org/2000/svg";
  model.attrs.width = o.w;
  model.attrs.height = o.h;
  return write(model);
}
export type ChartPart = {
  key: string;
  kind: string;
  series?: string;
  row?: string;
  column?: string;
  auto?: string;
  text?: string;
  box: number[];
  path?: number[];
  style?: Obj;
  angle?: number;
  shape?: string;
};
type Observer = {
  noImage?: boolean;
  parts?: ChartPart[];
  warnings?: string[];
  hide?: string;
};
export function chartKey(kind: string, series = "", row = "") {
  return JSON.stringify([kind, series, row]);
}
function numeric(v: unknown, d: number, lo = -1e6, hi = 1e6) {
  const n = Number(v);
  return v != null && v !== "" && Number.isFinite(n)
    ? Math.max(lo, Math.min(hi, n))
    : d;
}
function formatValue(v: number, fmt: Obj = {}) {
  const mul = fmt.percent ? 100 : 1;
  const n = v * mul,
    p = Math.floor(numeric(fmt.precision, -1, -1, 12));
  return (
    (p >= 0 ? n.toFixed(p) : numberText(n)) +
    (fmt.percent ? "%" : "") +
    String(fmt.unit ?? "")
  );
}
function estimatedLength(s: string, size: number) {
  let at = 0;
  for (const c of s)
    at +=
      c.codePointAt(0)! > 255
        ? 1
        : /[il.,:;'1 ]/.test(c)
          ? 0.34
          : /[WM@%]/.test(c)
            ? 0.9
            : 0.61;
  return at * size;
}
function chartStroke(s: Obj, color: string, strokeWidth: number) {
  const n = numeric(s.lineWidth, strokeWidth, 0, 68);
  return {
    stroke: paint(s.border, color),
    "stroke-width": s.lineStyle === "none" ? 0 : n,
    ...(s.lineStyle === "dash"
      ? { "stroke-dasharray": 4 * n + " " + 2 * n }
      : s.lineStyle === "dot"
        ? { "stroke-dasharray": n + " " + 2 * n }
        : {}),
  };
}
function drawMarker(
  g: Graphic,
  shape: string,
  x: number,
  y: number,
  r: number,
  attrs: Obj,
) {
  if (shape === "none") return;
  if (shape === "square") {
    put(g, "rect", {
      x: x - r,
      y: y - r,
      width: 2 * r,
      height: 2 * r,
      ...attrs,
    });
    return;
  }
  if (shape === "diamond" || shape === "triangle") {
    const d =
      "M" +
      x +
      " " +
      (y - r) +
      " L" +
      (x + r) +
      " " +
      (shape === "triangle" ? y + r : y) +
      (shape === "diamond" ? " L" + x + " " + (y + r) : "") +
      " L" +
      (x - r) +
      " " +
      (shape === "triangle" ? y + r : y) +
      " Z";
    put(g, "path", { d, ...attrs });
    return;
  }
  put(g, "circle", { cx: x, cy: y, r, ...attrs });
}

function plot(o: Obj, data: Dataset, config: DisplayData, observe?: Observer) {
  const width = numeric(o.w, 800, 1, 1e5),
    height = numeric(o.h, 450, 1, 1e5);
  const root = put(undefined, "svg", {
    viewBox: "0 0 " + width + " " + height,
    width: "100%",
    height: "100%",
    role: "img",
    "aria-label": o["x-alt"] ?? data.title ?? "Chart",
  });
  const add = (part: ChartPart) => {
    if (observe?.parts) observe.parts.push(part);
  };
  const warn = (code: string) => {
    if (observe?.warnings && !observe.warnings.includes(code))
      observe.warnings.push(code);
  };
  const configFor = (kind: string, col = "", row = ""): Obj =>
    config.partStyles?.[chartKey(kind, col, row)] ?? {};
  const ink = paint(o.style?.color, "#16213b");
  const area = (kind: string, box: number[]) => {
    const a = configFor(kind);
    const [x, y, w, h] = box;
    if (a.bg || a.border)
      put(root, "rect", {
        x,
        y,
        width: w,
        height: h,
        fill: paint(a.bg, "none"),
        ...chartStroke(a, a.border ? ink : "none", 1),
      });
    add({ kind, key: chartKey(kind), box, style: a });
  };
  area("chartArea", [0, 0, width, height]);
  const type = config.chartType ?? "bar",
    pie = type === "pie",
    scatter = type === "scatter";
  const palette: string[] =
    Array.isArray(config.palette) && config.palette.length
      ? config.palette
      : o["x-chartColors"]?.length
        ? o["x-chartColors"]
        : fallback;
  const hue = (index: number) =>
    paint(palette[index % palette.length], fallback[index % fallback.length]);
  const key = data.columns.find((c) => c.id === config.x) ?? data.columns[0];
  if (!data.rows.length || !key) {
    warn("noData");
    return root;
  }
  let series: Column[] =
    Array.isArray(config.series) && config.series.length
      ? config.series
          .map((id: string) => data.columns.find((c) => c.id === id))
          .filter((c): c is Column => !!c)
      : data.columns.filter((c) => c.id !== key.id);
  let rows = data.rows.filter(
    (r) => !Array.isArray(config.filter) || config.filter.includes(r.id),
  );
  if (!rows.length || !series.length) {
    warn("noData");
    return root;
  }
  if (config.transpose) {
    const original = rows;
    rows = series.map((c) => ({
      id: c.id,
      values: Object.fromEntries([
        [key.id, c.title],
        ...original.map((r) => [r.id, r.values?.[c.id] ?? ""]),
      ]),
    }));
    series = original.map((r) => ({
      id: r.id,
      title: String(r.values?.[key.id] ?? r.id),
    }));
  }
  if (pie) {
    if (series.length > 1) warn("firstSeries");
    series = series.slice(0, 1);
  }
  const value = (row: Row, col: Column) => {
    const v = row.values?.[col.id];
    return v == null || v === "" ? NaN : Number(v);
  };
  const label = (row: Row) => String(row.values?.[key.id] ?? "");
  const title = (col: Column) =>
    col.title + (col.unit ? " (" + col.unit + ")" : "");
  const size = Math.max(
    9,
    Math.min(numeric(o.style?.fontSize, 20, 1, 2048), height / 10, width / 15),
  );
  if (size + 1 < numeric(o.style?.fontSize, 20)) warn("tight");
  const marker = (col: Column, i: number) => ({
    ...config.seriesStyles?.[col.id],
    ...configFor("series", col.id),
    fallback: hue(i),
  });
  const tag = (g: Graphic, row: Row, col: Column, i: number) => {
    g.attrs["data-item"] = row.id;
    g.attrs["data-series"] = col.id;
    if (Number.isFinite(value(row, col)))
      g.attrs["data-numeric"] = String(value(row, col));
    const focus = config.emphasis;
    g.attrs.opacity = String(
      (config.hidden?.includes(row.id)
        ? 0
        : focus?.length && !focus.includes(row.id)
          ? 0.28
          : 1) * numeric(config.itemOpacity?.[row.id], 1, 0, 1),
    );
    put(
      g,
      "title",
      {},
      label(row) + " · " + title(col) + " " + numberText(value(row, col)),
    );
    const base = marker(col, i),
      point = configFor("point", col.id, row.id);
    return {
      ...base,
      ...point,
      bg: paint(
        point.bg,
        paint(config.colors?.[row.id], paint(base.bg, base.fallback)),
      ),
    };
  };
  const tx = (
    kind: string,
    x: number,
    y: number,
    auto: string,
    align = "left",
    factor = 1,
    col = "",
    row = "",
    column = "",
    parent = root,
    angle = 0,
  ) => {
    const key = chartKey(kind, col, row);
    const own = configFor(kind, col, row);
    const st = { ...configFor(kind), ...own };
    const raw = config.labelOverrides?.[key];
    const text = typeof raw === "string" ? raw : auto;
    const fontSize = numeric(st.fontSize, size * factor, 1, 2048);
    const fontWeight = numeric(
      st.fontWeight,
      kind === "chartTitle" ? 650 : 400,
      100,
      900,
    );
    const inkText = paint(st.color, ink);
    x += numeric(st.dx, 0);
    y += numeric(st.dy, 0);
    align = st.textAlign ?? align;
    angle = numeric(st.angle, angle, -360, 360);
    const attr: Obj = {
      x,
      y,
      fill: inkText,
      "font-size": fontSize,
      "font-weight": fontWeight,
      "text-anchor":
        align === "center" ? "middle" : align === "right" ? "end" : "start",
    };
    if (st.italic) attr["font-style"] = "italic";
    if (st.underline) attr["text-decoration"] = "underline";
    if (st.fontFamily || o.style?.fontFamily)
      attr["font-family"] = String(st.fontFamily || o.style.fontFamily);
    if (angle) attr.transform = "rotate(" + angle + " " + x + " " + y + ")";
    if (observe?.hide !== key) put(parent, "text", attr, text);
    if (observe?.parts || observe?.warnings) {
      const w = Math.max(0.55 * fontSize, estimatedLength(text, fontSize));
      const l = x - (align === "center" ? w / 2 : align === "right" ? w : 0);
      const box = [l, y - fontSize, w, fontSize * 1.27];
      if (
        !angle &&
        (l < -0.5 ||
          l + w > width + 0.5 ||
          y > height + 1 ||
          y - fontSize < -0.5)
      )
        warn("tight");
      add({
        key,
        kind,
        series: col,
        row,
        column,
        auto,
        text,
        box,
        shape: "text",
        angle,
        path: [x, y],
        style: {
          ...st,
          fontSize,
          fontWeight,
          color: inkText,
          fontFamily: attr["font-family"],
          textAlign: align,
        },
      });
    }
  };
  const line = (
    x1: number,
    y1: number,
    x2: number,
    y2: number,
    alpha = 0.22,
    st: Obj = {},
  ) =>
    put(root, "line", {
      x1,
      y1,
      x2,
      y2,
      ...chartStroke(st, ink, 1),
      "stroke-opacity": alpha,
    });
  const name = (what: string) =>
    typeof config[what] === "string" &&
    config["show" + what[0].toUpperCase() + what.slice(1)] !== false
      ? config[what]
      : "";
  let startY = 0,
    endY = height;
  if (name("title")) {
    const h = numeric(configFor("chartTitle").fontSize, size * 1.22, 1, 2048);
    tx("chartTitle", width / 2, h * 1.05, name("title"), "center", 1.22);
    startY = h * 1.42;
  }
  for (const k of ["source", "note"]) {
    if (name(k)) {
      const h = numeric(configFor(k).fontSize, size * 0.79, 1, 2048);
      tx(k, size * 0.52, endY - h * 0.32, name(k), "left", 0.79);
      endY -= h * 1.48;
    }
  }
  if (endY - startY < size * 3) {
    warn("tight");
    endY = Math.max(endY, startY + size * 3);
  }
  const fy = config.axisY ?? {},
    fx = config.axisX ?? {};
  const showLegend = config.legend !== false,
    showGrid = config.grid !== false;
  const addSeries = (
    col: Column,
    box: number[],
    shape: string,
    path: number[] = [],
    i = 0,
  ) => {
    const style = marker(col, i);
    add({
      kind: "series",
      key: chartKey("series", col.id),
      series: col.id,
      box,
      shape,
      path,
      style: { ...style, bg: paint(style.bg, style.fallback) },
    });
  };
  if (pie) {
    const col = series[0],
      positive = rows
        .map((r) => value(r, col))
        .map((n) => (n > 0 && Number.isFinite(n) ? n : 0));
    const total = positive.reduce((a, b) => a + b, 0);
    if (!total) {
      warn("noData");
      return root;
    }
    const h = endY - startY,
      cx = width * (showLegend ? 0.29 : 0.5),
      cy = startY + h * 0.51,
      radius = Math.min(width * (showLegend ? 0.24 : 0.43), h * 0.43);
    let start = ((numeric(config.startAngle, 0) - 90) * Math.PI) / 180;
    const at = (t: number) =>
      [cx + Math.cos(t) * radius, cy + Math.sin(t) * radius].join(" ");
    const step = Math.min((h - size * 2) / positive.length, size * 1.7);
    if (showLegend && step < 0.94 * size) warn("tight");
    area("plotArea", [cx - radius, cy - radius, radius * 2, radius * 2]);
    addSeries(col, [cx - radius, cy - radius, radius * 2, radius * 2], "area");
    positive.forEach((n, i) => {
      const row = rows[i],
        angle = (n / total) * Math.PI * 2,
        end = start + angle;
      const g = put(root, "g", {}),
        st = tag(g, row, col, i);
      const attrs = { fill: st.bg, ...chartStroke(st, "white", 1.5) };
      if (n === total) put(g, "circle", { cx, cy, r: radius, ...attrs });
      else if (n)
        put(g, "path", {
          d:
            "M " +
            cx +
            " " +
            cy +
            " L " +
            at(start) +
            " A " +
            radius +
            " " +
            radius +
            " 0 " +
            (angle > Math.PI ? 1 : 0) +
            " 1 " +
            at(end) +
            " Z",
          ...attrs,
        });
      if (n)
        add({
          key: chartKey("point", col.id, row.id),
          kind: "point",
          series: col.id,
          row: row.id,
          column: col.id,
          shape: "arc",
          box: [cx - radius, cy - radius, radius * 2, radius * 2],
          path: [cx, cy, radius, start, end],
          style: st,
        });
      const mid = (start + end) / 2;
      start = end;
      if (showLegend) {
        const left = width * 0.59,
          y = startY + (h - (positive.length - 1) * step) / 2 + i * step;
        put(root, "circle", {
          cx: left,
          cy: y - size * 0.29,
          r: size * 0.27,
          fill: st.bg,
        });
        tx(
          "legend",
          left + size * 0.65,
          y,
          label(row),
          "left",
          Math.max(0.72, Math.min(1, (step * 0.78) / size)),
          col.id,
          row.id,
          key.id,
        );
        tx(
          "share",
          width - size * 0.6,
          y,
          ((n / total) * 100).toFixed(1) + "%",
          "right",
          Math.max(0.72, Math.min(1, (step * 0.78) / size)),
          col.id,
          row.id,
          col.id,
        );
      }
      if (config.values && n)
        tx(
          "value",
          cx + Math.cos(mid) * radius * 0.62,
          cy + Math.sin(mid) * radius * 0.62,
          formatValue(n, fy),
          "center",
          0.83,
          col.id,
          row.id,
          col.id,
          g,
        );
    });
    return root;
  }
  const domain = (nums: number[], zero: boolean, fmt: Obj) => {
    let lo = zero ? 0 : Infinity,
      hi = zero ? 0 : -Infinity;
    for (const v of nums)
      if (Number.isFinite(v)) {
        lo = Math.min(lo, v);
        hi = Math.max(hi, v);
      }
    if (!Number.isFinite(lo + hi)) {
      lo = 0;
      hi = 1;
      warn("noData");
    }
    if (lo === hi) {
      lo -= 0.5;
      hi += 0.5;
    }
    const unit = 10 ** Math.floor(Math.log10(hi - lo) - 0.5);
    const a = numeric(fmt.min, Math.floor(lo / unit) * unit, -1e100, 1e100),
      b = numeric(fmt.max, Math.ceil(hi / unit) * unit, -1e100, 1e100);
    if (a >= b) {
      warn("axisRange");
      return [lo, hi];
    }
    return [a, b];
  };
  const errorOffset = (row: Row, col: Column) => {
    const field = config.errors?.[col.id] || config.errorColumn;
    const err = field ? Number(row.values?.[field]) : NaN;
    return config.errorBars && err > 0 && Number.isFinite(err) ? err : 0;
  };
  const [low, high] = domain(
    series.flatMap((c) =>
      rows.flatMap((r) => {
        const n = value(r, c),
          d = errorOffset(r, c);
        return d ? [n - d, n + d] : [n];
      }),
    ),
    !scatter,
    fy,
  );
  const [xmin, xmax] = scatter
    ? domain(
        rows.map((r) => value(r, key)),
        false,
        fx,
      )
    : [0, 1];
  const ticks = (fmt: Obj, lo: number, hi: number) => {
    const delta = numeric(fmt.step, 0, 0, 1e100);
    if (delta > 0 && (hi - lo) / delta <= 128)
      return Array.from(
        { length: Math.floor((hi - lo) / delta + 1e-7) + 1 },
        (_, i) => lo + i * delta,
      );
    if (delta > 0) warn("tight");
    return [0, 1, 2, 3, 4].map((i) => lo + ((hi - lo) * i) / 4);
  };
  const showX = config.axes !== false && fx.visible !== false,
    showY = config.axes !== false && fy.visible !== false;
  const yName = name("yTitle"),
    xName =
      name("xTitle") ||
      (scatter && config.showXTitle !== false ? title(key) : "");
  const left = Math.min(
    width * 0.38,
    Math.min(
      width * 0.26,
      Math.max(
        3.5,
        Math.max(formatValue(low, fy).length, formatValue(high, fy).length) *
          0.62 +
          1,
      ) * size,
    ) + (yName ? 1.35 * size : 0),
  );
  const right = Math.max(left + 2, width - size * (scatter ? 1.7 : 0.7));
  if (showLegend) {
    const needed = series.map((col) => {
      const id = chartKey("legend", col.id);
      const v = config.labelOverrides?.[id] ?? title(col);
      return Math.max(
        size * 3,
        estimatedLength(
          String(v),
          numeric(configFor("legend", col.id).fontSize, size * 0.9, 1, 2048),
        ) +
          size * 2.35,
      );
    });
    const each = (right - left) / series.length,
      wrapped = needed.some((n) => n > each);
    let at = left,
      row = 0;
    series.forEach((col, k) => {
      if (wrapped && at > left && at + needed[k] > right) {
        row++;
        at = left;
      }
      const x = wrapped ? at : left + each * k,
        y = startY + row * size * 1.42;
      const st = configFor("legend", col.id);
      const color = paint(marker(col, k).bg, hue(k));
      put(root, "rect", {
        x: x + numeric(st.dx, 0),
        y: y + size * 0.64 + numeric(st.dy, 0),
        width: size * 0.99,
        height: size * 0.55,
        rx: size * 0.09,
        fill: color,
      });
      tx(
        "legend",
        x + size * 1.4,
        y + size * 1.2,
        title(col),
        "left",
        0.9,
        col.id,
        "",
        col.id,
      );
      at += needed[k];
    });
    startY += row * size * 1.42;
  }
  const top = startY + (showLegend ? size * 2.4 : size);
  const bottom = Math.max(top + 2, endY - size * (xName ? 3.04 : 1.9));
  if (bottom - top < size * 3 || bottom > endY - size) warn("tight");
  const step = (right - left) / rows.length;
  const y = (n: number) => bottom - ((bottom - top) * (n - low)) / (high - low);
  const x = (r: Row, i: number) =>
    scatter
      ? left + ((value(r, key) - xmin) / (xmax - xmin)) * (right - left)
      : left + (i + 0.5) * step;
  const clipped = (n: number) => Math.min(bottom, Math.max(top, n));
  area("plotArea", [left, top, right - left, bottom - top]);
  const yTicks = ticks(fy, low, high);
  if (showGrid) {
    const st = configFor("grid"),
      coords: number[] = [];
    for (const tick of yTicks) {
      const yy = y(tick);
      line(left, yy, right, yy, tick === 0 ? 0.5 : 0.19, st);
      coords.push(left, yy, right, yy);
    }
    add({
      key: chartKey("grid"),
      kind: "grid",
      shape: "lines",
      box: [left, top, right - left, bottom - top],
      path: coords,
      style: st,
    });
  }
  const axisLine = (
    id: string,
    x1: number,
    y1: number,
    x2: number,
    y2: number,
  ) => {
    const st = configFor(id);
    line(x1, y1, x2, y2, 0.58, st);
    add({
      key: chartKey(id),
      kind: id,
      shape: "lines",
      box: [x1, y1, Math.max(1, x2 - x1), Math.max(1, y2 - y1)],
      path: [x1, y1, x2, y2],
      style: st,
    });
  };
  if (showY) {
    axisLine("yAxis", left, top, left, bottom);
    if (fy.ticks !== false)
      for (const tick of yTicks)
        tx(
          "yTick",
          left - size * 0.55,
          y(tick) + size * 0.28,
          formatValue(tick, fy),
          "right",
          0.85,
          "",
          String(+tick.toPrecision(8)),
        );
    if (yName)
      tx(
        "yTitle",
        size * 1.12,
        (top + bottom) / 2,
        yName,
        "center",
        1,
        "",
        "",
        "",
        root,
        -90,
      );
  }
  if (showX) {
    axisLine("xAxis", left, bottom, right, bottom);
    if (fx.ticks !== false) {
      if (scatter) {
        for (const tick of ticks(fx, xmin, xmax))
          tx(
            "xTick",
            left + ((right - left) * (tick - xmin)) / (xmax - xmin),
            bottom + size * 1.15,
            formatValue(tick, fx),
            "center",
            0.85,
            "",
            String(+tick.toPrecision(8)),
          );
      } else {
        const skip = Math.max(1, Math.ceil((3 * size) / step));
        if (skip > 1) warn("tight");
        rows.forEach((row, i) => {
          if (i % skip === 0)
            tx(
              "xTick",
              x(row, i),
              bottom + size * 1.18,
              label(row),
              "center",
              0.9,
              "",
              row.id,
              key.id,
            );
        });
      }
    }
    if (xName)
      tx(
        "xTitle",
        (left + right) / 2,
        endY - size * 0.27,
        xName,
        "center",
        1,
        "",
        "",
        key.id,
      );
  }
  const gap = numeric(config.gap, 0.27, 0, 0.96);
  series.forEach((col, k) => {
    const base = marker(col, k),
      color = paint(base.bg, hue(k));
    const pts: Graphic[] = [],
      pieces: number[] = [];
    let path = "",
      prior: number[] | undefined;
    const marks: ChartPart[] = [];
    let x1 = Infinity,
      x2 = -Infinity,
      y1 = Infinity,
      y2 = -Infinity;
    rows.forEach((row, i) => {
      const n = value(row, col),
        cx = x(row, i),
        cy = y(n);
      if (
        !Number.isFinite(n + cx + cy) ||
        cx < left - 0.01 ||
        cx > right + 0.01 ||
        cy < top - 0.01 ||
        cy > bottom + 0.01
      ) {
        if (Number.isFinite(n) || scatter) warn("outOfRange");
        prior = undefined;
        return;
      }
      const g = put(undefined, "g", {}),
        st = tag(g, row, col, k);
      pts.push(g);
      let box: number[],
        shape = "rect",
        at = cx;
      if (type === "bar") {
        const zero = clipped(y(0));
        g.attrs["data-zero"] = String(zero);
        const w = (step * (1 - gap)) / series.length;
        const x0 = cx - (step * (1 - gap)) / 2 + k * w,
          y0 = Math.min(cy, zero),
          h = Math.abs(zero - cy);
        at = x0 + w * 0.455;
        put(g, "rect", {
          x: x0,
          y: y0,
          width: w * 0.91,
          height: h,
          rx: Math.min(3, w * 0.1),
          fill: st.bg,
          ...chartStroke(st, st.border ? ink : "none", st.border ? 1 : 0),
        });
        box = [x0, y0, w * 0.91, Math.max(0.5, h)];
      } else {
        if (type === "line" && base.lineStyle !== "none") {
          path += (prior ? " L" : " M") + cx + " " + cy;
          if (prior) pieces.push(...prior, cx, cy);
          prior = [cx, cy];
        }
        const r =
          numeric(
            st.markerSize,
            Math.max(3, size * (scatter ? 0.28 : 0.21)) * 2,
            1,
            300,
          ) * 0.5;
        shape = st.marker ?? "circle";
        drawMarker(g, shape, cx, cy, r, {
          fill: st.bg,
          ...chartStroke(
            {
              ...st,
              lineWidth:
                st.outlineWidth ?? (type === "line" ? 1.2 : st.lineWidth),
              lineStyle: st.outlineStyle,
            },
            "white",
            1.2,
          ),
        });
        box = [cx - r, cy - r, r * 2, r * 2];
      }
      x1 = Math.min(x1, box[0]);
      x2 = Math.max(x2, box[0] + box[2]);
      y1 = Math.min(y1, box[1]);
      y2 = Math.max(y2, box[1] + box[3]);
      if (observe?.parts)
        marks.push({
          key: chartKey("point", col.id, row.id),
          kind: "point",
          series: col.id,
          row: row.id,
          column: col.id,
          shape,
          box,
          style: st,
        });
      const d = errorOffset(row, col);
      if (d) {
        const top = clipped(y(n + d)),
          end = clipped(y(n - d)),
          width = size * 0.25;
        const props = chartStroke(
          configFor("errorBar", col.id, row.id),
          ink,
          1.2,
        );
        put(g, "path", {
          d:
            "M" +
            at +
            " " +
            top +
            "L" +
            at +
            " " +
            end +
            "M" +
            (at - width) +
            " " +
            top +
            "H" +
            (at + width) +
            "M" +
            (at - width) +
            " " +
            end +
            "H" +
            (at + width),
          fill: "none",
          ...props,
        });
        if (observe?.parts)
          marks.push({
            key: chartKey("errorBar", col.id, row.id),
            kind: "errorBar",
            series: col.id,
            row: row.id,
            column: col.id,
            shape: "lines",
            box: [at - width, top, 2 * width, end - top],
            path: [at, top, at, end],
            style: props,
          });
      }
      if (config.values)
        tx(
          "value",
          at,
          clipped(y(n + d)) - size * 0.5,
          formatValue(n, fy),
          "center",
          0.83,
          col.id,
          row.id,
          col.id,
          g,
        );
    });
    if (path.trim())
      put(root, "path", {
        d: path.trim(),
        ...chartStroke(
          { ...base, border: base.bg ?? base.border },
          color,
          Math.max(2, size * 0.15),
        ),
        fill: "none",
        "stroke-linejoin": "round",
      });
    root.children.push(...pts);
    if (x2 >= x1) {
      addSeries(
        col,
        [x1, y1, x2 - x1, y2 - y1],
        type === "line" ? "lines" : "area",
        pieces,
        k,
      );
      for (const m of marks) add(m);
    } else warn("noData");
  });
  return root;
}
export function chartDraft(input: Obj) {
  const parts: ChartPart[] = [],
    warnings: string[] = [];
  const svg = chartSVG(input, input.dataset, input.config ?? {}, undefined, {
    noImage: input.image === false,
    parts: input.hits === false ? undefined : parts,
    warnings,
    hide: input.hide,
  });
  return { svg: input.image === false ? undefined : svg, parts, warnings };
}
// Static SVG viewers cannot run the DOM styles used by paintParts. Bake the
// sampled pose into the same chart geometry before serializing it for MyGo.
function applyChartMotion(root: Graphic, frames: MotionFrame[]) {
  const groups = root.children.filter((g) => g.attrs["data-item"] != null);
  if (!groups.length) return;
  const axis = (key: string) =>
    new Map(
      [...new Set(groups.map((g) => g.attrs[key]))].map((v, i) => [v, i]),
    );
  const rows = axis("data-item"),
    cols = axis("data-series");
  for (const { a, r, raw, duration } of frames) {
    const k = a.kind;
    if (k === "line") {
      for (const g of root.children)
        if (g.tag === "path" && g.attrs.fill === "none") {
          const d = plotProgress(g.attrs.d, r);
          if (d) g.attrs.d = d;
          else g.attrs.opacity = 0;
        }
    }
    if (!["line", "rows", "columns", "rowHighlight", "grow", "max"].includes(k))
      continue;
    let peak = -Infinity;
    if (k === "max") {
      for (const { attrs: g } of groups)
        if (
          Number(g.opacity) !== 0 &&
          (!a.columnId || a.columnId === g["data-series"])
        )
          peak = Math.max(peak, Number(g["data-numeric"]));
    }
    for (const [i, g] of groups.entries()) {
      const item = g.attrs["data-item"],
        col = g.attrs["data-series"];
      if ((a.rowId && item !== a.rowId) || (a.columnId && col !== a.columnId))
        continue;
      const ordered = a.dataOrder?.length
        ? dataStagger(a, k === "columns" ? col : item, raw, duration)
        : undefined;
      const row = rows.get(item)!,
        column = cols.get(col)!;
      const idx = k === "columns" ? column : row;
      if (a.index != null && a.index !== idx) continue;
      if (k === "grow" || k === "line") {
        if (k === "grow" && g.attrs["data-zero"] != null) {
          const t =
            ordered ??
            curve(
              a,
              staggered(raw, duration, i, groups.length, a.staggerMs),
              true,
            );
          const base = Number(g.attrs["data-zero"]);
          for (const v of g.children) {
            if (v.tag === "rect") {
              v.attrs.y = base + (v.attrs.y - base) * t;
              v.attrs.height *= t;
              v.attrs.rx = Math.min(v.attrs.rx, v.attrs.height / 2);
            } else if (v.tag === "text") v.attrs.opacity = t;
          }
        } else g.attrs.opacity *= ordered ?? clamp(r * groups.length - i);
      } else if (k === "max" || k === "rowHighlight") {
        if (
          k === "max"
            ? Number(g.attrs["data-numeric"]) !== peak
            : !a.rowId && a.index == null && row !== 0
        )
          continue;
        const t = a.hold ? r : Math.sin(Math.PI * r);
        if (t > 0.001)
          for (const v of g.children)
            if (["rect", "path", "circle"].includes(v.tag)) {
              v.attrs.stroke = paint(
                a.color,
                k === "max" ? "#ffb950" : "#ffd265",
              );
              v.attrs["stroke-width"] = 3 * t;
            }
      } else {
        const count = k === "columns" ? cols.size : rows.size;
        const t =
          ordered != null
            ? ordered
            : a.index != null || a.rowId || a.columnId
              ? r
              : curve(
                  a,
                  staggered(
                    raw,
                    duration,
                    idx,
                    count,
                    a.staggerMs || Math.round((duration / count) * 0.68),
                  ),
                  true,
                );
        g.attrs.opacity *= t;
      }
    }
  }
}

// Only the M/L segments emitted by plot() occur here. A missing datum
// starts another subpath and contributes no length to the animation.
function plotProgress(d: string, r: number) {
  if (r >= 1) return d;
  if (r <= 0) return "";
  const points = Array.from(d.matchAll(/([ML])([^ ]+) +([^ ]+)/g), (m) => ({
    move: m[1] === "M",
    x: +m[2],
    y: +m[3],
    len: 0,
  }));
  let total = 0;
  for (let i = 1; i < points.length; i++) {
    const p = points[i],
      q = points[i - 1];
    if (!p.move) {
      p.len = Math.hypot(p.x - q.x, p.y - q.y);
      total += p.len;
    }
  }
  let left = total * r,
    path = "";
  for (const [i, p] of points.entries()) {
    const prior = points[i - 1];
    if (left <= 0) break;
    if (p.move || p.len <= left) {
      path += (p.move ? "M" : "L") + p.x + " " + p.y + " ";
      left -= p.len;
    } else {
      path +=
        "L" +
        (prior.x + ((p.x - prior.x) * left) / p.len) +
        " " +
        (prior.y + ((p.y - prior.y) * left) / p.len);
      break;
    }
  }
  return path.trim();
}
