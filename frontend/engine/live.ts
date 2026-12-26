import { constrain } from "./constraints";
import { fork, type Frame, type State, type Obj, type Plan } from "./plan";
import {
  bindingKey,
  finite,
  get,
  resolveBindings,
  type Value,
} from "./expressions";
import { sceneDef, type Location, type Exploration } from "./journey";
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
export function bindState(
  plan: Plan,
  initial: State,
  local: Location | Column,
  shared: Obj,
  issues: string[],
  w: number,
  h: number,
): State {
  const scene = sceneDef(plan, local.sceneId);
  if (!scene.bindings?.length) return initial;
  const values = resolveBindings(
    scene,
    { vars: local.vars, shared, tables: plan.document.meta["x-tables"] },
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

export function liveFrame(
  plan: Plan,
  frame: Frame,
  local: Location | Column,
  x: Exploration,
  issues: string[],
  w: number,
  h: number,
) {
  let s = bindState(plan, frame.state, local, x.shared, issues, w, h);
  if (s !== frame.state || !frame.constrained)
    s = constrain({ ...frame, state: s }, local.step, w, h).state;
  const info = sceneDef(plan, local.sceneId);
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
    layers: local.layers,
    spatial: frame.spatial
      ? { ...info.spatial, ...frame.spatial }
      : info.spatial,
  };
}
