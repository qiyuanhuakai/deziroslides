import { evaluate, fail, finite, get, own, type Context } from "./expressions";
import { fork, type State, type Obj } from "./plan";
import {
  LineBuilder,
  localPoints,
  sampleGraph,
  type Domain,
  type XY,
  type Vertex,
  type Viewport,
} from "./graphSampler";

type NumberExpr = number | Obj;
const limits = (v: number, min: number, max: number) =>
  Math.max(min, Math.min(max, v));
const inside = (p: XY, b: Viewport) =>
  p.x >= b.x && p.x <= b.x + b.w && p.y >= b.y && p.y <= b.y + b.h;
const linear = (
  x: number,
  y: number,
  a: number,
  b: number,
  c: number,
  d: number,
) => ({ x: a * x + b * y, y: c * x + d * y });
function lines(
  item: Obj,
  box: Viewport,
  xs: Domain,
  ys: Domain,
  xy: (x: number, y: number) => XY,
) {
  const builder = new LineBuilder(box);
  const grid = item.kind === "grid";
  if (!grid) {
    builder.add(xy(xs[0], 0), xy(xs[1], 0), false);
    builder.add(xy(0, ys[0]), xy(0, ys[1]), false);
  }
  for (const dim of [0, 1]) {
    const [min, max] = dim ? ys : xs,
      step = dim ? (item.yStep ?? 1) : (item.xStep ?? 1);
    if (
      !finite(step) ||
      step <= 0 ||
      !finite((max - min) / step) ||
      (max - min) / step > 200
    )
      fail("DIAGRAM_LIMIT");
    const start = Math.ceil(min / step);
    for (let i = 0; i <= Math.ceil((max - min) / step); i++) {
      const n = (start + i) * step;
      if (n > max + 1e-12) break;
      if (!grid && n === 0) continue;
      if (grid)
        builder.add(
          dim ? xy(xs[0], n) : xy(n, ys[0]),
          dim ? xy(xs[1], n) : xy(n, ys[1]),
          false,
        );
      else {
        const p = dim ? xy(0, n) : xy(n, 0);
        const q = dim ? { x: 5, y: 0 } : { x: 0, y: 5 };
        builder.add(
          { x: p.x - q.x, y: p.y - q.y },
          { x: p.x + q.x, y: p.y + q.y },
          false,
        );
      }
    }
  }
  return builder.points;
}

