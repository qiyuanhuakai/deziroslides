import { getBoxToBoxArrow } from "perfect-arrows";
import { geometry, boundary, type Projection, type Point } from "./project";
import { type Frame, type Obj, type Plan } from "./plan";

// Portable interchange. All functions, CSS, platform resources and projection
// caches stop here. Keys are local to the source scene, even in crossfades.
export const SCENE_VERSION = 1,
  FRAME_VERSION = 1;
export type SceneIR = { version: number; plan: Plan };
export function sceneIR(plan: Plan): SceneIR {
  return { version: SCENE_VERSION, plan };
}
export type PaintNode = {
  id: string;
  source: string;
  parents?: string[];
  name?: string;
  alt?: string;
  from?: string;
  to?: string;
  anchor?: Obj;
  mask?: string;
  crop?: boolean;
  kind: string;
  z: number;
  alpha: number;
  box: number[];
  transform?: number[];
  quad?: Point[];
  width?: number;
  height?: number;
  path?: number[];
  arrow?: boolean;
  draw?: number;
  shape?: string;
  text?: string;
  asset?: string;
  fit?: string;
  style?: Obj;
  back?: boolean;
  layer?: string;
};
export type FrameIR = {
  misses?: [string, string][];
  camera?: boolean;
  version: number;
  scene: string;
  step: number;
  time: number;
  width: number;
  height: number;
  background: string;
  nodes: PaintNode[];
  issues: string[];
};
export function orderKey(o: Obj, depth: number, order: number) {
  return o["x-screenFixed"]
    ? 2147483100 + order
    : Math.min(
        2100000000,
        Math.max(0, 1000000000 + Math.round(depth * 10000) + order),
      );
}
export function wire(
  frame: Frame,
  o: Obj,
  a: Projection | undefined,
  b: Projection | undefined,
  width: number,
  height: number,
) {
  const f = frame.fx.get(o.id);
  const anchors = o["x-anchor"],
    keep = anchors?.hidden === "boundary" && (a?.alpha || b?.alpha);
  if (
    !a ||
    !b ||
    o.visible === false ||
    frame.layers?.[o["x-layerId"]] === false ||
    (!keep && (!a.alpha || !b.alpha))
  )
    return;
  const alpha = (o.opacity ?? 1) * (f?.alpha ?? 1);
  if (!alpha) return;
  const curve = Number(o.curve) || 0;
  let [x, y, c, d, u, v, r] = getBoxToBoxArrow(...a.box, ...b.box, {
    bow: Math.abs(curve),
    stretch: 0,
    padStart: 5,
    padEnd: 9,
    flip: curve < 0,
  });
  if (anchors) {
    const endpoint = (p: Projection, anchor?: Obj): Point => {
      const pt = p.point(anchor?.u ?? 0.5, anchor?.v ?? 0.5);
      return p.alpha ? pt : boundary(pt, width, height);
    };
    [x, y] = endpoint(a, anchors.from);
    [u, v] = endpoint(b, anchors.to);
    const len = Math.max(0.001, Math.hypot(u - x, v - y));
    c = (x + u) / 2 - ((v - y) * curve) / len;
    d = (y + v) / 2 + ((u - x) * curve) / len;
    r = Math.atan2(v - d, u - c);
  } else if (o.from === o.to) {
    const [l, t, w] = a.box;
    x = l + w * 0.2;
    y = t;
    u = l + w * 0.8;
    v = t;
    c = l + w / 2;
    d = t - 100;
    r = Math.atan2(v - d, u - c);
  }
  if (f?.controlOffset) {
    c += f.controlOffset.x;
    d += f.controlOffset.y;
    r = Math.atan2(v - d, u - c);
  }
  if (!Number.isFinite(x + y + c + d + u + v + r)) return;
  return {
    x,
    y,
    c,
    d,
    u,
    v,
    r,
    alpha,
    draw: f?.draw ?? 1,
    arrow: (o["x-appearance"]?.arrow ?? anchors?.arrow) !== false,
    width: (o.style?.strokeWidth ?? 3) * (f?.scale ?? 1),
  };
}
export function background(plan: Plan, i: number, frame: Frame): string {
  return (
    frame.background ??
    plan.stops?.[i]?.background ??
    plan.document.meta["x-background"] ??
    "#fff"
  );
}
export function makeFrame(
  plan: Plan,
  i: number,
  frame: Frame,
  width: number,
  height: number,
  geo = geometry(frame, width, height),
  issues: string[] = [],
): FrameIR {
  const elements = frame.state.elements;
  const scene =
    plan.stops?.[i]?.sceneId ?? plan.document.meta["x-sceneId"] ?? "";
  const nodes: PaintNode[] = [];
  let pos = 0;
  for (const id of frame.state.order) {
    const o = elements[id];
    if (o.type === "group") continue;
    const prev = frame.mix?.prev.get(id);
    const owner = prev ? plan.stops?.[i - 1]?.sceneId : scene;
    const source = (owner ?? "") + "/" + (prev ?? id);
    const parents: string[] = [];
    let parent = o.parentId;
    while (parent && parents.length < 100 && !parents.includes(parent)) {
      parents.unshift(parent);
      parent = elements[parent]?.parentId;
    }
    const summary = {
      parents: parents.length ? parents : undefined,
      name: o["x-name"] || o["x-role"],
      alt: o["x-alt"],
    };
    if (o.type === "edge") {
      const v = wire(frame, o, geo.get(o.from), geo.get(o.to), width, height);
      if (!v) continue;
      const { x, y, c, d, u, v: ey, r, alpha, arrow, draw } = v;
      const l = Math.min(x, c, u),
        t = Math.min(y, d, ey);
      nodes.push({
        id,
        source,
        kind: "edge",
        ...summary,
        from: o.from,
        to: o.to,
        anchor: o["x-anchor"],
        z: o["x-anchor"]?.behind ? -1 : 2147483000,
        alpha,
        style: { ...o.style, strokeWidth: v.width },
        path: [x, y, c, d, u, ey, r],
        arrow,
        draw,
        text: o.label,
        box: [l, t, Math.max(x, c, u) - l, Math.max(y, d, ey) - t],
      });
      continue;
    }
    const p = geo.get(id);
    if (!p || p.alpha <= 0) continue;
    const quad = p.corners.map(([x, y]): Point => [
      x + p.offset[0],
      y + p.offset[1],
    ]);
    const w = o.w || 1,
      h = o.h || 1;
    if (p.back) issues.push("BACK_FACE:" + id);
    if (frame.fx.get(id)?.spawn) issues.push("TEXT_ANCHOR:" + id);
    const kind = o["x-kind"] ?? o.type;
    nodes.push({
      id,
      source,
      kind,
      ...summary,
      crop: !!o["x-crop"],
      mask: o["x-mask"],
      style: o.style,
      transform: p.transform,
      quad,
      box: p.box,
      width: w,
      height: h,
      z: orderKey(o, p.depth, pos++),
      alpha: p.alpha,
      back: p.back,
      shape: o.shape,
      text: p.back ? o.backContent : (o.content ?? o.text),
      layer: o["x-layerId"],
      asset: o["x-assetId"],
      fit: o["x-fit"],
    });
  }
  nodes.sort((a, b) => a.z - b.z);
  return {
    version: FRAME_VERSION,
    misses: frame.mix?.misses?.length ? frame.mix.misses : undefined,
    camera: hasCamera(frame.state.camera, width, height),
    scene,
    step: i,
    time: frame.timeMs ?? 0,
    width,
    height,
    background: background(plan, i, frame),
    nodes,
    issues,
  };
}
export function stageFrame(plan: Plan, frame: Frame, i: number, flat: boolean) {
  const meta = plan.document.meta;
  const sid = plan.stops?.[i]?.sceneId ?? meta["x-sceneId"] ?? "";
  const config = meta["x-scenes"]?.[sid];
  const settings = frame.spatial ?? config?.spatial ?? meta["x-spatial"] ?? {};
  const quality = frame.quality ?? 0;
  if (settings.parallax && !frame.parallax && quality < 2 && !flat) {
    const { tiltX, tiltY } = frame.state.camera;
    if (tiltX || tiltY)
      frame = { ...frame, parallax: [(tiltY || 0) * 1.5, -(tiltX || 0) * 1.5] };
  }
  const layers: Obj[] = config?.layers ?? meta["x-layers"] ?? [];
  if (layers.length)
    frame = {
      ...frame,
      layers: {
        ...Object.fromEntries(layers.map((l) => [l.id, l.visible !== false])),
        ...frame.layers,
      },
    };
  return { frame, sid, settings, quality };
}

export function hasCamera(c: Obj, w: number, h: number) {
  return (
    Math.abs((c.zoom ?? 1) - 1) > 0.001 ||
    Math.abs((c.x ?? w / 2) - w / 2) > 0.1 ||
    Math.abs((c.y ?? h / 2) - h / 2) > 0.1 ||
    !!(c.tiltX || c.tiltY || c.roll)
  );
}
