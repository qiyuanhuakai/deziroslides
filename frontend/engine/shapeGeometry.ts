import type { Obj } from "./plan";
import type { Point } from "./project";

// Paths are in local slide units. Ports are fractions, in clockwise order
// from the top. The same commands feed native drawing, HTML and Office export.
export type ShapeGeometry = {
  ops: number[][];
  insets: [number, number, number, number]; // left, top, right, bottom
  ports: Point[];
  grips?: { key: string; x: number; y: number }[];
  open?: boolean;
};
const clamp = (v: number, lo: number, hi: number) =>
  Math.max(lo, Math.min(hi, v));
export function buildShape(
  kind: string,
  w: number,
  h: number,
  p?: Obj,
): ShapeGeometry | undefined {
  if (!(w > 0 && h > 0)) return;
  const ops: number[][] = [],
    grips: { key: string; x: number; y: number }[] = [];
  const result: ShapeGeometry = {
    ops,
    ports: [
      [0.5, 0],
      [1, 0.5],
      [0.5, 1],
      [0, 0.5],
    ],
    insets: [0, 0, 0, 0],
  };
  const pad = (l: number, t = l, r = l, b = t) => {
    result.insets = [l * w, t * h, r * w, b * h];
  };
  const M = (x: number, y: number) => ops.push([0, x * w, y * h]);
  const L = (x: number, y: number) => ops.push([1, x * w, y * h]);
  const Q = (x: number, y: number, u: number, v: number) =>
    ops.push([2, x * w, y * h, u * w, v * h]);
  const C = (
    x: number,
    y: number,
    u: number,
    v: number,
    a: number,
    b: number,
  ) => ops.push([3, x * w, y * h, u * w, v * h, a * w, b * h]);
  const Z = () => ops.push([4]);
  const poly = (...pairs: Point[]) => {
    pairs.forEach(([x, y], i) => (i ? L(x, y) : M(x, y)));
    Z();
  };
  const adjust = (def: number, lo = 0, hi = 1) =>
    clamp(p?.adjust ?? def, lo, hi);
  const grip = (k: string, x: number, y: number) =>
    grips.push({ key: k, x: x * w, y: y * h });
  const a = 0.55228475;
  switch (kind) {
    case "rectangle":
      poly([0, 0], [1, 0], [1, 1], [0, 1]);
      break;
    case "roundRect":
    case "terminator":
    case "pill": {
      const r =
        Math.min(w, h) * (kind === "roundRect" ? adjust(0.18, 0, 0.5) : 0.5);
      const x = r / w,
        y = r / h;
      M(x, 0);
      L(1 - x, 0);
      C(1 - x + a * x, 0, 1, y - a * y, 1, y);
      L(1, 1 - y);
      C(1, 1 - y + a * y, 1 - x + a * x, 1, 1 - x, 1);
      L(x, 1);
      C(x - a * x, 1, 0, 1 - y + a * y, 0, 1 - y);
      L(0, y);
      C(0, y - a * y, x - a * x, 0, x, 0);
      Z();
      pad(x * 0.3, y * 0.3);
      if (kind === "roundRect") grip("radius", x, 0);
      break;
    }
    case "ellipse":
    case "circle": {
      const v = a / 2;
      M(0.5, 0);
      C(0.5 + v, 0, 1, 0.5 - v, 1, 0.5);
      C(1, 0.5 + v, 0.5 + v, 1, 0.5, 1);
      C(0.5 - v, 1, 0, 0.5 + v, 0, 0.5);
      C(0, 0.5 - v, 0.5 - v, 0, 0.5, 0);
      Z();
      pad(0.15);
      break;
    }
    case "triangle":
      poly([0.5, 0], [1, 1], [0, 1]);
      pad(0.25, 0.5, 0.25, 0.03);
      result.ports = [
        [0.5, 0],
        [0.75, 0.5],
        [0.5, 1],
        [0.25, 0.5],
      ];
      break;
    case "rightTriangle":
      poly([0, 0], [1, 1], [0, 1]);
      pad(0.03, 0.5, 0.5, 0.03);
      result.ports = [
        [0, 0],
        [0.5, 0.5],
        [0.5, 1],
        [0, 0.5],
      ];
      break;
    case "decision":
    case "diamond":
      poly([0.5, 0], [1, 0.5], [0.5, 1], [0, 0.5]);
      pad(0.25);
      break;
    case "parallelogram":
    case "trapezoid": {
      const x = adjust(0.19, 0, 0.45),
        z = kind === "trapezoid" ? x : 0;
      poly([x, 0], [1 - z, 0], [1 - x + z, 1], [0, 1]);
      pad(x, 0);
      grip("slant", x, 0);
      result.ports = [
        [0.5 + (x - z) / 2, 0],
        [1 - x / 2, 0.5],
        [0.5 - (x - z) / 2, 1],
        [x / 2, 0.5],
      ];
      break;
    }
    case "pentagon":
      poly([0.5, 0], [1, 0.382], [0.809, 1], [0.191, 1], [0, 0.382]);
      pad(0.2, 0.26, 0.2, 0.035);
      result.ports = [
        [0.5, 0],
        [1, 0.382],
        [0.5, 1],
        [0, 0.382],
      ];
      break;
    case "hexagon": {
      const x = adjust(0.25, 0.025, 0.48);
      poly([x, 0], [1 - x, 0], [1, 0.5], [1 - x, 1], [x, 1], [0, 0.5]);
      pad(x * 0.85, 0.075);
      grip("slant", x, 0);
      break;
    }
    case "star": {
      const d = adjust(0.46, 0.14, 0.95),
        points: Point[] = [];
      for (let i = 0; i < 10; i++) {
        const angle = (i * Math.PI) / 5,
          r = i % 2 ? d : 1;
        points.push([
          0.5 + 0.52573111 * r * Math.sin(angle),
          (1 - r * Math.cos(angle)) / 1.80901699,
        ]);
      }
      poly(...points);
      grip("inner", ...points[5]);
      pad(0.5 - 0.32 * d, 0.5528 - 0.32 * d, 0.5 - 0.32 * d, 0.4472 - 0.32 * d);
      result.ports = [
        points[0],
        points[2],
        points[5],
        points[8],
        points[4],
        points[6],
      ];
      break;
    }
    case "blockArrow":
    case "blockBoth": {
      const y = adjust(0.27, 0.035, 0.46),
        l = kind === "blockBoth" ? 0.26 : 0;
      M(l, y);
      L(0.72, y);
      L(0.72, 0);
      L(1, 0.5);
      L(0.72, 1);
      L(0.72, 1 - y);
      L(l, 1 - y);
      if (l) {
        L(l, 1);
        L(0, 0.5);
        L(l, 0);
      }
      Z();
      pad(l + 0.02, y, 0.28, y);
      grip("shaft", 0.45, y);
      result.ports = [
        [0.5, y],
        [1, 0.5],
        [0.5, 1 - y],
        [0, 0.5],
      ];
      break;
    }
    case "bubble":
    case "callout": {
      const x = clamp(p?.tailX ?? 0.15, 0, 1),
        y = clamp(p?.tailY ?? 1, 0, 1),
        round = kind === "bubble" ? 0.11 : 0;
      M(round, 0);
      L(1 - round, 0);
      Q(1, 0, 1, round);
      L(1, 0.76 - round);
      Q(1, 0.76, 1 - round, 0.76);
      const mid = clamp(0.25 + x * 0.5, 0.26, 0.74);
      L(mid + 0.09, 0.76);
      L(x, y);
      L(mid - 0.09, 0.76);
      L(round, 0.76);
      Q(0, 0.76, 0, 0.76 - round);
      L(0, round);
      Q(0, 0, round, 0);
      Z();
      grip("tail", x, y);
      pad(0.04, 0.04, 0.04, 0.28);
      result.ports = [
        [0.5, 0],
        [1, 0.38],
        [x, y],
        [0, 0.38],
      ];
      break;
    }
    case "brace":
      M(0.86, 0);
      C(0.16, 0, 0.95, 0.5, 0.08, 0.5);
      C(0.95, 0.5, 0.16, 1, 0.86, 1);
      result.open = true;
      pad(0.76, 0.12, 0.02, 0.12);
      result.ports = [
        [0.86, 0],
        [0.86, 1],
        [0.08, 0.5],
      ];
      break;
    case "process":
      poly([0, 0], [1, 0], [1, 1], [0, 1]);
      M(0.09, 0);
      L(0.09, 1);
      M(0.91, 0);
      L(0.91, 1);
      pad(0.11, 0.02);
      break;
    case "document":
      M(0, 0);
      L(1, 0);
      L(1, 0.82);
      C(0.62, 0.53, 0.45, 1.18, 0, 0.9);
      Z();
      pad(0.03, 0.03, 0.03, 0.27);
      result.ports[2] = [0.5, 0.86];
      break;
    case "storage":
      M(0, 0.145);
      C(0, -0.04833, 1, -0.04833, 1, 0.145);
      L(1, 0.855);
      C(1, 1.04833, 0, 1.04833, 0, 0.855);
      Z();
      M(0, 0.145);
      C(0, 0.33833, 1, 0.33833, 1, 0.145);
      pad(0.03, 0.31, 0.03, 0.145);
      break;
    case "polyline":
    case "freeform": {
      const points: Obj[] =
        p?.points?.length >= 2
          ? p!.points
          : kind === "polyline"
            ? [
                { x: 0, y: 0.85 },
                { x: 0.26, y: 0.19 },
                { x: 0.65, y: 0.78 },
                { x: 1, y: 0.15 },
              ]
            : [
                { x: 0, y: 0.85, outX: 0.07, outY: 0.15 },
                { x: 0.48, y: 0.5, inX: 0.32, inY: 0, outX: 0.65, outY: 1 },
                { x: 1, y: 0.15, inX: 0.9, inY: 0.8 },
              ];
      result.ports = (p?.generated ? [points[0], points.at(-1)!] : points).map(
        (v) => [v.x, v.y],
      );
      const segment = (a: Obj, b: Obj) => {
        if (a.outX != null || b.inX != null)
          C(a.outX ?? a.x, a.outY ?? a.y, b.inX ?? b.x, b.inY ?? b.y, b.x, b.y);
        else L(b.x, b.y);
      };
      let first = 0;
      for (let i = 0; i < points.length; i++) {
        const v = points[i];
        if (!i || v.move || points[i - 1].close) {
          first = i;
          M(v.x, v.y);
        } else segment(points[i - 1], v);
        if (v.close || i === points.length - 1 || points[i + 1].move) {
          if (v.close || p?.closed) {
            if (v.outX != null || points[first].inX != null)
              segment(v, points[first]);
            Z();
          } else result.open = true;
        }
      }
      break;
    }
    default:
      return;
  }
  if (kind !== "polyline" && kind !== "freeform") {
    for (const axis of [0, 1] as const) {
      if (p?.[axis === 0 ? "mirrorX" : "mirrorY"] !== true) continue;
      const size = axis === 0 ? w : h;
      for (const op of ops)
        for (let i = axis + 1; i < op.length; i += 2) op[i] = size - op[i];
      for (const pos of result.ports) pos[axis] = 1 - pos[axis];
      for (const grip of grips) {
        if (axis === 0) grip.x = w - grip.x;
        else grip.y = h - grip.y;
      }
      const start = result.insets[axis];
      result.insets[axis] = result.insets[axis + 2];
      result.insets[axis + 2] = start;
    }
  }
  if (grips.length) result.grips = grips;
  return result;
}
const legacy = new Set(["ellipse", "circle", "hexagon", "diamond", "pill"]);
export function shapeOf(o: Obj) {
  if (
    o.type !== "shape" ||
    (legacy.has(o.shape) && !o["x-appearance"]?.geometry)
  )
    return;
  return buildShape(o.shape, o.w, o.h, o["x-appearance"]?.geometry);
}
export function shapeD(path: ShapeGeometry) {
  return path.ops.map(([op, ...args]) => "MLQCZ"[op] + args.join(" ")).join("");
}