// A diagram references ordinary scene objects. Geometry and readouts are
// transient projections of this sample. Never mutate a cached Deck state.
export function diagramState(
  state: State,
  diagrams: Obj[],
  context: Context,
  issues: string[],
  viewportScale = 1,
) {
  if (!diagrams?.length) return state;
  const next = fork(state);
  let remaining = 16384;
  const budget = { left: 350000 };
  const update = (id: string, change: Obj) => {
    const src = get(next.elements, id);
    if (src) next.elements[id] = { ...src, ...change };
  };
  const hide = (id: string) => update(id, { visible: false });
  for (const graph of diagrams) {
    const frame = get(state.elements, graph.frameId);
    const box: Viewport = {
      x: frame?.x ?? 0,
      y: frame?.y ?? 0,
      w: frame?.w ?? 1,
      h: frame?.h ?? 1,
    };
    const xs: Domain = graph.xRange ?? [-1, 1],
      ys: Domain = graph.yRange ?? [-1, 1];
    const elements: Obj[] = graph.items ?? [];
    const ids = new Map<string, Obj>(elements.map((o) => [o.id, o]));
    const cache = new Map<string, XY>();
    const visiting = new Set<string>();
    let warning = false;
    const warn = (message: string, id: string) => {
      warning = true;
      issues.push(message + " " + graph.id + "/" + id);
    };
    function number(
      expr: NumberExpr,
      input: Obj = {},
      item?: Obj,
      phases?: number[],
    ) {
      const v = evaluate(expr, {
        ...context,
        input,
        budget,
        phases,
        memberIndex: item?.memberIndex ?? 0,
        point: (id, axis) => {
          const p = point(id);
          return axis === "x" ? p.x : p.y;
        },
      });
      return finite(v) ? v : fail("INVALID_NUMBER");
    }
    function curve(item: Obj, t: number, phases?: number[]): XY {
      if (!item || !finite(t)) return fail("UNDEFINED_POINT");
      const domain = item.domain ?? xs;
      if (t < domain[0] || t > domain[1] || item.breaks?.includes(t))
        return fail("UNDEFINED_POINT");
      const input = { x: t, t };
      if (item.kind === "parametric")
        return {
          x: number(item.x, input, item, phases),
          y: number(item.y, input, item, phases),
        };
      if (item.kind !== "curve") return fail("INVALID_DIAGRAM");
      return { x: t, y: number(item.expr, input, item, phases) };
    }
    function point(id: string): XY {
      if (cache.has(id)) return cache.get(id)!;
      if (visiting.size >= 32 || visiting.has(id)) return fail("BINDING_CYCLE");
      visiting.add(id);
      try {
        const item = ids.get(id);
        if (!item) return fail("DANGLING_POINT");
        let pos: XY;
        if (item.kind === "intersection") {
          const a = ids.get(item.curveId)!,
            b = ids.get(item.otherId)!;
          let [lo, hi] = item.interval as Domain;
          if (
            [...(a.breaks ?? []), ...(b.breaks ?? [])].some(
              (x) => lo <= x && x <= hi,
            )
          )
            return fail("UNDEFINED_POINT");
          const f = (x: number) => curve(a, x).y - curve(b, x).y;
          let fl = f(lo),
            fh = f(hi);
          if (fl * fh > 0) return fail("NO_INTERSECTION");
          for (let i = 0; i < 52; i++) {
            const m = (lo + hi) / 2,
              fm = f(m);
            if (fl * fm <= 0) {
              hi = m;
              fh = fm;
            } else {
              lo = m;
              fl = fm;
            }
          }
          const x = Math.abs(fl) < Math.abs(fh) ? lo : hi;
          if (Math.abs(f(x)) > 1e-6) return fail("NO_INTERSECTION");
          pos = curve(a, x);
        } else if (item.curveId) {
          pos = curve(
            ids.get(item.curveId)!,
            number(item.t ?? item.x, {}, item),
          );
        } else {
          pos = { x: number(item.x, {}, item), y: number(item.y, {}, item) };
        }
        cache.set(id, pos);
        return pos;
      } finally {
        visiting.delete(id);
      }
    }
    let basis = [1, 0, 0, 1];
    const xy = (x: number, y: number, transformed = true): XY => {
      const p = transformed
        ? linear(x, y, basis[0], basis[1], basis[2], basis[3])
        : { x, y };
      const u = box.x + ((p.x - xs[0]) / (xs[1] - xs[0])) * box.w;
      const v = box.y + ((ys[1] - p.y) / (ys[1] - ys[0])) * box.h;
      return finite(u) && finite(v) ? { x: u, y: v } : fail("INVALID_NUMBER");
    };
    try {
      if (graph.frameId && (!frame || box.w <= 0 || box.h <= 0))
        fail("INVALID_FRAME");
      if (graph.matrix) basis = graph.matrix.map((v: NumberExpr) => number(v));
    } catch (e) {
      warn((e as Error).message, "frame");
      for (const item of elements) hide(item.targetId);
    }
    if (!warning)
      for (const item of elements) {
        const id = item.targetId;
        const node = get(state.elements, id);
        if (!node) continue;
        const map = (x: number, y: number) =>
          xy(x, y, item.transform !== false);
        const path = (points: Vertex[], closed = false) => {
          if (points.length < 2) {
            hide(id);
            return;
          }
          update(id, {
            ...box,
            shape: "polyline",
            "x-appearance": {
              ...node["x-appearance"],
              geometry: {
                points: localPoints(box, points),
                closed,
                generated: true,
              },
            },
          });
        };
        try {
          switch (item.kind) {
            case "axes":
            case "grid":
              path(lines(item, box, xs, ys, map));
              break;
            case "curve":
            case "parametric":
            case "area": {
              const source =
                item.kind === "area" ? ids.get(item.curveId)! : item;
              const domain: Domain = item.domain ?? source.domain ?? xs;
              const scale = limits(
                viewportScale * (state.camera.zoom ?? 1),
                0.01,
                100,
              );
              const cap = Math.min(remaining, item.samples ?? 2048);
              if (cap < 8) fail("DIAGRAM_LIMIT");
              const result = sampleGraph(
                domain,
                source.breaks ?? [],
                box,
                (t) => {
                  const phases: number[] = [];
                  try {
                    const p = curve(source, t, phases);
                    return { ...map(p.x, p.y), phases };
                  } catch (e) {
                    if (
                      [
                        "UNDEFINED_POINT",
                        "INVALID_VALUE",
                        "DIVIDE_BY_ZERO",
                        "INVALID_NUMBER",
                      ].includes((e as Error).message)
                    )
                      return;
                    throw e;
                  }
                },
                (item.errorPx ?? 0.65) / scale,
                cap,
              );
              remaining -= result.samples;
              if (result.uncertain) warn("UNCERTAIN_SEGMENT", item.id);
              if (item.kind === "area") {
                const polygon: Vertex[] = [];
                let first: Vertex | undefined, last: Vertex | undefined;
                const baseline = limits(
                  map(0, item.baseline ?? 0).y,
                  box.y,
                  box.y + box.h,
                );
                function finish() {
                  if (first && last)
                    polygon.push(
                      { x: last.x, y: baseline },
                      { x: first.x, y: baseline, close: true },
                    );
                }
                for (const p of result.points) {
                  if (p.move) {
                    finish();
                    first = p;
                  }
                  polygon.push(p);
                  last = p;
                }
                finish();
                path(polygon, true);
              } else path(result.points);
              break;
            }
            case "point":
            case "intersection": {
              const q = point(item.id),
                p = map(q.x, q.y);
              if (!inside(p, box)) {
                hide(id);
                break;
              }
              update(id, { x: p.x - node.w / 2, y: p.y - node.h / 2 });
              break;
            }
            case "vector":
            case "segment":
            case "tangent":
            case "secant": {
              const builder = new LineBuilder(box);
              let p: XY, q: XY;
              if (item.kind === "tangent" || item.kind === "secant") {
                const f = ids.get(item.curveId)!,
                  x = number(item.x, {}, item);
                const dx =
                  item.kind === "tangent"
                    ? (xs[1] - xs[0]) * 1e-5
                    : number(item.delta, {}, item);
                const left = item.kind === "tangent" ? x - dx : x,
                  right = x + dx;
                if (
                  Math.abs(right - left) < 1e-12 ||
                  f.breaks?.some(
                    (b: number) =>
                      b >= Math.min(left, right) && b <= Math.max(left, right),
                  )
                )
                  fail("UNDEFINED_POINT");
                const slope =
                  (curve(f, right).y - curve(f, left).y) / (right - left);
                const y = curve(f, x).y;
                p = map(xs[0], y + (xs[0] - x) * slope);
                q = map(xs[1], y + (xs[1] - x) * slope);
              } else {
                p = map(
                  number(item.startX ?? 0, {}, item),
                  number(item.startY ?? 0, {}, item),
                );
                const end = point(item.id);
                q = map(end.x, end.y);
              }
              builder.add(p, q, false);
              if (
                item.kind === "vector" &&
                inside(q, box) &&
                Math.hypot(p.x - q.x, p.y - q.y) > 1e-6
              ) {
                const a = Math.atan2(q.y - p.y, q.x - p.x);
                for (const s of [-1, 1])
                  builder.add(
                    q,
                    {
                      x: q.x - Math.cos(a + s * 0.47) * 14,
                      y: q.y - Math.sin(a + s * 0.47) * 14,
                    },
                    false,
                  );
              }
              path(builder.points);
              break;
            }
            case "readout": {
              const eq = node["x-kind"] === "equation";
              const key = eq
                ? "x-source"
                : node.type === "shape"
                  ? "text"
                  : "content";
              const raw = String(item.template ?? node[key] ?? "");
              const values: Record<string, string> = Object.create(null);
              for (const slot of item.slots ?? []) {
                const value = number(slot.expr, {}, item);
                values[slot.name] = value
                  .toFixed(slot.digits ?? 2)
                  .replace(/^-0(?=\.0+$|$)/, "0");
              }
              const text = raw.replace(
                /\{\{([a-zA-Z_][a-zA-Z_0-9]*)\}\}/g,
                (_, key) =>
                  own(values, key) ? values[key] : fail("DANGLING_SLOT"),
              );
              if (text.length > 65536) fail("EXPRESSION_LIMIT");
              const patch: Obj = { [key]: text };
              if (item.anchorId) {
                const q = point(item.anchorId),
                  p = map(q.x, q.y);
                if (!inside(p, box)) {
                  hide(id);
                  break;
                }
                patch.x = p.x + (item.offsetX ?? 10);
                patch.y = p.y + (item.offsetY ?? -36);
              }
              update(id, patch);
              break;
            }
            default:
              fail("INVALID_DIAGRAM");
          }
        } catch (e) {
          hide(id);
          warn((e as Error).message, item.id);
        }
      }
    if (graph.warningId) update(graph.warningId, { visible: warning });
  }
  return next;
}
