import { Affine } from "./matrix";
import { emptyFrame, fork, type Obj, type State } from "./plan";
import { geometry } from "./project";

export type SpatialAction =
  | "explode"
  | "assemble"
  | "stack"
  | "peel"
  | "focus"
  | "orbit"
  | "front"
  | "flip"
  | "restoreCamera"
  | "camera";
export type SpaceOptions = {
  action: SpatialAction;
  ids: string[];
  axis?: "x" | "y" | "z";
  spacing?: number;
  centered?: boolean;
  padding?: number;
  angleX?: number;
  angleY?: number;
  distance?: number;
  faceOn?: boolean;
  back?: string;
  reverse?: boolean;
  camera?: Obj;
};
export type Pose = { camera?: Obj; elements: Record<string, Obj> };
export const limit = (val: number, min: number, max: number) =>
  Math.min(max, Math.max(min, val));
function selectedItems(s: State, ids: string[]) {
  const picked = new Set(ids);
  return s.order.filter((id) => {
    const o = s.elements[id];
    if (!o || ["group", "edge"].includes(o.type) || o["x-master"]) return false;
    for (let k: string | undefined = id; k; k = s.elements[k]?.parentId)
      if (picked.has(k)) return true;
    return false;
  });
}
export function rootSelection(s: State, ids: string[]) {
  const picked = new Set(ids);
  return ids.filter((id) => {
    if (!Object.hasOwn(s.elements, id)) return false;
    for (let k = s.elements[id].parentId; k; k = s.elements[k]?.parentId)
      if (picked.has(k)) return false;
    return true;
  });
}
const degrees = 180 / Math.PI;
function rotation(c: Obj) {
  return new Affine()
    .rotateSelf(0, 0, -c.roll)
    .rotateSelf(c.tiltX, 0, 0)
    .rotateSelf(0, c.tiltY, 0);
}
// Aim the optical axis at a world point. A target away from Z=0 requires
// a translation in X/Y even if the author only changed the tilt.
function aim(camera: Obj, x: number, y: number, z: number) {
  const r = rotation(camera);
  const det = r.m11 * r.m22 - r.m21 * r.m12;
  if (Math.abs(det) < 1e-6) return { ...camera, x, y };
  return {
    ...camera,
    x: x + (z * (r.m31 * r.m22 - r.m21 * r.m32)) / det,
    y: y + (z * (r.m11 * r.m32 - r.m12 * r.m31)) / det,
  };
}

export function fitCamera(
  state: State,
  width: number,
  height: number,
  opts: SpaceOptions,
): Obj {
  const geo = geometry(emptyFrame(state), width, height);
  const ids = selectedItems(state, opts.ids).filter(
    (id) => geo.get(id)!.alpha > 0,
  );
  const cam = { ...state.camera };
  const pad = limit(opts.padding ?? 48, 0, Math.min(width, height) * 0.45);
  const points: { x: number; y: number; z: number }[] = [];
  for (const id of ids) {
    const m = geo.get(id)!.world,
      { w, h } = state.elements[id];
    for (const x of [0, w])
      for (const y of [0, h]) points.push(m.transformPoint({ x, y }));
  }
  const mid = (key: "x" | "y" | "z", base: number) => {
    if (!points.length) return base;
    let a = Infinity,
      b = -Infinity;
    for (const p of points) {
      a = Math.min(a, p[key]);
      b = Math.max(b, p[key]);
    }
    return (a + b) / 2;
  };
  if (opts.action === "orbit") {
    cam.tiltX = limit(opts.angleX ?? 16, -75, 75);
    cam.tiltY = limit(opts.angleY ?? -26, -75, 75);
    cam.perspective = Math.max(160, opts.distance ?? cam.perspective);
  } else if (opts.faceOn && ids.length) {
    const m = geo.get(ids[0])!.world;
    cam.tiltY = limit(Math.atan2(-m.m31, m.m33) * degrees, -85, 85);
    cam.tiltX = limit(
      Math.atan2(m.m32, Math.hypot(m.m31, m.m33)) * degrees,
      -85,
      85,
    );
    cam.roll = 0;
    const upright = rotation(cam).multiply(m);
    cam.roll = Math.atan2(upright.m12, upright.m11) * degrees;
  }
  const target: Obj = aim(cam, mid("x", cam.x), mid("y", cam.y), mid("z", 0));
  const mat = rotation(target).translateSelf(-target.x, -target.y);
  for (const pt of points)
    target.perspective = Math.max(
      target.perspective,
      mat.transformPoint(pt).z + 140,
    );
  if (!ids.length) return target;
  const bounds = geometry(
    emptyFrame({ ...state, camera: { ...target, zoom: 1 } }),
    width,
    height,
  );
  let zoom = opts.action === "orbit" ? cam.zoom : 12;
  for (const id of ids) {
    for (const [x, y] of bounds.get(id)!.corners) {
      zoom = Math.min(
        zoom,
        (width / 2 - pad) / Math.max(0.001, Math.abs(x - width / 2)),
        (height / 2 - pad) / Math.max(0.001, Math.abs(y - height / 2)),
      );
    }
  }
  return { ...target, zoom: Math.max(0.001, zoom) };
}
export function poseState(s: State, pose?: Pose): State {
  if (!pose) return s;
  const next = fork(s);
  if (pose.camera) Object.assign(next.camera, pose.camera);
  for (const [id, patch] of Object.entries(pose.elements)) {
    if (Object.hasOwn(s.elements, id))
      next.elements[id] = { ...s.elements[id], ...patch };
  }
  return next;
}

