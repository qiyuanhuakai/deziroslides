import { mix, clamp, type MotionPoint, type MotionFrame } from "./types";
import { invoke } from "../wasm";
import type { Obj } from "../plan";

type Pt = MotionPoint;
type Paint = { fill: string; stroke: string; width: number };
type Layer = {
  loops: { left: Pt[]; right?: Pt[]; closed: boolean }[];
  from: Paint;
  to: Paint;
  evenOdd?: boolean;
  fade?: boolean;
};
type Program = Layer[] | null;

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

// The host owns the media. Compile each distinct SVG pairing only once,
// then reuse the normalized vertex buffers in either playback direction.
const assets = new WeakMap<Obj, WeakMap<Obj, Map<string, Program>>>();
function supported(a?: Obj): a is Obj {
  return (
    a?.mediaType === "image/svg+xml" && !!a.data && a.data.length <= 2_000_000
  );
}
export function vectorProgram(
  src: Obj | undefined,
  dst?: Obj,
  pairs?: Obj[],
): Program {
  if (!supported(src) || (dst !== undefined && !supported(dst))) return null;
  let targets = assets.get(src);
  if (!targets) {
    targets = new WeakMap();
    assets.set(src, targets);
  }
  const key = dst ?? src;
  let cache = targets.get(key);
  if (!cache) {
    cache = new Map();
    targets.set(key, cache);
  }
  const binding = dst ? JSON.stringify(pairs ?? []) : "trace";
  if (!cache.has(binding)) {
    // Path grouping, offsets, seam, winding, styles and fallback all come
    // from the same compiler as the native renderer.
    const data = invoke<Program>("vector", 0, {
      source: src.data,
      target: dst?.data,
      pairs,
    });
    if (cache.size >= 32) cache.clear();
    cache.set(binding, data);
  }
  return cache.get(binding)!;
}
function paint(a: string, b: string, r: number) {
  if (a === b || r <= 0) return a;
  if (r >= 1) return b;
  return "color-mix(in srgb, " + a + ", " + b + " " + 100 * r + "%)";
}

function pathD(layer: Layer, w: number, h: number, r: number) {
  let d = "";
  for (const loop of layer.loops) {
    for (let j = 0; j < loop.left.length; j++) {
      const a = loop.left[j],
        b = loop.right?.[j];
      d +=
        (j ? "L" : "M") +
        w * (b ? mix(a.x, b.x, r) : a.x) +
        " " +
        h * (b ? mix(a.y, b.y, r) : a.y);
    }
    if (loop.closed) d += "Z";
  }
  return d;
}

export function drawSVG(plan: Layer[], m: MotionFrame, w: number, h: number) {
  const root = vector("svg", { viewBox: "0 0 " + w + " " + h });
  const r = clamp(m.r),
    trace = !m.a.destination,
    fraction = m.a.reverse ? 1 - r : r;
  const scale = Math.sqrt(w * h);
  for (const layer of plan) {
    const a = layer.from,
      b = layer.to;
    if (layer.fade) root.dataset.fallback = "contour";
    const width = Math.min(2048, scale * mix(a.width, b.width, r));
    root.append(
      vector("path", {
        d: pathD(layer, w, h, r),
        "fill-rule": layer.evenOdd ? "evenodd" : "nonzero",
        fill: paint(a.fill, b.fill, r),
        stroke: paint(a.stroke, b.stroke, r),
        "stroke-width": width,
        ...(trace
          ? {
              stroke:
                m.a.color ?? (a.stroke.endsWith("00") ? a.fill : a.stroke),
              "stroke-width": Math.max(1, width),
              "fill-opacity": clamp((fraction - 0.7) / 0.3),
              pathLength: 1,
              "stroke-dasharray": fraction + " 1",
            }
          : {}),
      }),
    );
  }
  return root;
}
