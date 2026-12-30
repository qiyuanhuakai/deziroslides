import type { Effects, Obj } from "../plan";
import { colorMix, curve } from "./math";
import {
  clamp,
  mix,
  properties,
  type MotionAction,
  type Property,
  type PropertyKeyframe,
  type PropertyValue,
} from "../../../engine/motion/types";

// An outgoing easing curve belongs to a single interval. Find that interval
// from the requested time every time, including reverse playback and jumps.
export function sampleKeys(
  property: Property,
  keys: PropertyKeyframe[],
  t: number,
): PropertyValue {
  if (t <= 0) return keys[0].value;
  if (t >= 1) return keys[keys.length - 1].value;
  let lo = 0,
    hi = keys.length - 1;
  while (hi - lo > 1) {
    const mid = (hi + lo) >> 1;
    if (keys[mid].t <= t) lo = mid;
    else hi = mid;
  }
  const a = keys[lo],
    b = keys[hi];
  const spec = properties[property];
  if (t === a.t || a.ease === "hold" || spec.type === "discrete")
    return a.value;
  const r = curve(a, (t - a.t) / (b.t - a.t));
  if (spec.type === "color")
    return colorMix(a.value as string, b.value as string, clamp(r));
  if ("components" in spec) {
    const value: Record<string, number> = {};
    for (const k of spec.components)
      value[k] = mix((a.value as Obj)[k], (b.value as Obj)[k], r);
    return value;
  }
  return mix(a.value as number, b.value as number, r);
}

function component(
  property: Property,
  prior: unknown,
  value: number,
  add: boolean,
) {
  const spec = properties[property];
  if (!("min" in spec)) return value;
  const base = typeof prior === "number" ? prior : spec.default;
  return clamp((add ? base : 0) + value, spec.min, spec.max);
}

// Callers own this frame's shallow copies of the object, camera and effects.
// Only catalog keys may reach a setter. Never traverse a user-provided path.
export function applyKeys(a: MotionAction, t: number, o: Obj, fx?: Effects) {
  const path = a.property;
  if (!path || !Object.hasOwn(properties, path) || !a.keys?.length) return;
  const value = sampleKeys(path, a.keys, t);
  const add = a.blend === "add";
  if (path === "edge.control" || path === "anchor.offset") {
    if (!fx) return;
    const field = path === "edge.control" ? "controlOffset" : "labelOffset";
    fx[field] = {
      x: component("x", fx[field]?.x, (value as Obj).x, add),
      y: component("y", fx[field]?.y, (value as Obj).y, add),
    };
    return;
  }
  const spec = properties[path];
  if ("components" in spec) {
    for (const k of spec.components)
      o[k] = component(k as Property, o[k], (value as Obj)[k], add);
    return;
  }
  const field = path.slice(path.indexOf(".") + 1);
  const dest = path.startsWith("style.") ? (o.style = { ...o.style }) : o;
  dest[field] =
    typeof value === "number"
      ? component(path, dest[field], value, add)
      : value;
}