// A preset produces ordinary editable keyframes. Keep the old coordinates
// next to the new ones, so assembling never needs to invert a rounded move.
export function poseFor(
  s: State,
  width: number,
  height: number,
  opts: SpaceOptions,
): { to: Pose; before: Pose } {
  const ids = rootSelection(s, opts.ids);
  if (opts.reverse) ids.reverse();
  const before: Pose = { elements: Object.create(null) },
    to: Pose = { elements: Object.create(null) };
  const axis = opts.axis ?? "z",
    spacing = opts.spacing ?? 84;
  const { action } = opts;
  if (["focus", "orbit", "front", "camera", "restoreCamera"].includes(action)) {
    before.camera = { ...s.camera };
    to.camera =
      action === "front"
        ? { ...s.camera, tiltX: 0, tiltY: 0, roll: 0 }
        : action === "camera" || action === "restoreCamera"
          ? { ...s.camera, ...opts.camera }
          : fitCamera(s, width, height, opts);
    return { to, before };
  }
  for (const [i, id] of ids.entries()) {
    const o = s.elements[id];
    if (!o || o.type === "edge" || o["x-master"]) continue;
    let patch: Obj;
    // A centered depth fan can slip under an opaque canvas background.
    const origin = opts.centered || axis !== "z" ? (ids.length - 1) * 0.5 : 0;
    const offset = (i - origin) * spacing;
    if (action === "flip") {
      const key = axis === "x" ? "rotateX" : "rotateY";
      if (!["shape", "text"].includes(o.type)) continue;
      patch = {
        [key]: (o[key] ?? 0) + 180,
        ...(opts.back === undefined ? {} : { backContent: opts.back }),
      };
    } else if (action === "stack") {
      patch = { [axis]: offset };
    } else if (action === "peel") {
      patch = { [axis]: (o[axis] ?? 0) + (ids.length - 1 - i) * spacing };
    } else {
      patch = {
        [axis]: (o[axis] ?? 0) + (action === "assemble" ? -1 : 1) * offset,
      };
    }
    const saved: Obj = {};
    for (const k of Object.keys(patch))
      saved[k] = o[k] ?? (k === "backContent" ? "" : 0);
    before.elements[id] = saved;
    to.elements[id] = patch;
  }
  return { to, before };
}

export function spatialOps(
  opts: SpaceOptions,
  pose: Pose,
  duration: number,
  ease: string,
  prefix: string,
) {
  const ops: Obj[] = [];
  const add = (op: Obj) =>
    ops.push({ op_id: prefix + "_" + ops.length, at: 0, ...op });
  if (pose.camera)
    add({
      action: "camera",
      to: pose.camera,
      anim: { type: "camera3d", duration, ease },
    });
  let i = 0;
  for (const [targetId, patch] of Object.entries(pose.elements)) {
    const { backContent, ...set } = patch;
    const at = opts.action === "peel" ? i++ * Math.round(duration * 0.72) : 0;
    const flip = "rotateY" in set || "rotateX" in set;
    // The back text must already exist when the card crosses 90 degrees.
    if (backContent !== undefined)
      add({ action: "update", targetId, at, set: { backContent } });
    const anim: Obj = {
      type: flip ? "flip3d" : Object.hasOwn(set, "z") ? "elevate" : "morph",
      duration,
      ease,
    };
    if (flip) anim.axis = Object.hasOwn(set, "rotateX") ? "X" : "Y";
    add({ action: "update", targetId, set, at, anim });
  }
  return ops;
}
