import { sampleKeys } from "../motion/keyframes";
import { curve } from "../motion/math";
import {
  clamp,
  properties,
  type Property,
  type PropertyKeyframe,
  type MotionAction,
} from "../../../engine/motion/types";

type Outgoing = Omit<PropertyKeyframe, "value" | "t">;
type Cut = [Outgoing, Outgoing];
type XY = [number, number];
const lerp = (a: XY, b: XY, t: number): XY => [
  a[0] + t * (b[0] - a[0]),
  a[1] + t * (b[1] - a[1]),
];

// Subdivide in parameter space, then renormalize each half to its own
// time and value endpoints. Only representable handles can be stored.
function cubic(v: number[], at: number): Cut | undefined {
  const a: XY = [0, 0],
    b: XY = [v[0], v[1]],
    c: XY = [v[2], v[3]],
    d: XY = [1, 1];
  let lo = 0,
    hi = 1;
  for (let i = 0; i < 54; i++) {
    const u = (lo + hi) / 2;
    const x = 3 * u * (1 - u) * (v[0] * (1 - u) + v[2] * u) + u * u * u;
    if (x < at) lo = u;
    else hi = u;
  }
  const u = (lo + hi) / 2;
  const ab = lerp(a, b, u),
    bc = lerp(b, c, u),
    cd = lerp(c, d, u);
  const abc = lerp(ab, bc, u),
    bcd = lerp(bc, cd, u),
    pt = lerp(abc, bcd, u);
  if (
    Math.abs(pt[1]) < 1e-9 ||
    Math.abs(1 - pt[1]) < 1e-9 ||
    v[1] < -0.4 ||
    v[1] > 1.4 ||
    v[3] < -0.4 ||
    v[3] > 1.4
  )
    return;
  const side = (p: XY, q: XY, x: XY, y: XY) => {
    const dx = y[0] - x[0],
      dy = y[1] - x[1];
    const raw = [
      (p[0] - x[0]) / dx,
      (p[1] - x[1]) / dy,
      (q[0] - x[0]) / dx,
      (q[1] - x[1]) / dy,
    ];
    if (
      raw.some(
        (n, i) =>
          !Number.isFinite(n) ||
          (i % 2 === 0 ? n < -1e-9 || n > 1 + 1e-9 : n < -0.4 || n > 1.4),
      )
    )
      return;
    return {
      ease: "bezier",
      bezier: raw.map((n, i) => (i % 2 ? n : clamp(n))),
    };
  };
  const left = side(ab, abc, a, pt),
    right = side(bcd, cd, pt, d);
  if (left && right) return [left, right];
}

function halves(a: PropertyKeyframe, r: number): Cut | undefined {
  switch (a.ease) {
    case undefined:
    case "linear":
    case "hold":
      return [{ ease: a.ease }, { ease: a.ease }];
    case "in":
      return cubic([1 / 3, 0, 2 / 3, 0], r);
    case "out":
      return cubic([1 / 3, 1, 2 / 3, 1], r);
    case "smooth":
      return cubic([1 / 3, 0, 2 / 3, 1], r);
    case "bezier":
      if (a.bezier) return cubic(a.bezier, r);
      return;
    case "classic":
      if (Math.abs(r - 0.5) < 1e-12)
        return [
          { ease: "bezier", bezier: [1 / 3, 0, 2 / 3, 1 / 3] },
          { ease: "bezier", bezier: [1 / 3, 2 / 3, 2 / 3, 1] },
        ];
      return;
    case "inertia": {
      const k = a.inertia ?? 6;
      if (k * r >= 0.1 && k * (1 - r) >= 0.1)
        return [
          { ease: "inertia", inertia: k * r },
          { ease: "inertia", inertia: k * (1 - r) },
        ];
      return;
    }
  }
}

// A key in a folded action clock has multiple visible times. The author
// must see that fact even if the outgoing segment itself is linear.
export function foldedClock(a: MotionAction) {
  if (a.ease !== "spring" && a.ease !== "bezier") return false;
  let prev = 0;
  for (let i = 1; i <= 256; i++) {
    const t = curve(a, i / 256, true);
    if (t < prev - 1e-7 || (t === prev && (t === 1 || t === 0))) return true;
    prev = t;
  }
  return false;
}
export function splitKey(
  property: Property,
  keys: PropertyKeyframe[],
  t: number,
) {
  const i = keys.findIndex((k) => k.t >= t);
  if (i < 1 || !(t > keys[i - 1].t + 1e-8 && t < keys[i].t - 1e-8))
    throw Error("MOTION_KEY_TIME");
  const a = keys[i - 1],
    b = keys[i],
    r = (t - a.t) / (b.t - a.t);
  const value = sampleKeys(property, keys, t);
  const result = keys.slice();
  const split = halves(a, r);
  const first = split ? { t: a.t, value: a.value, ...split[0] } : a;
  const middle = split ? { t, value, ...split[1] } : { ...a, t, value };
  result.splice(i - 1, 1, first, middle);
  const rounded = properties[property].type === "color" && a.ease !== "hold";
  const exact = !!split && !rounded;
  const points = (k: PropertyKeyframe[]) =>
    Array.from({ length: 81 }, (_, index) =>
      sampleKeys(property, k, a.t + ((b.t - a.t) * index) / 80),
    );
  return {
    keys: result,
    index: i,
    exact,
    rounded,
    from: a.t,
    to: b.t,
    before: points(keys),
    after: points(result),
  };
}
