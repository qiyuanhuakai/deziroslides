import { shapeOf, type ShapeGeometry } from "../../engine/shapeGeometry";
import { Affine } from "./matrix";
import { Frame, Obj } from "./plan";
export type Box = [number, number, number, number];
export type Point = [number, number];
export type Projection = {
  outline?: ShapeGeometry;
  world: Affine;
  mat: Affine;
  alpha: number;
  box: Box;
  corners: Point[];
  depth: number;
  back: boolean;
  css: string;
  transform?: number[];
  offset: Point;
  point: (u: number, v: number) => Point;
};
export function geometry(
  frame: Frame,
  width: number,
  height: number,
  flat = false,
  spawn?: (id: string, p: Projection) => Point,
  reusable?: Map<string, Projection>,
  // The native painter consumes transform directly. CSS is only needed by
  // browser consumers, where it remains part of every projection.
  css = true,
  capture?: { from?: Map<string, Projection>; to?: Map<string, Projection> },
) {
  const { state: s, fx } = frame,
    c = s.camera;
  const cam = new Affine();
  if (!flat)
    cam
      .rotateSelf(0, 0, -c.roll)
      .rotateSelf(c.tiltX, 0, 0)
      .rotateSelf(0, c.tiltY, 0);
  cam.translateSelf(-c.x, -c.y);
  const result = reusable ?? new Map<string, Projection>();
  const active = new Set<string>();
  const mix = frame.mix;
  const project = (state: Frame["state"]) =>
    geometry({ state, fx: new Map() }, width, height, flat);
  const prev: Map<string, Projection> | undefined =
    mix &&
    (mix.sourceFrame
      ? geometry(mix.sourceFrame, width, height, flat)
      : project(mix.from));
  const incoming: Map<string, Projection> | undefined =
    mix &&
    (mix.targetFrame
      ? geometry(mix.targetFrame, width, height, flat)
      : project(mix.to));
  if (capture) {
    capture.from = prev;
    capture.to = incoming;
  }
  function element(id: string): Projection {
    const done = result.get(id);
    if (done) return done;
    active.add(id);
    const o = s.elements[id],
      f = fx.get(id);
    const p: Projection | undefined = o.parentId
      ? element(o.parentId)
      : undefined;
    const w = o.w ?? 0,
      h = o.h ?? 0,
      x = o.pivotX ?? w / 2,
      y = o.pivotY ?? h / 2;
    const scale = (o.scale ?? 1) * (f?.scale ?? 1);
    const m = p ? Affine.fromMatrix(p.world) : new Affine();
    const appearance = o["x-appearance"];
    m.translateSelf(
      o.x + x,
      o.y + y,
      flat ? 0 : (o.z ?? 0) + (appearance?.depth ?? 0),
    );
    if (o.rotateZ || (!flat && (o.rotateX || o.rotateY)))
      m.rotateSelf(
        flat ? 0 : o.rotateX || 0,
        flat ? 0 : o.rotateY || 0,
        o.rotateZ || 0,
      );
    m.scaleSelf(scale, scale, scale).translateSelf(-x, -y);
    // Author-defined screen furniture stays in slide coordinates while
    // subjects move. Keep its own animation, pivot and inherited transforms.
    const fixed = o["x-screenFixed"] === true && !o["x-anchor"]?.targetId;
    const a = fixed
      ? new Affine().translateSelf(-width / 2, -height / 2).multiplySelf(m)
      : cam.multiply(m);
    const persp = flat || fixed ? Infinity : c.perspective;
    const zoom = fixed ? 1 : c.zoom;
    const d = (u: number, v: number) =>
      Math.max(100 / persp, 1 - (a.m13 * u + a.m23 * v + a.m43) / persp);
    const point = (u: number, v: number): Point => {
      const z = zoom / d(u, v);
      return [
        width / 2 + z * (a.m11 * u + a.m21 * v + a.m41),
        height / 2 + z * (a.m12 * u + a.m22 * v + a.m42),
      ];
    };
    const anchor: Obj | undefined = o["x-anchor"];
    const target = anchor?.targetId;
    // A label uses one projected point on its subject. Only the visual
    // rectangle becomes screen-aligned; the object's world matrix is kept.
    const attached =
      w &&
      h &&
      target &&
      target !== id &&
      Object.hasOwn(s.elements, target) &&
      !active.has(target) &&
      !["edge", "group"].includes(s.elements[target].type)
        ? element(target)
        : undefined;
    let projectPoint = point;
    let attachedHidden = false;
    if (w && h && (o["x-billboard"] || attached)) {
      const pivot =
        attached?.point(anchor?.u ?? 0.5, anchor?.v ?? 0.5) ??
        point(w / 2, h / 2);
      let cx = pivot[0] + (anchor?.dx ?? 0),
        cy = pivot[1] + (anchor?.dy ?? 0);
      if (attached && !attached.alpha) {
        if (anchor?.hidden === "boundary") {
          [cx, cy] = boundary([cx, cy], width, height, w / 2, h / 2);
        } else attachedHidden = true;
      }
      const ratio =
        anchor?.fixed === true
          ? 1
          : (zoom * Math.hypot(m.m11, m.m12, m.m13)) / d(w / 2, h / 2);
      projectPoint = (u, v) => [
        cx + (u - w / 2) * ratio,
        cy + (v - h / 2) * ratio,
      ];
    }
    let corners = [
      projectPoint(0, 0),
      projectPoint(w, 0),
      projectPoint(w, h),
      projectPoint(0, h),
    ];
    let opacity: number | undefined, depth: number | undefined;
    if (mix) {
      // Project each end with its own camera and hierarchy. Interpolate in
      // common viewport coordinates, including perspective and pivot changes.
      const src = prev!.get(mix.prev.get(id) ?? mix.pairs.get(id) ?? "");
      const dest = incoming!.get(id);
      const { ratio: r, dx, dy } = mix;
      if (src && dest) {
        corners = src.corners.map(([x, y], n) => [
          x + (dest.corners[n][0] - x) * r,
          y + (dest.corners[n][1] - y) * r,
        ]);
        opacity = src.alpha + (dest.alpha - src.alpha) * r;
        depth = src.depth + (dest.depth - src.depth) * r;
      } else if (src || dest) {
        const g = src ?? dest!,
          t = src ? r : r - 1;
        const shift = src && mix.mode === "cover" ? 0 : t;
        const zoom =
          (mix.mode === "pushIn" ? 0.35 : mix.mode === "pullOut" ? -0.35 : 0) *
          t;
        corners = g.corners.map(([x, y]) => [
          x + dx * shift + (x - width / 2) * zoom,
          y + dy * shift + (y - height / 2) * zoom,
        ]);
        opacity = g.alpha * (dx || dy ? 1 : src ? 1 - r : r);
        depth = g.depth;
      }
    }
    const [tl, tr, br, bl] = corners;
    if (mix && w && h)
      projectPoint = (x, y) =>
        [0, 1].map(
          (i) =>
            (tl[i] * (1 - x / w) + (tr[i] * x) / w) * (1 - y / h) +
            ((bl[i] * (1 - x / w) + (br[i] * x) / w) * y) / h,
        ) as Point;
    const l = Math.min(tl[0], tr[0], br[0], bl[0]),
      t = Math.min(tl[1], tr[1], br[1], bl[1]);
    const box: Box = [
      l,
      t,
      Math.max(tl[0], tr[0], br[0], bl[0]) - l,
      Math.max(tl[1], tr[1], br[1], bl[1]) - t,
    ];
    const offset: Point = [
      (attached ? 0 : (p?.offset[0] ?? 0)) +
        (f?.dx ?? 0) +
        (f?.labelOffset?.x ?? 0),
      (attached ? 0 : (p?.offset[1] ?? 0)) +
        (f?.dy ?? 0) +
        (f?.labelOffset?.y ?? 0),
    ];
    const g: Projection = {
      outline: shapeOf(o),
      world: m,
      mat: a,
      alpha:
        opacity ??
        (o.visible === false ||
        (appearance?.startMs != null &&
          (frame.timeMs ?? 0) < appearance.startMs) ||
        (appearance?.endMs != null && (frame.timeMs ?? 0) > appearance.endMs) ||
        attachedHidden ||
        frame.layers?.[o["x-layerId"]] === false
          ? 0
          : (o.opacity ?? 1) * (p?.alpha ?? 1) * (f?.alpha ?? 1)),
      box,
      corners,
      depth:
        depth ??
        (attached ? attached.depth + 0.1 : a.m13 * x + a.m23 * y + a.m43),
      back:
        (tr[0] - tl[0]) * (bl[1] - tl[1]) < (tr[1] - tl[1]) * (bl[0] - tl[0]),
      css: "",
      offset,
      point: (u, v) => {
        const [x, y] = projectPoint(w * u, h * v);
        return [x + offset[0], y + offset[1]];
      },
    };
    if (frame.parallax && !flat && !fixed && !attached && o.type !== "group") {
      const amount =
        Math.max(-1, Math.min(1, g.depth / c.perspective)) *
        (appearance?.parallax ?? 1);
      offset[0] += frame.parallax[0] * amount;
      offset[1] += frame.parallax[1] * amount;
    }
    if (f?.spawn && spawn) {
      const [u, v] = spawn(id, g);
      offset[0] += (u - point(x, y)[0]) * (1 - f.progress!);
      offset[1] += (v - point(x, y)[1]) * (1 - f.progress!);
    }
    box[0] += offset[0];
    box[1] += offset[1];
    // Homography of the four projected corners, including the near-plane clamp.
    const dx1 = tr[0] - br[0],
      dx2 = bl[0] - br[0],
      dx3 = tl[0] - tr[0] + br[0] - bl[0];
    const dy1 = tr[1] - br[1],
      dy2 = bl[1] - br[1],
      dy3 = tl[1] - tr[1] + br[1] - bl[1];
    const det = dx1 * dy2 - dx2 * dy1;
    const u = Math.abs(det) < 1e-9 ? 0 : (dx3 * dy2 - dx2 * dy3) / det,
      v = Math.abs(det) < 1e-9 ? 0 : (dx1 * dy3 - dx3 * dy1) / det;
    if (w && h) {
      const A = (tr[0] * (1 + u) - tl[0]) / w,
        B = (tr[1] * (1 + u) - tl[1]) / w,
        C = (bl[0] * (1 + v) - tl[0]) / h,
        D = (bl[1] * (1 + v) - tl[1]) / h;
      const gx = u / w,
        gy = v / h;
      g.transform = [
        A + offset[0] * gx,
        B + offset[1] * gx,
        C + offset[0] * gy,
        D + offset[1] * gy,
        tl[0] + offset[0],
        tl[1] + offset[1],
        gx,
        gy,
      ];
      if (css)
        g.css =
          "translate(" +
          offset[0] +
          "px," +
          offset[1] +
          "px) matrix3d(" +
          [A, B, 0, u / w, C, D, 0, v / h, 0, 0, 1, 0, tl[0], tl[1], 0, 1].join(
            ",",
          ) +
          ")";
    }
    if (mix && w && h)
      g.point = (s, t) => {
        const z = 1 + u * s + v * t;
        return [
          (tl[0] * (1 - s - t) + tr[0] * (1 + u) * s + bl[0] * (1 + v) * t) /
            z +
            offset[0],
          (tl[1] * (1 - s - t) + tr[1] * (1 + u) * s + bl[1] * (1 + v) * t) /
            z +
            offset[1],
        ];
      };
    active.delete(id);
    result.set(id, g);
    return g;
  }
  for (const id of s.order) if (s.elements[id].type !== "edge") element(id);
  // A detached connector endpoint remains on the slide plane as the camera moves.
  const page = (u: number, v: number): Point => {
    const z =
      c.zoom /
      (flat
        ? 1
        : Math.max(
            100 / c.perspective,
            1 - (cam.m13 * u + cam.m23 * v + cam.m43) / c.perspective,
          ));
    return [
      width / 2 + z * (cam.m11 * u + cam.m21 * v + cam.m41),
      height / 2 + z * (cam.m12 * u + cam.m22 * v + cam.m42),
    ];
  };
  return Object.assign(result, { page });
}
export function boundary(
  [x, y]: Point,
  width: number,
  height: number,
  px = 8,
  py = 8,
): Point {
  const dx = x - width / 2,
    dy = y - height / 2;
  const factor = Math.min(
    Math.max(0, width / 2 - px) / Math.max(0.00001, Math.abs(dx)),
    Math.max(0, height / 2 - py) / Math.max(0.00001, Math.abs(dy)),
  );
  if (!dx && !dy) return [width / 2, py];
  return [width / 2 + dx * factor, height / 2 + dy * factor];
}
export function localDelta(
  dx: number,
  dy: number,
  o: Obj,
  geo: Map<string, Projection>,
  zoom: number,
): Point {
  const m = geo.get(o.parentId)?.world;
  if (!m) return [dx / zoom, dy / zoom];
  const det = (m.m11 * m.m22 - m.m12 * m.m21) * zoom;
  if (Math.abs(det) < 1e-7) return [0, 0];
  return [(dx * m.m22 - dy * m.m21) / det, (dy * m.m11 - dx * m.m12) / det];
}
