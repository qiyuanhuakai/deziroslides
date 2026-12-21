import type { Dataset, Column, Row } from "./data";
import type { Obj } from "./plan";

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
    CSS.supports("color", c) &&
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
function put<K extends keyof SVGElementTagNameMap>(
  parent: SVGElement | undefined,
  tag: K,
  attrs: Obj,
  text?: string,
) {
  const el = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
  if (text != null) el.textContent = text;
  parent?.append(el);
  return el;
}
export function chart(o: Obj, data: Dataset, config: Obj) {
  const width = o.w,
    height = o.h;
  const root = put(undefined, "svg", {
    viewBox: "0 0 " + width + " " + height,
    width: "100%",
    height: "100%",
    role: "img",
    "aria-label": o["x-alt"] ?? data.title ?? "Chart",
  });
  if (!data.rows.length || !data.columns.length) return root;
  const type = config.chartType ?? "bar",
    pie = type === "pie",
    scatter = type === "scatter";
  const palette: string[] = config.palette?.length
    ? config.palette
    : o["x-chartColors"]?.length
      ? o["x-chartColors"]
      : fallback;
  const hue = (index: number) =>
    paint(palette[index % palette.length], fallback[index % fallback.length]);
  const key = data.columns.find((c) => c.id === config.x) ?? data.columns[0];
  let series: Column[] = config.series?.length
    ? config.series
        .map((id: string) => data.columns.find((c) => c.id === id))
        .filter(Boolean)
    : data.columns.slice(1);
  if (pie) series = series.slice(0, 1);
  const rows = data.rows.filter(
    (r) => !config.filter || config.filter.includes(r.id),
  );
  const size = Math.max(
    9,
    Math.min(o.style?.fontSize ?? 20, height / 10, width / 15),
  );
  const ink = paint(o.style?.color, "#16213b");
  const value = (row: Row, col: Column) => {
    const v = row.values?.[col.id];
    return v == null || v === "" ? NaN : Number(v);
  };
  const label = (row: Row) => String(row.values?.[key.id] ?? "");
  const text = (
    x: number,
    y: number,
    s: string,
    anchor = "start",
    opts: Obj = {},
  ) =>
    put(
      root,
      "text",
      { x, y, fill: ink, "text-anchor": anchor, "font-size": size, ...opts },
      s,
    );
  const line = (
    x1: number,
    y1: number,
    x2: number,
    y2: number,
    opacity = 0.22,
  ) =>
    put(root, "line", {
      x1,
      y1,
      x2,
      y2,
      stroke: ink,
      "stroke-opacity": opacity,
    });
  const title = (col: Column) =>
    col.title + (col.unit ? " (" + col.unit + ")" : "");
  if (!series.length || !rows.length) return root;
  const tag = (g: SVGElement, r: Row, c: Column, i: number) => {
    g.dataset.item = r.id;
    g.dataset.series = c.id;
    if (Number.isFinite(value(r, c))) g.dataset.numeric = String(value(r, c));
    const focus = config.emphasis;
    g.setAttribute(
      "opacity",
      String(
        (config.hidden?.includes(r.id)
          ? 0
          : focus?.length && !focus.includes(r.id)
            ? 0.28
            : 1) * Math.min(1, Math.max(0, config.itemOpacity?.[r.id] ?? 1)),
      ),
    );
    put(
      g,
      "title",
      {},
      label(r) + " · " + title(c) + " " + numberText(value(r, c)),
    );
    return paint(config.colors?.[r.id], hue(i));
  };
  if (pie) {
    const col = series[0],
      positive = rows
        .map((row) => value(row, col))
        .map((n) => (n > 0 && Number.isFinite(n) ? n : 0));
    const total = positive.reduce((a, b) => a + b, 0);
    if (!total) return root;
    const cx = width * 0.29,
      cy = height * 0.51,
      radius = Math.min(width * 0.24, height * 0.43);
    let start = -Math.PI / 2;
    const at = (t: number) =>
      [cx + Math.cos(t) * radius, cy + Math.sin(t) * radius].join(" ");
    positive.forEach((n, i) => {
      const r = rows[i],
        angle = (n / total) * Math.PI * 2,
        end = start + angle;
      const g = put(root, "g", {}),
        fill = tag(g, r, col, i);
      if (n === total) put(g, "circle", { cx, cy, r: radius, fill });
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
          fill,
          stroke: "white",
          "stroke-width": 1.5,
        });
      start = end;
      const left = width * 0.59,
        step = Math.min((height - size * 2) / positive.length, size * 1.7),
        y = (height - (positive.length - 1) * step) / 2 + i * step;
      put(root, "circle", {
        cx: left,
        cy: y - size * 0.29,
        r: size * 0.27,
        fill,
      });
      text(left + size * 0.65, y, label(r), "start", {
        "font-size": Math.min(size, step * 0.78),
      });
      text(width - size * 0.6, y, ((n / total) * 100).toFixed(1) + "%", "end", {
        "font-size": Math.min(size, step * 0.78),
      });
    });
    return root;
  }
  const domain = (nums: number[], zero: boolean) => {
    let min = zero ? 0 : Infinity,
      max = zero ? 0 : -Infinity;
    for (const v of nums)
      if (Number.isFinite(v)) {
        min = Math.min(min, v);
        max = Math.max(max, v);
      }
    if (!Number.isFinite(min + max)) return [0, 1];
    if (min === max) {
      min -= 0.5;
      max += 0.5;
    }
    const unit = 10 ** Math.floor(Math.log10(max - min) - 0.5);
    return [Math.floor(min / unit) * unit, Math.ceil(max / unit) * unit];
  };
  const [low, high] = domain(
    series.flatMap((c) => rows.map((r) => value(r, c))),
    !scatter,
  );
  const [xmin, xmax] = domain(
    rows.map((r) => value(r, key)),
    false,
  );
  const left = Math.min(
    width * 0.26,
    Math.max(
      3.5,
      Math.max(numberText(low).length, numberText(high).length) * 0.62 + 1,
    ) * size,
  );
  const right = width - (scatter ? size * 1.7 : size * 0.7),
    top = config.legend === false ? size : size * 2.4,
    bottom = height - size * (scatter ? 2.7 : 1.9);
  const step = (right - left) / rows.length;
  const y = (n: number) => bottom - ((bottom - top) * (n - low)) / (high - low);
  const x = (r: Row, i: number) =>
    scatter
      ? left + ((value(r, key) - xmin) / (xmax - xmin)) * (right - left)
      : left + (i + 0.5) * step;
  for (let i = 0; i <= 4; i++) {
    const tick = low + ((high - low) * i) / 4;
    line(left, y(tick), right, y(tick), tick === 0 ? 0.5 : 0.13);
    text(left - size * 0.55, y(tick) + size * 0.28, numberText(tick), "end", {
      "font-size": size * 0.85,
    });
    if (scatter)
      text(
        left + ((right - left) * i) / 4,
        bottom + size * 1.15,
        numberText(xmin + ((xmax - xmin) * i) / 4),
        "middle",
        { "font-size": size * 0.85 },
      );
  }
  if (scatter)
    text((left + right) / 2, height - size * 0.2, title(key), "middle");
  else {
    const skip = Math.max(1, Math.ceil((3 * size) / step));
    rows.forEach((r, i) => {
      if (i % skip === 0)
        text(x(r, i), bottom + size * 1.18, label(r), "middle", {
          "font-size": size * 0.9,
        });
    });
  }
  series.forEach((col, k) => {
    const color = hue(k),
      labelX = left + ((right - left) / series.length) * k;
    if (config.legend !== false) {
      put(root, "rect", {
        x: labelX,
        y: size * 0.64,
        width: size * 0.99,
        height: size * 0.55,
        rx: size * 0.09,
        fill: color,
      });
      text(labelX + size * 1.4, size * 1.2, title(col), "start", {
        "font-size": size * 0.9,
      });
    }
    let segment = "";
    const pts: SVGElement[] = [];
    rows.forEach((row, i) => {
      const n = value(row, col),
        cx = x(row, i),
        cy = y(n);
      if (!Number.isFinite(n + cx + cy)) {
        segment += " ";
        return;
      }
      const g = put(undefined, "g", {}),
        fill = tag(g, row, col, k);
      pts.push(g);
      if (type === "bar") {
        g.dataset.zero = String(y(0));
        const w = (step * 0.73) / series.length;
        put(g, "rect", {
          x: cx - step * 0.365 + k * w,
          y: Math.min(cy, y(0)),
          width: w * 0.91,
          height: Math.abs(y(0) - cy),
          rx: Math.min(3, w * 0.1),
          fill,
        });
      } else {
        if (type === "line")
          segment +=
            (!segment || segment.endsWith(" ") ? "M" : "L") +
            cx +
            " " +
            cy +
            ",";
        put(g, "circle", {
          cx,
          cy,
          r: Math.max(3, size * (scatter ? 0.28 : 0.21)),
          fill,
          stroke: "white",
          "stroke-width": 1.2,
        });
      }
      if (config.values)
        put(
          g,
          "text",
          {
            x: cx,
            y: cy - size * 0.5,
            "font-size": size * 0.83,
            fill: ink,
            "text-anchor": "middle",
          },
          numberText(n),
        );
    });
    if (segment.trim())
      put(root, "path", {
        d: segment.replaceAll(",", " ").trim(),
        stroke: color,
        "stroke-width": Math.max(2, size * 0.15),
        fill: "none",
        "stroke-linejoin": "round",
      });
    root.append(...pts);
  });
  return root;
}
