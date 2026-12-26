import { mix, clamp, type MotionPoint, type MotionFrame } from "./types";
import { colorMix, distances, sampleLine } from "./math";
import type { Obj } from "../plan";

type Pt = MotionPoint;
type Contour = { points: Pt[]; closed: boolean };
type Shape = {
  loops: Contour[];
  rule: string;
  stroke: string;
  fill: string;
  sw: number;
};
const ns = "http://www.w3.org/2000/svg";
export const vector = <T extends keyof SVGElementTagNameMap>(
  tag: T,
  attrs: Obj = {},
) => {
  const el = document.createElementNS(ns, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
  return el;
};
export const linePath = (points: Pt[], closed = false) =>
  points.length
    ? "M" + points.map((p) => p.x + " " + p.y).join("L") + (closed ? "Z" : "")
    : "";
function area(p: Pt[]) {
  return p.reduce((s, v, i) => {
    const w = p[(i + 1) % p.length];
    return s + v.x * w.y - w.x * v.y;
  }, 0);
}
export function resample(points: Pt[], n: number, closed: boolean) {
  const line = closed ? [...points, points[0]] : points;
  const d = distances(line);
  return Array.from({ length: n }, (_, i) =>
    sampleLine(line, d, i / (closed ? n : Math.max(1, n - 1))),
  );
}
// Resolve winding and seam once. A topology mismatch is local to this pair.
export function align(a: Contour, b: Contour, n = 96) {
  if (a.closed !== b.closed || !a.points.length || !b.points.length) return;
  const left = resample(a.points, n, a.closed);
  let right = resample(b.points, n, b.closed);
  if (a.closed) {
    if (Math.sign(area(left)) !== Math.sign(area(right))) right.reverse();
    let score = Infinity,
      offset = 0;
    for (let k = 0; k < n; k++) {
      let sum = 0;
      for (let j = 0; j < n; j += 3) {
        const p = left[j],
          q = right[(k + j) % n];
        sum += (p.x - q.x) ** 2 + (p.y - q.y) ** 2;
      }
      if (sum < score) {
        offset = k;
        score = sum;
      }
    }
    right = [...right.slice(offset), ...right.slice(0, offset)];
  }
  return { left, right, closed: a.closed };
}
function safePaint(s: string | null, fallback: string) {
  return s &&
    (/^#[0-9a-f]{3,8}$/i.test(s) || /^(?:none|transparent|[a-z]+)$/i.test(s))
    ? s
    : fallback;
}
function transform(el: Element) {
  let out = new DOMMatrix();
  for (let p: Element | null = el; p; p = p.parentElement) {
    const value = p.getAttribute("transform");
    if (!value) continue;
    const g = vector("g", { transform: value }),
      m = g.transform.baseVal.consolidate()?.matrix;
    if (m) out = new DOMMatrix([m.a, m.b, m.c, m.d, m.e, m.f]).multiply(out);
  }
  return out;
}
function readSubpaths(d: string) {
  const paths: SVGPathElement[] = [];
  let last = { x: 0, y: 0 };
  for (let sub of (d.match(/[mM][^mM]*/g) ?? []).slice(0, 128)) {
    if (sub.startsWith("m"))
      sub = sub.replace(
        /^m\s*([+\-\d.eE]+)[,\s]+([+\-\d.eE]+)/,
        (_, x, y) =>
          "M" + (last.x + Number(x)) + " " + (last.y + Number(y)) + " l",
      );
    sub = sub.replace(/ l\s*(?=[a-zA-Z]|$)/, " ");
    const el = vector("path", { d: sub });
    const length = el.getTotalLength();
    if (!length) continue;
    last = el.getPointAtLength(length);
    paths.push(el);
  }
  return paths;
}
const cache = new WeakMap<Obj, Shape[]>();
export function vectorShapes(asset?: Obj) {
  if (
    !asset?.data ||
    asset.mediaType !== "image/svg+xml" ||
    asset.data.length > 2e6
  )
    return [];
  if (cache.has(asset)) return cache.get(asset)!;
  const shapes: Shape[] = [];
  try {
    const xml = new TextDecoder().decode(
      Uint8Array.from(atob(asset.data), (c) => c.charCodeAt(0)),
    );
    const doc = new DOMParser().parseFromString(xml, "image/svg+xml");
    const root = doc.documentElement,
      v = (root.getAttribute("viewBox") ?? "")
        .trim()
        .split(/[\s,]+/)
        .map(Number);
    const [left, top, w, h] =
      v.length === 4 && v[2] > 0 && v[3] > 0
        ? v
        : [
            0,
            0,
            parseFloat(root.getAttribute("width") ?? "") || 100,
            parseFloat(root.getAttribute("height") ?? "") || 100,
          ];
    let budget = 32768;
    for (const source of [
      ...doc.querySelectorAll("path,polygon,polyline,line,rect,circle,ellipse"),
    ].slice(0, 256)) {
      if (source.closest("defs,clipPath,mask,symbol") || budget < 64) continue;
      const m = transform(source),
        loops: Contour[] = [];
      const paths: SVGGeometryElement[] =
        source.localName === "path"
          ? readSubpaths(source.getAttribute("d") ?? "")
          : [source as SVGGeometryElement];
      for (const el of paths) {
        const closed =
          el.localName === "path"
            ? /[zZ]\s*$/.test(el.getAttribute("d") ?? "")
            : !["line", "polyline"].includes(el.localName);
        const len = el.getTotalLength();
        if (!len || !Number.isFinite(len) || budget < 64) continue;
        const count = Math.min(
          budget,
          Math.max(64, Math.min(240, Math.ceil(len / 2))),
        );
        budget -= count;
        const points = Array.from({ length: count }, (_, i) => {
          const p = el
            .getPointAtLength((len * i) / (closed ? count : count - 1))
            .matrixTransform(m);
          return { x: (p.x - left) / w, y: (p.y - top) / h };
        });
        loops.push({ points, closed });
      }
      const inherited = (k: string) =>
        source.closest("[" + k + "]")?.getAttribute(k) ?? null;
      if (loops.length)
        shapes.push({
          loops,
          fill: safePaint(inherited("fill"), "#000000"),
          stroke: safePaint(inherited("stroke"), "none"),
          sw:
            clamp(parseFloat(inherited("stroke-width") ?? "1") || 1, 0, 100) *
            Math.sqrt(Math.abs(m.a * m.d - m.b * m.c) / (w * h)),
          rule: inherited("fill-rule") === "evenodd" ? "evenodd" : "nonzero",
        });
    }
  } catch {
    /* An unsupported local contour keeps its original image fallback. */
  }
  cache.set(asset, shapes);
  return shapes;
}
function pathD(shape: Shape, w: number, h: number) {
  return shape.loops
    .map((l) =>
      linePath(
        l.points.map((p) => ({ x: p.x * w, y: p.y * h })),
        l.closed,
      ),
    )
    .join(" ");
}
const pairs = new WeakMap<Shape, WeakMap<Shape, ReturnType<typeof align>[]>>();
function pair(src: Shape, dest: Shape) {
  let cache = pairs.get(src);
  if (!cache) {
    cache = new WeakMap();
    pairs.set(src, cache);
  }
  if (!cache.has(dest))
    cache.set(
      dest,
      src.loops.map((a, i) => dest.loops[i] && align(a, dest.loops[i])),
    );
  return cache.get(dest)!;
}
export function morphSVG(
  src: Shape[],
  dest: Shape[],
  m: MotionFrame,
  w: number,
  h: number,
) {
  const root = vector("svg", { viewBox: "0 0 " + w + " " + h });
  const r = clamp(m.r);
  const single = (s: Shape, p: number) =>
    root.append(
      vector("path", {
        d: pathD(s, w, h),
        fill: s.fill,
        "fill-rule": s.rule,
        stroke: s.stroke,
        "stroke-width": s.sw * Math.sqrt(w * h),
        opacity: p,
      }),
    );
  const used = new Set<number>();
  const explicit = m.a.pairs as Obj[] | undefined;
  for (let i = 0; i < src.length; i++) {
    const a = src[i],
      id = Number(explicit?.find((x) => x.from === String(i))?.to ?? i);
    const b = dest[id];
    if (!b || used.has(id)) {
      single(a, 1 - r);
      continue;
    }
    used.add(id);
    const aligned = pair(a, b);
    if (a.loops.length !== b.loops.length || aligned.some((l) => !l)) {
      root.dataset.fallback = "contour";
      single(a, 1 - r);
      single(b, r);
      continue;
    }
    const d = aligned
      .map((l) =>
        linePath(
          l!.left.map((p, j) => ({
            x: w * mix(p.x, l!.right[j].x, r),
            y: h * mix(p.y, l!.right[j].y, r),
          })),
          l!.closed,
        ),
      )
      .join(" ");
    root.append(
      vector("path", {
        d,
        fill: colorMix(a.fill, b.fill, r),
        stroke: colorMix(a.stroke, b.stroke, r),
        "fill-rule": a.rule,
        "stroke-width": mix(a.sw, b.sw, r) * Math.sqrt(w * h),
      }),
    );
  }
  for (const [i, b] of dest.entries()) if (!used.has(i)) single(b, r);
  return root;
}
export function traceSVG(src: Shape[], m: MotionFrame, w: number, h: number) {
  const root = vector("svg", { viewBox: "0 0 " + w + " " + h });
  const r = m.a.reverse ? 1 - m.r : m.r;
  for (const s of src) {
    const p = vector("path", {
      d: pathD(s, w, h),
      fill: s.fill,
      "fill-opacity": clamp((r - 0.7) / 0.3),
      "fill-rule": s.rule,
      stroke: m.a.color ?? (s.stroke !== "none" ? s.stroke : s.fill),
      "stroke-width": Math.max(1, s.sw * Math.sqrt(w * h)),
      pathLength: 1,
      "stroke-dasharray": r + " 1",
    });
    root.append(p);
  }
  return root;
}
