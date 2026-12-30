import type { Frame, Obj, State } from "./plan";
import { shapeOf } from "../../engine/shapeGeometry";
import { geometry } from "./project";
import { Affine } from "./matrix";
import { fitCamera } from "./spatial";

export type Relation = {
  id: string;
  type:
    | "follow"
    | "anchor"
    | "connect"
    | "align"
    | "distribute"
    | "arrange"
    | "data"
    | "visible"
    | "fit";
  targetId: string;
  sourceIds: string[];
  first: number;
  last: number;
  params: Obj;
};
export type SemanticEntity = {
  id: string;
  name: string;
  role: string;
  inferred?: boolean;
  description?: string;
  source?: string;
  defaults?: Obj;
};
export type Occurrence = {
  id: string;
  entityId: string;
  elementId: string;
  overrides?: Obj;
};
export type Parameter = {
  id: string;
  type: string;
  default: unknown;
  min?: number;
  max?: number;
  options?: string[];
  labelEn?: string;
  labelZh?: string;
  unit?: string;
  bindings?: { slot: string; property: string }[];
};
export type Component = {
  id: string;
  name: string;
  version: number;
  parameters: Parameter[];
  slots: string[];
  family?: string;
};
export type Instance = {
  id: string;
  componentId: string;
  slots: Record<string, string>;
  values?: Obj;
  pinned?: boolean;
};
export type Protection = {
  id: string;
  level: "prefer" | "locked";
  sceneId?: string;
  slideId?: string;
  elementId?: string;
  property?: string;
  subtree?: boolean;
};

function world(s: State, id?: string) {
  const m = new Affine(),
    chain: Obj[] = [];
  for (
    let k = id;
    k && chain.length <= s.order.length;
    k = s.elements[k].parentId
  ) {
    if (!Object.hasOwn(s.elements, k)) break;
    chain.push(s.elements[k]);
  }
  for (const o of chain.reverse()) {
    const x = o.pivotX ?? (o.w ?? 0) / 2,
      y = o.pivotY ?? (o.h ?? 0) / 2,
      k = o.scale ?? 1;
    m.translateSelf(o.x + x, o.y + y, o.z ?? 0)
      .rotateSelf(o.rotateX, o.rotateY, o.rotateZ)
      .scaleSelf(k, k, k)
      .translateSelf(-x, -y);
  }
  return m;
}

function portOn(source: Obj, port: number) {
  const pos = shapeOf(source)?.ports;
  if (!pos?.length) return;
  return pos[port === -1 ? pos.length - 1 : port];
}

// Follow offsets live in the target parent's space. Screen labels use
// projected coordinates instead, including the active camera.
export function placementOffset(
  s: State,
  target: string,
  source: string,
  screen: boolean,
  w: number,
  h: number,
  params: Obj = {},
) {
  const a = s.elements[source],
    o = s.elements[target];
  if (!a || !o) return {};
  if (params.port != null) {
    const anchor = portOn(a, params.port);
    if (!anchor) return {};
    params = {
      ...params,
      u: anchor[0],
      v: anchor[1],
      targetU: params.targetU ?? 0.5,
      targetV: params.targetV ?? 0.5,
    };
  }
  if (screen) {
    const boxes = geometry({ state: s, fx: new Map() }, w, h);
    const from = boxes.get(source)?.point(params.u ?? 0.5, params.v ?? 0.5),
      to = boxes.get(target)?.point(0.5, 0.5);
    return from && to ? { dx: to[0] - from[0], dy: to[1] - from[1] } : {};
  }
  const pt = world(s, source).transformPoint({
    x: (a.w ?? 0) * (params.u ?? 0),
    y: (a.h ?? 0) * (params.v ?? 0),
  });
  const [x, y] = world(s, o.parentId).localPoint(pt.x, pt.y, pt.z);
  return {
    dx: o.x + (o.w ?? 0) * (params.targetU ?? params.u ?? 0) - x,
    dy: o.y + (o.h ?? 0) * (params.targetV ?? params.v ?? 0) - y,
  };
}

export function freezeLabel(s: State, id: string, w: number, h: number): Obj {
  const o = s.elements[id];
  const box = geometry({ state: s, fx: new Map() }, w, h).get(id)?.box;
  if (!box || !o?.w || !o.h) return {};
  const parent = world(s, o.parentId),
    k = Math.max(0.0001, Math.hypot(parent.m11, parent.m12, parent.m13));
  const [cx, cy, z] = parent.localPoint(
    box[0] + box[2] / 2,
    box[1] + box[3] / 2,
    0,
  );
  return {
    screenFixed: true,
    billboard: true,
    scale: box[2] / o.w / k,
    pivotX: o.w / 2,
    pivotY: o.h / 2,
    x: cx - o.w / 2,
    y: cy - o.h / 2,
    z,
  };
}

