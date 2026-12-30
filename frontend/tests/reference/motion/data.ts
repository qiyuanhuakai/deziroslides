import { clamp, mix, type MotionFrame } from "../../../engine/motion/types";
import { curve, staggered, dataStagger } from "./math";
import type { Obj } from "../plan";
import type { Dataset } from "../../../engine/data";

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
