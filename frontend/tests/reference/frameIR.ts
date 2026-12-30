import type { ShapeGeometry } from "../../engine/shapeGeometry";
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
  geometry?: ShapeGeometry;
  route?: Point[];
  arrowStart?: number;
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
  if (o.type === "edge" && o["x-anchor"]?.behind) return -1000000000 + order;
  return o["x-screenFixed"]
    ? 2147483100 + order
    : Math.min(
        2100000000,
        Math.max(0, 1000000000 + Math.round(depth * 10000) + order),
      );
}
type Contact = Pick<Projection, "alpha" | "point" | "box" | "outline">;
export function wire(
  frame: Frame,
  o: Obj,
  a: Contact | undefined,
  b: Contact | undefined,
  width: number,
  height: number,
  page?: (x: number, y: number) => Point,
) {
  const f = frame.fx.get(o.id);
  const anchors = o["x-anchor"];
  const free = (v?: Obj) => {
    if (v?.x == null || v?.y == null) return;
    const [x, y] = page ? page(v.x, v.y) : [v.x, v.y];
    return { box: [x, y, 0, 0], alpha: 1, point: () => [x, y] } as Contact;
  };
  const start = a ?? (!o.from ? free(anchors?.from) : undefined);
  const end = b ?? (!o.to ? free(anchors?.to) : undefined);
  a = start;
  b = end;
  const keep = anchors?.hidden === "boundary" && (a?.alpha || b?.alpha);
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
  // Layer and arrow options are not anchor coordinates. Keep the automatic
  // outline attachment on each unspecified end, including old documents
  // with only { behind: false }. Explicit center pins stay at the center.
  if (anchors && (anchors.from || anchors.to || keep)) {
    const endpoint = (p: Contact, anchor?: Obj): Point => {
      const port = p.outline?.ports?.[anchor?.port];
      const pt = p.point(
        port?.[0] ?? anchor?.u ?? 0.5,
        port?.[1] ?? anchor?.v ?? 0.5,
      );
      return p.alpha ? pt : boundary(pt, width, height);
    };
    if (anchors.from || !a.alpha) [x, y] = endpoint(a, anchors.from);
    if (anchors.to || !b.alpha) [u, v] = endpoint(b, anchors.to);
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
  let route: Point[] | undefined;
  let startAngle = Math.atan2(y - d, x - c);
  if (anchors?.router === "elbow") {
    if (anchors.vertical) {
      const k = (y + v) / 2 + (anchors.bend ?? 0);
      route = [
        [x, k],
        [u, k],
      ];
    } else {
      const k = (x + u) / 2 + (anchors.bend ?? 0);
      route = [
        [k, y],
        [k, v],
      ];
    }
    const [i, j] = route;
    c = (i[0] + j[0]) / 2;
    d = (i[1] + j[1]) / 2;
    const first = i[0] === x && i[1] === y ? j : i,
      last = j[0] === u && j[1] === v ? i : j;
    startAngle = Math.atan2(y - first[1], x - first[0]);
    r = Math.atan2(v - last[1], u - last[0]);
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
    route,
    arrowStart: anchors?.arrowStart ? startAngle : undefined,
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
  reusable?: Map<string, PaintNode>,
): FrameIR {
  const elements = frame.state.elements;
  const scene =
    plan.stops?.[i]?.sceneId ?? plan.document.meta["x-sceneId"] ?? "";
  const nodes: PaintNode[] = [];
  let pos = 0;
  for (const id of frame.state.order) {
    const o = elements[id];
    if (o.type === "group") continue;
    const cached = reusable?.get(id);
    if (cached && cached.z === orderKey(o, geo.get(id)!.depth, pos)) {
      nodes.push(cached);
      pos++;
      continue;
    }
    const prev = frame.mix?.prev.get(id);
    const owner = prev ? plan.stops?.[i - 1]?.sceneId : scene;
    const source = (owner ?? "") + "/" + (prev ?? id);
    const parents: string[] = [];
    let parent = o.parentId;
    while (parent && parents.length < 100 && !parents.includes(parent)) {
      parents.unshift(parent);
      parent = elements[parent]?.parentId;
    }
    if (o.type === "edge") {
      const v = wire(
        frame,
        o,
        geo.get(o.from),
        geo.get(o.to),
        width,
        height,
        geo.page,
      );
      if (!v) continue;
      const { x, y, c, d, u, v: ey, r, alpha, arrow, draw } = v;
      const l = Math.min(x, c, u),
        t = Math.min(y, d, ey);
      nodes.push({
        id,
        source,
        kind: "edge",
        parents: parents.length ? parents : undefined,
        name: o["x-name"] || o["x-role"],
        alt: o["x-alt"],
        from: o.from,
        to: o.to,
        anchor: o["x-anchor"],
        z: orderKey(o, 0, pos++),
        alpha,
        style: { ...o.style, strokeWidth: v.width },
        path: [x, y, c, d, u, ey, r],
        arrow,
        route: v.route,
        arrowStart: v.arrowStart,
        draw,
        text: o.label,
        box: [l, t, Math.max(x, c, u) - l, Math.max(y, d, ey) - t],
      });
      continue;
    }
    const p = geo.get(id);
    if (!p || p.alpha <= 0) continue;
    const quad =
      p.offset[0] === 0 && p.offset[1] === 0
        ? p.corners
        : p.corners.map(([x, y]): Point => [x + p.offset[0], y + p.offset[1]]);
    const w = o.w || 1,
      h = o.h || 1;
    if (p.back) issues.push("BACK_FACE:" + id);
    if (frame.fx.get(id)?.spawn) issues.push("TEXT_ANCHOR:" + id);
    const kind = o["x-kind"] ?? o.type;
    nodes.push({
      id,
      source,
      kind,
      parents: parents.length ? parents : undefined,
      name: o["x-name"] || o["x-role"],
      alt: o["x-alt"],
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
      geometry: p.outline,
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
  if (settings.parallax && !frame.parallax && !flat) {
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