// The compiler has sorted dependencies and resolved competing soft rules.
// Evaluate against this sample's live values, never a previous rendered frame.
export function constrain(
  frame: Frame,
  index: number,
  w: number,
  h: number,
): Frame {
  const initial = frame.state,
    program = initial.camera["x-constraints"] as Relation[] | undefined;
  if (!program?.length || frame.mix) return frame;
  const s: State = {
    ...initial,
    elements: Object.assign(Object.create(null), initial.elements),
  };
  for (const {
    first,
    last,
    type,
    targetId: id,
    sourceIds: ids,
    params: rawParams,
  } of program) {
    let p = rawParams;
    if (index < first || index > last) continue;
    if (type === "fit") {
      const valid = ids.filter(
        (k) => s.elements[k] && s.elements[k].visible !== false,
      );
      if (valid.length)
        s.camera = fitCamera(s, w, h, {
          action: "focus",
          ids: valid,
          padding: p.padding,
        });
      continue;
    }
    const dest = s.elements[id];
    if (!dest) continue;
    const o = (s.elements[id] = { ...dest });
    const a = s.elements[ids[0]],
      b = s.elements[ids[1]];
    if (type === "data") {
      const [field, key] = p.property.split(".");
      if (key) o[field] = { ...o[field], [key]: p.value };
      else o[field] = p.value;
      continue;
    }
    if (type === "visible") {
      o.visible =
        (!!a && a.visible !== false && a.opacity !== 0) !== !!p.invert;
      continue;
    }
    if (!a) {
      o.visible = false;
      continue;
    }
    if (type === "connect") {
      if (!b) o.visible = false;
      else {
        o.from = a.id;
        o.to = b.id;
      }
      continue;
    }
    if (p.port != null) {
      const anchor = portOn(a, p.port);
      if (!anchor || a.visible === false) {
        o.visible = false;
        continue;
      }
      p = {
        ...p,
        u: anchor[0],
        v: anchor[1],
        targetU: p.targetU ?? 0.5,
        targetV: p.targetV ?? 0.5,
      };
    }
    if (type === "anchor") {
      o["x-anchor"] = {
        ...o["x-anchor"],
        targetId: a.id,
        u: p.u ?? 0.5,
        v: p.v ?? 0.5,
        dx: p.dx ?? 0,
        dy: p.dy ?? 0,
      };
      continue;
    }
    const parent = world(s, o.parentId);
    const locate = (source: Obj) => {
      const pt = world(s, source.id).transformPoint({
        x: (source.w ?? 0) * (p.u ?? 0),
        y: (source.h ?? 0) * (p.v ?? 0),
      });
      return parent.localPoint(pt.x, pt.y, pt.z);
    };
    let [x, y] = locate(a);
    if (type === "distribute" && b) {
      const [x2, y2] = locate(b),
        t = p.fraction ?? 0.5;
      x += (x2 - x) * t;
      y += (y2 - y) * t;
    }
    if (type === "arrange") {
      const n = Math.max(0, p.index ?? 1),
        cols = Math.max(1, p.columns ?? (p.axis === "y" ? 1 : n + 1));
      x += (n % cols) * ((p.width ?? a.w ?? 0) + (p.gap ?? 16));
      y +=
        Math.floor(n / cols) *
        ((p.height ?? a.h ?? 0) + (p.rowGap ?? p.gap ?? 16));
    }
    if (p.axis !== "y")
      o.x = x + (p.dx ?? 0) - (o.w ?? 0) * (p.targetU ?? p.u ?? 0);
    if (p.axis !== "x")
      o.y = y + (p.dy ?? 0) - (o.h ?? 0) * (p.targetV ?? p.v ?? 0);
  }
  return { ...frame, state: s, constrained: true };
}

// The same conversion drives the live drag and the atomic edit. The offsets
// are relative to the source at this frame, including a multi-selection drag.
export function constraintDrag(
  s: State,
  index: number,
  next: Record<string, Obj>,
  preview?: State,
) {
  const program = s.camera["x-constraints"] as Relation[] | undefined;
  const offsets: Record<string, Obj> = Object.create(null);
  if (!program?.length) return { patches: next, offsets };
  const patches: Record<string, Obj> = Object.create(null);
  for (const [id, change] of Object.entries(next)) patches[id] = { ...change };
  const delta = (k: string, axis: string) =>
    next[k]?.[axis] === undefined
      ? 0
      : next[k][axis] - (s.elements[k]?.[axis] ?? 0);
  const result = program.map((r) => {
    if (
      index < r.first ||
      index > r.last ||
      !["follow", "align", "anchor", "distribute", "arrange"].includes(r.type)
    )
      return r;
    const patch = patches[r.targetId];
    if (!patch) return r;
    const params = { ...r.params },
      [a, b] = r.sourceIds;
    const shift: Obj = {};
    for (const axis of ["x", "y"]) {
      if (
        patch[axis] === undefined ||
        params.axis === (axis === "x" ? "y" : "x")
      )
        continue;
      const t = r.type === "distribute" ? (params.fraction ?? 0.5) : 0;
      const inc =
        delta(r.targetId, axis) - (1 - t) * delta(a, axis) - t * delta(b, axis);
      delete patch[axis];
      const key = "d" + axis;
      if (Math.abs(inc) > 1e-6)
        shift[key] = params[key] = (params[key] ?? 0) + inc;
    }
    if (!Object.keys(patch).length) delete patches[r.targetId];
    if (!Object.keys(shift).length) return r;
    offsets[r.id] = shift;
    return { ...r, params };
  });
  if (preview) preview.camera = { ...preview.camera, "x-constraints": result };
  return { patches, offsets };
}
