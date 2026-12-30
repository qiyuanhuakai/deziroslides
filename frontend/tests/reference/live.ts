import { simulationVars } from "./simulationInput";
import { simulationState } from "./dynamics";
import { diagramState } from "./diagrams";
import { constrain } from "./constraints";
import {
  crossPage,
  type Deck,
  fork,
  type Frame,
  type State,
  type Obj,
  type Plan,
} from "./plan";
import {
  bindingKey,
  finite,
  get,
  resolveBindings,
  type Value,
} from "./expressions";
import {
  initExplore,
  sceneDef,
  type Location,
  type Exploration,
} from "./journey";
import { clamp, type Column } from "./stages";
import { fitCamera, poseState, poseFor, type SpaceOptions } from "./spatial";

const markup = (v: Value) =>
  String(v)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
const numericFields = new Set([
  "x",
  "y",
  "z",
  "w",
  "h",
  "scale",
  "rotateX",
  "rotateY",
  "rotateZ",
  "opacity",
  "zoom",
  "tiltX",
  "tiltY",
  "roll",
  "perspective",
  "fontSize",
  "strokeWidth",
  "radius",
]);
function typed(key: string, val: Value) {
  if (!numericFields.has(key)) return val;
  const n = Number(val);
  if (!finite(n)) throw Error("INVALID_NUMBER");
  switch (key) {
    case "opacity":
      return clamp(n, 0, 1);
    case "perspective":
      return clamp(n, 100, 1e7);
    case "zoom":
    case "scale":
      return clamp(n, 0.001, 128);
    case "w":
    case "h":
    case "fontSize":
      return clamp(n, 1, 1e5);
    case "tiltX":
    case "tiltY":
      return clamp(n, -85, 85);
    default:
      return clamp(n, -1e7, 1e7);
  }
}
// Base fields belong to the addressed scene. IDs may be reused on the
// next slide, in a comparison pane or in a linked exploration. Index only
// immutable public states and keep the index no longer than its route.
const bases = new WeakMap<Plan, Map<string, State>>();
function sceneBase(plan: Plan, sid: string) {
  if (!sid) return plan.base;
  let byID = bases.get(plan);
  if (!byID) {
    byID = new Map();
    const meta = plan.document.meta;
    for (const [id, child] of Object.entries(
      (meta["x-subplans"] ?? {}) as Record<string, Plan>,
    ))
      byID.set(id, child.base);
    byID.set(plan.stops?.[0]?.sceneId ?? meta["x-sceneId"] ?? "", plan.base);
    for (const [j, part] of plan.steps.entries()) {
      const dest = plan.stops?.[j + 1]?.sceneId;
      if (dest && part.transition) byID.set(dest, part.transition.base);
    }
    bases.set(plan, byID);
  }
  return byID.get(sid);
}

export const fieldReader =
  (plan: Plan, state: State, sid = "") =>
  (id: string, key: string, read: "base" | "final") => {
    const item = get(
      read === "base" ? sceneBase(plan, sid)?.elements : state.elements,
      id,
    );
    return key.startsWith("style.")
      ? get(item?.style, key.slice(6))
      : get(item, key);
  };
export function bindState(
  plan: Plan,
  initial: State,
  local: Location | Column,
  shared: Obj,
  issues: string[],
  w: number,
  h: number,
  clock?: Record<string, number>,
): State {
  const scene = sceneDef(plan, local.sceneId);
  if (!scene.bindings?.length) return initial;
  const values = resolveBindings(
    scene,
    {
      vars: local.vars,
      shared,
      clock,
      field: fieldReader(plan, initial, local.sceneId),
      tables: plan.document.meta["x-tables"],
    },
    issues,
  );
  const next = fork(initial);
  let focus = "";
  for (const b of scene.bindings) {
    const prop = b.property,
      id = b.targetId,
      key = bindingKey(b),
      value = values[key];
    try {
      if (id === "camera") {
        if (prop === "target")
          focus = Array.isArray(value) ? (value[0] ?? "") : String(value);
        else next.camera[prop] = typed(prop, value);
        continue;
      }
      const src = get(next.elements, id);
      if (!src) continue; // This object may be introduced by a later step.
      const o: Obj = (next.elements[id] = { ...src });
      if (prop === "text" || prop === "content" || prop === "value") {
        o[o.type === "shape" ? "text" : "content"] = markup(value);
        if (o["x-kind"] === "code" || o["x-kind"] === "equation")
          o["x-source"] = String(value);
        if (o["x-kind"] === "markdown") o["x-source"] = markup(value);
      } else if (prop === "label") o.label = String(value);
      else if (prop === "visible") o.visible = !!value;
      else if (prop === "data") {
        const dataset = o["x-dataset"];
        if (dataset)
          o["x-dataset"] = {
            ...dataset,
            rows: dataset.rows.map((r: Obj) =>
              r.id === b.rowId
                ? { ...r, values: { ...r.values, [b.columnId]: value } }
                : r,
            ),
          };
      } else if (prop.startsWith("style.")) {
        const k = prop.slice(6);
        o.style = { ...o.style, [k]: typed(k, value) };
      } else if (numericFields.has(prop)) o[prop] = typed(prop, value);
    } catch (e) {
      issues.push((e as Error).message + " " + key);
    }
  }
  if (focus && get(next.elements, focus))
    next.camera = fitCamera(next, w, h, { action: "focus", ids: [focus] });
  return next;
}

