import {
  clamp,
  ease5,
  mix,
  type MotionPoint,
  type MotionAction,
} from "../../../engine/motion/types";
import type { Obj } from "../plan";

// All curves are a function of local time, including over-damped springs.
// Clamping the endpoints removes drift during reverse playback and scrubbing.
export function bezier(
  t: number,
  x1: number,
  y1: number,
  x2: number,
  y2: number,
) {
  if (t <= 0 || t >= 1) return clamp(t);
  const f = (u: number, a: number, b: number) =>
    3 * u * (1 - u) * ((1 - u) * a + u * b) + u * u * u;
  let lo = 0,
    hi = 1,
    left = 0,
    right = 1;
  for (let i = 0; i < 19; i++) {
    const u = (hi + lo) * 0.5;
    const x = f(u, x1, x2);
    if (x === t) return f(u, y1, y2);
    if (x < t) {
      lo = u;
      left = x;
    } else {
      hi = u;
      right = x;
    }
  }
  // Interpolate within the final time bracket. Its midpoint quantizes
  // the original and subdivided curves on different parameter grids.
  return f(lo + ((t - left) * (hi - lo)) / (right - left), y1, y2);
}
export function curve(a: Obj, t: number, bounded = false) {
  if (t <= 0 || t >= 1) return clamp(t);
  let n = t;
  switch (a.ease) {
    case "in":
      n = t * t * t;
      break;
    case "out":
      n = 1 - (1 - t) ** 3;
      break;
    case "smooth":
      n = t * t * (3 - 2 * t);
      break;
    case "smoother":
      n = ease5(t);
      break;
    case "classic":
      n = t < 0.5 ? 2 * t * t : 1 - 2 * (1 - t) ** 2;
      break;
    case "bezier": {
      const [x, y, u, v] = a.bezier ?? [0.35, 0, 0.65, 1];
      n = bezier(t, x, y, u, v);
      break;
    }
    case "inertia": {
      const k = a.inertia ?? 6;
      n = -Math.expm1(-k * t) / -Math.expm1(-k);
      break;
    }
    case "spring": {
      const k = a.stiffness ?? 145,
        c = (a.damping ?? 14) * 0.5;
      const spring = (x: number) => {
        const d = k - c * c,
          w = Math.sqrt(Math.abs(d));
        if (w < 1e-5) return 1 - (1 + c * x) * Math.exp(-c * x);
        if (d > 0)
          return (
            1 - Math.exp(-c * x) * (Math.cos(w * x) + (c * Math.sin(w * x)) / w)
          );
        return (
          1 -
          ((c + w) * Math.exp((w - c) * x) + (w - c) * Math.exp((-c - w) * x)) /
            (2 * w)
        );
      };
      n = clamp(spring(t) + (1 - spring(1)) * ease5(t), -0.2, 1.24);
      break;
    }
  }
  if (!bounded) {
    const p = a.anticipation ?? (a.style === "Playful" ? 0.07 : 0);
    n -= p * Math.sin(Math.PI * clamp(t * 5)) ** 2;
    n += (a.settle ?? 0) * Math.sin(Math.PI * clamp((t - 0.72) / 0.28)) ** 2;
  }
  return bounded ? clamp(n) : clamp(n, -0.4, 1.4);
}
export function colorMix(a: string, b: string, t: number) {
  const read = (s: string) => {
    if (!/^#([0-9a-f]{3}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(s)) return;
    let hex = s.slice(1);
    if (hex.length === 3)
      hex = hex
        .split("")
        .map((k) => k + k)
        .join("");
    if (hex.length === 6) hex += "ff";
    return [0, 2, 4, 6].map((i) => parseInt(hex.slice(i, i + 2), 16));
  };
  const x = read(a),
    y = read(b);
  if (!x || !y) return t < 0.5 ? a : b;
  if (t <= 0) return a;
  if (t >= 1) return b;
  const alpha = mix(x[3], y[3], t);
  const rgb = x
    .slice(0, 3)
    .map((v, i) =>
      alpha ? Math.round(mix(v * x[3], y[i] * y[3], t) / alpha) : 0,
    );
  return (
    "#" +
    [...rgb, Math.round(alpha)]
      .map((v) => v.toString(16).padStart(2, "0"))
      .join("")
  );
}
type Point = MotionPoint;
export function lerpPoint(a: Point, b: Point, t: number) {
  const p: Point = { x: mix(a.x, b.x, t), y: mix(a.y, b.y, t) };
  for (const k of [
    "z",
    "zoom",
    "perspective",
    "tiltX",
    "tiltY",
    "roll",
    "w",
    "h",
  ] as const) {
    if (a[k] != null || b[k] != null)
      p[k] = mix(
        a[k] ?? (k === "z" ? 0 : b[k]!),
        b[k] ?? (k === "z" ? 0 : a[k]!),
        t,
      );
  }
  return p;
}
function segment(points: Point[], t: number): Point {
  const p = points.slice();
  for (let i = p.length - 1; i > 0; i--)
    for (let j = 0; j < i; j++) p[j] = lerpPoint(p[j], p[j + 1], t);
  return p[0];
}
export function distances(points: Point[]) {
  const d = [0];
  for (let i = 1; i < points.length; i++) {
    const a = points[i - 1],
      b = points[i];
    d.push(
      d[i - 1] + Math.hypot(b.x - a.x, b.y - a.y, (b.z ?? 0) - (a.z ?? 0)),
    );
  }
  return d;
}
export function sampleLine(points: Point[], dist: number[], t: number) {
  if (t <= 0 || points.length === 1) return points[0];
  if (t >= 1) return points.at(-1)!;
  if (dist.at(-1) === 0) return lerpPoint(points[0], points.at(-1)!, t);
  const target = dist.at(-1)! * t;
  let lo = 0,
    hi = dist.length - 1;
  while (hi - lo > 1) {
    const i = (lo + hi) >> 1;
    if (dist[i] >= target) hi = i;
    else lo = i;
  }
  return lerpPoint(
    points[lo],
    points[hi],
    (target - dist[lo]) / Math.max(1e-10, dist[hi] - dist[lo]),
  );
}
const pathCache = new WeakMap<
  Point[],
  Map<string, { path: Point[]; dist: number[] }>
>();
// Compiled path arrays are immutable (edits and drafts bind new arrays).
// Distinguish a normal timestamp track from legacy, unsorted timestamps.
// Never reorder points: equal timestamps select the first incoming segment.
const timeOrder = new WeakMap<Point[], "none" | "ordered" | "legacy">();
function pathOrder(points: Point[]) {
  let kind = timeOrder.get(points);
  if (!kind) {
    if (
      points[0].t !== 0 ||
      points.at(-1)!.t !== 1 ||
      !points.every((p) => p.t != null)
    )
      kind = "none";
    else
      kind = points.every((p, i) => !i || p.t! >= points[i - 1].t!)
        ? "ordered"
        : "legacy";
    timeOrder.set(points, kind);
  }
  return kind;
}
// The native wire may carry uniform timed coordinates without point objects.
// Cloned or generated actions retain normal path semantics.
export const timedPositions = new WeakMap<MotionAction, (t: number) => Point>();
export function positionAt(a: MotionAction, t: number) {
  const sample = timedPositions.get(a);
  return sample
    ? sample(t)
    : a.path?.length
      ? pathAt(a.path, t, a.curve)
      : undefined;
}
export function pathAt(control: Point[], t: number, mode = "bezier") {
  if (control.length < 2) return control[0];
  const order = pathOrder(control);
  if (order !== "none") {
    const q = clamp(t);
    let i = 1;
    if (order === "ordered") {
      let hi = control.length - 1;
      while (i < hi) {
        const mid = (i + hi) >>> 1;
        if (control[mid].t! < q) i = mid + 1;
        else hi = mid;
      }
    } else
      i = Math.max(
        1,
        control.findIndex((p) => p.t! >= q),
      );
    const a = control[i - 1],
      b = control[i];
    return lerpPoint(a, b, clamp((t - a.t!) / Math.max(1e-7, b.t! - a.t!)));
  }
  const data = pathSamples(control, mode);
  return sampleLine(data.path, data.dist, clamp(t));
}
// Explicit preset expansion uses exactly the same arc-length table as playback.
export function pathSamples(control: Point[], mode = "bezier") {
  let cache = pathCache.get(control);
  if (!cache) {
    cache = new Map();
    pathCache.set(control, cache);
  }
  let data = cache.get(mode);
  if (!data) {
    let path = control;
    if (mode === "bezier" && control.length >= 3) {
      path = [control[0]];
      for (let i = 0; i < control.length - 1; i += 3) {
        const points = control.slice(i, i + 4);
        for (let j = 1; j <= 96; j++) path.push(segment(points, j / 96));
      }
    }
    data = { path, dist: distances(path) };
    cache.set(mode, data);
  }
  return data;
}
export function staggered(
  t: number,
  duration: number,
  i: number,
  n: number,
  stagger = 0,
) {
  if (n <= 1 || !stagger || !duration) return clamp(t);
  const gap = Math.min((duration * 0.88) / (n - 1), stagger);
  return clamp((t * duration - i * gap) / (duration - gap * (n - 1)));
}
export function seedAt(seed: number, index: number) {
  let x = seed ^ Math.imul(index + 1, 0x9e3779b1);
  x = Math.imul(x ^ (x >>> 16), 0x7feb352d);
  x = Math.imul(x ^ (x >>> 15), 0x846ca68b);
  x ^= x >>> 16;
  return (x >>> 0) / 4294967296;
}

// Explicit slots belong to data keys. Reordering the table, or inserting
// unrelated data, must not silently shift already authored entrances.
const ranks = new WeakMap<string[], Map<string, number>>();
export function dataStagger(
  a: Obj,
  id: unknown,
  raw: number,
  duration: number,
) {
  const order = a.dataOrder as string[];
  let rank = ranks.get(order);
  if (!rank) {
    rank = new Map(order.map((s, i) => [s, i]));
    ranks.set(order, rank);
  }
  const i = rank.get(String(id));
  if (i == null) return 1;
  const q = staggered(raw, duration, i, order.length, a.staggerMs);
  return q * q * (3 - 2 * q);
}
