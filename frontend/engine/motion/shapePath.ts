import type { Obj } from "../plan";

// Editable controls stay cubic throughout alignment and subdivision. Only a
// bounded length lookup uses linear segments, never the drawn shape.
type P = { x: number; y: number };
type V = P & {
  inX?: number;
  inY?: number;
  outX?: number;
  outY?: number;
  move?: boolean;
  close?: boolean;
};
export type ShapeKey = {
  t: number;
  points: V[];
  closed?: boolean;
  trim?: [number, number];
  order?: number[];
  keepStart?: boolean;
};
type Contour = {
  v: V[];
  closed: boolean;
  depth: number;
  center: P;
  size: number;
  index: number;
};
type Cubic = [P, P, P, P];
type Segment = {
  a: Contour;
  b: Contour;
  start: V[];
  end: V[];
  fallback?: boolean;
};
const clamp = (r: number) => Math.min(1, Math.max(0, r));
function lerp(a: P, b: P, t: number): P {
  return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t };
}
function node(p: P): V {
  return { x: p.x, y: p.y };
}
function control(p: V, incoming: boolean): P {
  return incoming
    ? { x: p.inX ?? p.x, y: p.inY ?? p.y }
    : { x: p.outX ?? p.x, y: p.outY ?? p.y };
}
function cubic(a: V, b: V): Cubic {
  if (a.outX == null && b.inX == null)
    return [a, lerp(a, b, 1 / 3), lerp(a, b, 2 / 3), b];
  return [a, control(a, false), control(b, true), b];
}
function split([a, b, c, d]: Cubic, t: number): [Cubic, Cubic] {
  const ab = lerp(a, b, t),
    bc = lerp(b, c, t),
    cd = lerp(c, d, t),
    l = lerp(ab, bc, t),
    r = lerp(bc, cd, t),
    p = lerp(l, r, t);
  return [
    [a, ab, l, p],
    [p, r, cd, d],
  ];
}
function dist(a: P, b: P, w = 1, h = 1) {
  return Math.hypot((b.x - a.x) * w, (b.y - a.y) * h);
}
function signed(v: V[]) {
  let s = 0;
  for (let i = 0; i < v.length; i++) {
    const a = v[i],
      b = v[(i + 1) % v.length];
    s += a.x * b.y - b.x * a.y;
  }
  return s / 2;
}
function includes(v: V[], p: P) {
  let inside = false;
  for (let i = 0, j = v.length - 1; i < v.length; j = i++) {
    const a = v[i],
      b = v[j];
    if (
      a.y > p.y !== b.y > p.y &&
      p.x < ((b.x - a.x) * (p.y - a.y)) / (b.y - a.y) + a.x
    )
      inside = !inside;
  }
  return inside;
}
function reverse(v: V[], closed: boolean) {
  const r = v
    .map((p) => {
      const n = node(p);
      if (p.inX != null) {
        n.outX = p.inX;
        n.outY = p.inY;
      }
      if (p.outX != null) {
        n.inX = p.outX;
        n.inY = p.outY;
      }
      return n;
    })
    .reverse();
  if (closed) r.unshift(r.pop()!);
  return r;
}