// Resolve both ends before mixing their geometry. The outgoing frame uses
// its own variables and final clock and keeps its curves during the fade.
export function liveBoundary(
  plan: Plan,
  deck: Deck,
  step: number,
  ms: number,
  local: Location | Column,
  x: Exploration,
  issues: string[],
  scale: number,
): Frame | undefined {
  const part = deck.plan.steps[step - 1];
  if (!part?.transition || ms >= part.durationMs || !deck.plan.stops) return;
  const active = (i: number) => {
    const sid = deck.plan.stops![i].sceneId;
    const def = sceneDef(plan, sid);
    return (
      def.simulations?.length ||
      def.composites?.length ||
      def.diagrams?.length ||
      def.bindings?.length ||
      def.motionControls?.length
    );
  };
  if (!active(step) && !active(step - 1)) return;
  return crossPage(deck, step, part.transition, ms, (frame, i) => {
    if (!active(i)) return frame;
    const side =
      deck.plan.stops![i].sceneId === local.sceneId
        ? local
        : initExplore(deck.plan, i).local;
    return liveFrame(
      plan,
      { ...frame, viewportScale: scale },
      side,
      x,
      issues,
      deck.width,
      deck.height,
    );
  });
}

export function liveFrame(
  plan: Plan,
  frame: Frame,
  local: Location | Column,
  x: Exploration,
  issues: string[],
  w: number,
  h: number,
) {
  const def = sceneDef(plan, local.sceneId);
  if (def.simulations?.length)
    local = {
      ...local,
      vars: simulationVars(local, def, frame.clock?.sceneMs ?? 0),
    };
  let s = bindState(
    plan,
    frame.state,
    local,
    x.shared,
    issues,
    w,
    h,
    frame.clock,
  );
  const info = def;
  if (info.diagrams?.length) {
    s = diagramState(
      s,
      info.diagrams,
      {
        vars: local.vars,
        shared: x.shared,
        tables: plan.document.meta["x-tables"],
        clock: frame.clock,
        field: fieldReader(plan, s, local.sceneId),
      },
      issues,
      frame.viewportScale ?? 1,
    );
  }
  if (info.simulations?.length) {
    s = simulationState(
      s,
      info,
      frame.clock?.sceneMs ?? 0,
      local.simulationInputs,
      issues,
      frame.clock?.stepProgress === 1,
    );
  }
  if (s !== frame.state || !frame.constrained)
    s = constrain({ ...frame, state: s }, local.step, w, h).state;
  // Project only explicitly shared parameters. Updating an emitter leaves
  // its action clock, path and seed untouched, even during a paused visit.
  let motion = frame.motion;
  for (const rule of info.motionControls ?? []) {
    const value = local.vars[rule.variableId] ?? x.shared[rule.variableId];
    if (typeof value !== "number" || !Number.isFinite(value)) continue;
    const list = motion?.get(rule.targetId);
    if (!list) continue;
    if (motion === frame.motion) motion = new Map(motion);
    const next = value * rule.factor + rule.offset;
    motion?.set(
      rule.targetId,
      list.map((m) =>
        m.a.id === rule.actionId
          ? {
              ...m,
              a: {
                ...m.a,
                [rule.property]:
                  rule.property === "count" ? Math.round(next) : next,
              },
            }
          : m,
      ),
    );
  }
  const effects: Obj[] = [...(local.effects ?? [])];
  if (local.fan)
    effects.push({
      action: "explode",
      ids: (info.planes ?? []).map((o: Obj) => o.id),
      spacing: local.fan,
    });
  for (const preset of effects) {
    const { to } = poseFor(s, w, h, preset as SpaceOptions);
    s = poseState(s, to);
  }
  if (local.camera) s = { ...s, camera: { ...s.camera, ...local.camera } };
  return {
    ...frame,
    state: s,
    motion,
    layers: local.layers,
    spatial: frame.spatial
      ? { ...info.spatial, ...frame.spatial }
      : info.spatial,
  };
}
