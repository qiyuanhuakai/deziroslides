// Sampling is bounded in screen space. A failed estimate never emits the
// chord for that interval. A gap survives clipping, joins and serialization.
export type XY = { x: number; y: number };
export type Domain = [number, number];
export type Vertex = XY & { move?: boolean; close?: boolean };
export type Viewport = { x: number; y: number; w: number; h: number };
export type Probe = XY & { phases?: number[] };
const good = (p: XY | undefined): p is XY =>
  !!p &&
  Number.isFinite(p.x) &&
  Number.isFinite(p.y) &&
  Math.max(Math.abs(p.x), Math.abs(p.y)) < 1e15;

export function clipped(box: Viewport, a: XY, b: XY): [XY, XY] | undefined {
  if (!good(a) || !good(b)) return;
  const dx = b.x - a.x,
    dy = b.y - a.y;
  let low = 0,
    high = 1;
  function slab(v: number, d: number, min: number, max: number) {
    if (!d) return v >= min && v <= max;
    const u = (min - v) / d,
      w = (max - v) / d;
    low = Math.max(low, Math.min(u, w));
    high = Math.min(high, Math.max(u, w));
    return low <= high;
  }
  if (
    !slab(a.x, dx, box.x, box.x + box.w) ||
    !slab(a.y, dy, box.y, box.y + box.h)
  )
    return;
  return [
    { x: a.x + low * dx, y: a.y + low * dy },
    { x: a.x + high * dx, y: a.y + high * dy },
  ];
}

export class LineBuilder {
  points: Vertex[] = [];
  join = false;
  constructor(readonly box: Viewport) {}
  break() {
    this.join = false;
  }
  add(a: XY, b: XY, connect = true) {
    const p = clipped(this.box, a, b);
    if (!p) {
      this.break();
      return;
    }
    const [x, y] = p,
      prev = this.points.at(-1);
    if (
      !connect ||
      !this.join ||
      !prev ||
      Math.hypot(prev.x - x.x, prev.y - x.y) > 1e-5
    )
      this.points.push({ ...x, move: true });
    this.points.push(y);
    this.join = connect;
  }
}

// Compare both a midpoint and a non-dyadic probe. Phase tracking also
// disallows aliasing of periodic functions at dyadic multiples of pi.
export function sampleGraph(
  range: Domain,
  breaks: number[],
  box: Viewport,
  evaluate: (t: number) => Probe | undefined,
  tolerance = 0.65,
  maxSamples = 2048,
) {
  const out = new LineBuilder(box);
  const edges = [
    range[0],
    ...new Set(
      breaks.filter((t) => t > range[0] && t < range[1]).sort((a, b) => a - b),
    ),
    range[1],
  ];
  let samples = 0,
    uncertain = 0,
    domainGaps = 0;
  const cap = Math.min(4096, Math.max(8, Math.floor(maxSamples)));
  const get = (t: number) => {
    if (samples >= cap) return;
    samples++;
    const p = evaluate(t);
    return good(p) ? (p as Probe) : undefined;
  };
  function uncertainGap() {
    uncertain++;
    out.break();
  }
  function refine(
    l: number,
    r: number,
    a: Probe | undefined,
    b: Probe | undefined,
    depth: number,
  ) {
    if (samples + 2 > cap) {
      uncertainGap();
      return;
    }
    const mid = l + (r - l) * 0.5,
      q = 0.3819660112501051;
    const c = get(mid),
      d = get(l + (r - l) * q);
    if (!a && !b && !c && !d) {
      domainGaps++;
      out.break();
      return;
    }
    if (a && b && c && d) {
      const maxX = box.x + box.w,
        maxY = box.y + box.h;
      if (
        [a, b, c, d].every((v) => v.x < box.x) ||
        [a, b, c, d].every((v) => v.x > maxX) ||
        [a, b, c, d].every((v) => v.y < box.y) ||
        [a, b, c, d].every((v) => v.y > maxY)
      ) {
        if (!a.phases?.length) {
          out.break();
          return;
        }
      }
      const error = (p: XY, u: number) =>
        Math.hypot(p.x - a.x - (b.x - a.x) * u, p.y - a.y - (b.y - a.y) * u);
      const stable = (a.phases ?? []).every((v, i) => {
        const end = b.phases?.[i] ?? v;
        return (
          Math.abs(v - end) <= Math.PI * 0.5 &&
          Math.abs(v - (c.phases?.[i] ?? v)) <= Math.PI * 0.5 &&
          Math.abs(v - (d.phases?.[i] ?? v)) <= Math.PI * 0.5
        );
      });
      if (stable && Math.max(error(c, 0.5), error(d, q)) <= tolerance) {
        out.add(a, b);
        return;
      }
    }
    if (depth >= 16 || mid === l || mid === r) {
      if (!a || !b || !c || !d) {
        domainGaps++;
        out.break();
      } else uncertainGap();
      return;
    }
    refine(l, mid, a, c, depth + 1);
    refine(mid, r, c, b, depth + 1);
  }
  for (let i = 1; i < edges.length; i++) {
    out.break();
    const from = edges[i - 1],
      to = edges[i],
      n = Math.max(1, Math.min(16, Math.floor(cap / (6 * edges.length))));
    let start = from,
      a = get(from);
    for (let j = 1; j <= n; j++) {
      if (samples >= cap) {
        uncertainGap();
        break;
      }
      const end = j === n ? to : from + ((to - from) * j) / n,
        b = get(end);
      refine(start, end, a, b, 0);
      a = b;
      start = end;
    }
  }
  return { points: out.points, samples, uncertain, domainGaps };
}

export function localPoints(box: Viewport, points: Vertex[]): Vertex[] {
  return points.map((p) => ({
    x: (p.x - box.x) / box.w,
    y: (p.y - box.y) / box.h,
    ...(p.move ? { move: true } : {}),
    ...(p.close ? { close: true } : {}),
  }));
}