// Determine hole parity geometrically, independent of input winding order.
// This handles two-anchor curved holes as well as polygonal cutouts.
function contours(k: ShapeKey): Contour[] {
  const list: Contour[] = [],
    outlines: V[][] = [];
  let v: V[] = [];
  function close() {
    if (v.length < 2) throw Error("SHAPE_CONTOUR");
    const closed = !!(k.closed || v.at(-1)?.close);
    const outline: V[] = [];
    for (let j = 0; j < v.length; j++) {
      const a = v[j],
        b = v[(j + 1) % v.length];
      outline.push(a);
      if ((j + 1 < v.length || closed) && (a.outX != null || b.inX != null)) {
        const c = cubic(a, b);
        for (let t = 1; t < 8; t++) outline.push(split(c, t / 8)[0][3]);
      }
    }
    const center = outline.reduce(
      (p, q) => ({
        x: p.x + q.x / outline.length,
        y: p.y + q.y / outline.length,
      }),
      { x: 0, y: 0 },
    );
    list.push({
      v,
      closed,
      depth: 0,
      center,
      size: Math.abs(signed(outline)),
      index: list.length,
    });
    outlines.push(outline);
    v = [];
  }
  for (const raw of k.points) {
    if (raw.move && v.length) close();
    const p = { ...raw };
    delete p.move;
    v.push(p);
    if (p.close) close();
  }
  if (v.length) close();
  for (const c of list) {
    if (!c.closed) continue;
    for (const q of list)
      if (
        q !== c &&
        q.closed &&
        q.size > c.size &&
        includes(outlines[q.index], c.v[0])
      )
        c.depth++;
    if (signed(outlines[c.index]) < 0 !== (c.depth % 2 === 1))
      c.v = reverse(c.v, true);
  }
  for (const c of list) for (const p of c.v) delete p.close;
  return list;
}
function grow(v: V[], closed: boolean, n: number) {
  const pts = v.map((p) => ({ ...p }));
  while (pts.length < n) {
    let best = -1,
      j = 0;
    for (let i = 0; i < pts.length - (closed ? 0 : 1); i++) {
      const [a, b, c, d] = cubic(pts[i], pts[(i + 1) % pts.length]);
      const score = dist(a, b) + dist(b, c) + dist(c, d);
      if (score > best) {
        best = score;
        j = i;
      }
    }
    const a = pts[j],
      b = pts[(j + 1) % pts.length],
      [l, r] = split(cubic(a, b), 0.5);
    const m = node(l[3]);
    if (a.outX != null || b.inX != null) {
      a.outX = l[1].x;
      a.outY = l[1].y;
      m.inX = l[2].x;
      m.inY = l[2].y;
      m.outX = r[1].x;
      m.outY = r[1].y;
      b.inX = r[2].x;
      b.inY = r[2].y;
    }
    pts.splice(j + 1, 0, m);
  }
  return pts;
}
function paired(a: Contour, b: Contour, fixed: boolean): Segment {
  if (a.closed !== b.closed || a.depth % 2 !== b.depth % 2)
    return { a, b, start: a.v, end: b.v, fallback: true };
  const size = Math.max(a.v.length, b.v.length);
  const v = grow(a.v, a.closed, size);
  let w = grow(b.v, b.closed, size);
  if (!fixed) {
    if (a.closed) {
      let best = Infinity,
        offset = 0;
      for (let k = 0; k < size; k++) {
        let score = 0;
        for (let j = 0; j < size && score < best; j++) {
          const p = v[j],
            q = w[(j + k) % size];
          score += (p.x - q.x) ** 2 + (p.y - q.y) ** 2;
        }
        if (score < best) {
          best = score;
          offset = k;
        }
      }
      w = w.slice(offset).concat(w.slice(0, offset));
    } else if (
      dist(v[0], w.at(-1)!) + dist(v.at(-1)!, w[0]) <
      dist(v[0], w[0]) + dist(v.at(-1)!, w.at(-1)!)
    ) {
      w = reverse(w, false);
    }
  }
  return { a, b, start: v, end: w };
}
// A manual order lists destination subpaths in source order. A missing
// partner shrinks to its own centre; the other contours continue to morph.
function align(left: Contour[], right: Contour[], k: ShapeKey) {
  const out: Segment[] = [],
    used = new Set<number>();
  const shrink = (q: Contour) => ({ ...q, v: q.v.map(() => node(q.center)) });
  for (const a of left) {
    let b: Contour | undefined;
    if (k.order) b = right[k.order[a.index]];
    else {
      let cost = Infinity;
      for (const q of right) {
        if (
          used.has(q.index) ||
          q.closed !== a.closed ||
          a.depth % 2 !== q.depth % 2
        )
          continue;
        const c =
          dist(a.center, q.center) +
          Math.abs(Math.sqrt(a.size) - Math.sqrt(q.size)) +
          Math.abs(a.depth - q.depth);
        if (c < cost) {
          cost = c;
          b = q;
        }
      }
    }
    if (b) used.add(b.index);
    out.push(paired(a, b ?? shrink(a), !!k.keepStart));
  }
  for (const b of right)
    if (!used.has(b.index)) out.push(paired(shrink(b), b, true));
  return out;
}
function interpolate(s: Segment, r: number): Contour {
  if (s.fallback) return r < 0.5 ? s.a : s.b;
  const v = s.start.map((p, i) => {
    const q = s.end[i],
      u: V = lerp(p, q, r);
    if (p.inX != null || q.inX != null) {
      const c = lerp(control(p, true), control(q, true), r);
      u.inX = c.x;
      u.inY = c.y;
    }
    if (p.outX != null || q.outX != null) {
      const c = lerp(control(p, false), control(q, false), r);
      u.outX = c.x;
      u.outY = c.y;
    }
    return u;
  });
  return { ...s.a, v };
}

type Arc = {
  c: Cubic;
  t: number[];
  length: number[];
  span: number;
  index: number;
  curve: boolean;
};
function arc(
  c: Cubic,
  w: number,
  h: number,
  budget: { n: number },
  index: number,
  curve: boolean,
): Arc {
  const t = [0],
    length = [0];
  let span = 0;
  function sample(q: Cubic, a: number, b: number, depth: number) {
    const [l, r] = split(q, 0.5),
      mid = (a + b) / 2;
    // The parameter need not advance linearly even for a straight cubic.
    const deviation = Math.max(
      dist(q[1], lerp(q[0], q[3], 1 / 3), w, h),
      dist(q[2], lerp(q[0], q[3], 2 / 3), w, h),
    );
    if (depth < 11 && budget.n > 0 && deviation > 0.18) {
      budget.n--;
      sample(l, a, mid, depth + 1);
      sample(r, mid, b, depth + 1);
    } else {
      span += dist(q[0], l[3], w, h) + dist(l[3], q[3], w, h);
      t.push(b);
      length.push(span);
    }
  }
  sample(c, 0, 1, 0);
  return { c, t, length, span, index, curve };
}
function at(a: Arc, d: number) {
  if (d <= 0) return 0;
  if (d >= a.span) return 1;
  for (let i = 1; i < a.t.length; i++) {
    if (d <= a.length[i])
      return (
        a.t[i - 1] +
        ((a.t[i] - a.t[i - 1]) * (d - a.length[i - 1])) /
          Math.max(1e-12, a.length[i] - a.length[i - 1])
      );
  }
  return 1;
}

