import { Frame, Obj } from "./plan";
export type Box = [number, number, number, number];
export type Point = [number, number];
export type Projection = {
  world: DOMMatrix;
  mat: DOMMatrix;
  alpha: number;
  box: Box;
  corners: Point[];
  depth: number;
  back: boolean;
  css: string;
  offset: Point;
};
export function geometry(
  frame: Frame,
  width: number,
  height: number,
  flat = false,
  spawn?: (id: string, p: Projection) => Point,
) {
  const { state: s, fx } = frame,
    c = s.camera;
  const cam = new DOMMatrix();
  if (!flat)
    cam
      .rotateSelf(0, 0, -c.roll)
      .rotateSelf(c.tiltX, 0, 0)
      .rotateSelf(0, c.tiltY, 0);
  cam.translateSelf(-c.x, -c.y);
  const result = new Map<string, Projection>();
  const mix = frame.mix;
  const project = (state: Frame["state"]) =>
    geometry({ state, fx: new Map() }, width, height, flat);
  const prev: Map<string, Projection> | undefined = mix && project(mix.from);
  const incoming: Map<string, Projection> | undefined = mix && project(mix.to);
  function element(id: string): Projection {
    const done = result.get(id);
    if (done) return done;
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
    const m = p ? DOMMatrix.fromMatrix(p.world) : new DOMMatrix();
    m.translateSelf(o.x + x, o.y + y, flat ? 0 : o.z || 0);
    if (o.rotateZ || (!flat && (o.rotateX || o.rotateY)))
      m.rotateSelf(
        flat ? 0 : o.rotateX || 0,
        flat ? 0 : o.rotateY || 0,
        o.rotateZ || 0,
      );
    m.scaleSelf(scale, scale, scale).translateSelf(-x, -y);
    const a = cam.multiply(m);
    const persp = flat ? Infinity : c.perspective;
    const d = (u: number, v: number) =>
      Math.max(100 / persp, 1 - (a.m13 * u + a.m23 * v + a.m43) / persp);
    const point = (u: number, v: number): Point => {
      const z = c.zoom / d(u, v);
      return [
        width / 2 + z * (a.m11 * u + a.m21 * v + a.m41),
        height / 2 + z * (a.m12 * u + a.m22 * v + a.m42),
      ];
    };
    let corners = [point(0, 0), point(w, 0), point(w, h), point(0, h)];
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
        corners = g.corners.map(([x, y]) => [x + dx * t, y + dy * t]);
        opacity = g.alpha * (dx || dy ? 1 : src ? 1 - r : r);
        depth = g.depth;
      }
    }
    const [tl, tr, br, bl] = corners;
    const l = Math.min(tl[0], tr[0], br[0], bl[0]),
      t = Math.min(tl[1], tr[1], br[1], bl[1]);
    const box: Box = [
      l,
      t,
      Math.max(tl[0], tr[0], br[0], bl[0]) - l,
      Math.max(tl[1], tr[1], br[1], bl[1]) - t,
    ];
    const offset: Point = [
      (p?.offset[0] ?? 0) + (f?.dx ?? 0),
      (p?.offset[1] ?? 0) + (f?.dy ?? 0),
    ];
    const g: Projection = {
      world: m,
      mat: a,
      alpha:
        opacity ??
        (o.visible === false
          ? 0
          : (o.opacity ?? 1) * (p?.alpha ?? 1) * (f?.alpha ?? 1)),
      box,
      corners,
      depth: depth ?? a.m13 * x + a.m23 * y + a.m43,
      back:
        (tr[0] - tl[0]) * (bl[1] - tl[1]) < (tr[1] - tl[1]) * (bl[0] - tl[0]),
      css: "",
      offset,
    };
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
    result.set(id, g);
    return g;
  }
  for (const id of s.order) if (s.elements[id].type !== "edge") element(id);
  return result;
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