function trimmed(
  paths: Contour[],
  w: number,
  h: number,
  start: number,
  end: number,
) {
  const pieces: Arc[] = [];
  const budget = { n: 8192 };
  let total = 0;
  for (const [i, c] of paths.entries()) {
    for (let j = 0; j < c.v.length - (c.closed ? 0 : 1); j++) {
      const p = c.v[j],
        q = c.v[(j + 1) % c.v.length];
      const edge = arc(
        cubic(p, q),
        w,
        h,
        budget,
        i,
        p.outX != null || q.inX != null,
      );
      total += edge.span;
      pieces.push(edge);
    }
  }
  let pos = 0,
    last = -1;
  const pts: V[] = [];
  for (const a of pieces) {
    const s = start * total - pos,
      e = end * total - pos;
    pos += a.span;
    if (s >= a.span || e <= 0 || a.span <= 1e-12) continue;
    const lo = at(a, s),
      hi = at(a, e);
    if (hi <= lo) continue;
    const v = split(split(a.c, hi)[0], lo / hi)[1];
    if (last !== a.index) {
      const p = node(v[0]);
      if (pts.length) p.move = true;
      pts.push(p);
      last = a.index;
    }
    const p = pts.at(-1)!,
      q = node(v[3]);
    if (a.curve) {
      p.outX = v[1].x;
      p.outY = v[1].y;
      q.inX = v[2].x;
      q.inY = v[2].y;
    }
    pts.push(q);
  }
  return pts;
}

// Keep port identities continuous even at exact key times. Retain authored
// vertex counts between intervals so repeated seeks never grow the model.
function canonicalSegments(keys: ShapeKey[]) {
  const shapes = [contours(keys[0])],
    spans: Segment[][] = [];
  for (let i = 1; i < keys.length; i++) {
    const raw = contours(keys[i]),
      pair = align(shapes[i - 1], raw, keys[i]);
    const next: Contour[] = [];
    for (const p of pair) {
      if (!raw.includes(p.b)) continue;
      let v = p.b.v;
      if (!p.fallback) {
        if (v.length === p.end.length) v = p.end;
        else if (p.b.closed) {
          let best = 0;
          for (let j = 1; j < v.length; j++)
            if (dist(v[j], p.end[0]) < dist(v[best], p.end[0])) best = j;
          v = v.slice(best).concat(v.slice(0, best));
        } else if (dist(v.at(-1)!, p.end[0]) < dist(v[0], p.end[0]))
          v = reverse(v, false);
      }
      next.push({ ...p.b, v });
    }
    spans.push(pair);
    shapes.push(next);
  }
  return { shapes, spans };
}
const cache = new WeakMap<ShapeKey[], ReturnType<typeof canonicalSegments>>();
export function shapeAt(
  keys: ShapeKey[],
  progress: number,
  w: number,
  h: number,
): Obj {
  let data = cache.get(keys);
  if (!data) {
    data = canonicalSegments(keys);
    cache.set(keys, data);
  }
  const t = clamp(progress);
  let i = 0;
  while (i < keys.length - 2 && keys[i + 1].t < t) i++;
  const a = keys[i],
    b = keys[i + 1],
    r = clamp((t - a.t) / (b.t - a.t));
  let paths: Contour[];
  if (r <= 0 || r >= 1) paths = data.shapes[r <= 0 ? i : i + 1];
  else {
    const pair = data.spans[i];
    paths = pair.map((p) => interpolate(p, r));
  }
  const u = (a.trim?.[0] ?? 0) * (1 - r) + (b.trim?.[0] ?? 0) * r;
  const v = (a.trim?.[1] ?? 1) * (1 - r) + (b.trim?.[1] ?? 1) * r;
  if (u > 0 || v < 1) {
    const points = trimmed(paths, w, h, u, v);
    return { points, closed: false, trimmed: true, empty: points.length < 2 };
  }
  const points: V[] = [];
  for (const p of paths) {
    for (let i = 0; i < p.v.length; i++) {
      const vertex = { ...p.v[i] };
      if (points.length > 0 && i === 0) vertex.move = true;
      if (paths.length > 1 && p.closed && i === p.v.length - 1)
        vertex.close = true;
      points.push(vertex);
    }
  }
  return { points, closed: paths.every((p) => p.closed) };
}
