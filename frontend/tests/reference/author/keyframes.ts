import type {
  MotionAction,
  PropertyKeyframe,
} from "../../../engine/motion/types";
import { sampleKeys } from "../motion/keyframes";
import { curve, pathSamples } from "../motion/math";

// Never rewrite a preset on read. Only a planar move can be expanded into
// one position track. Keep its source parameters to allow an explicit restore.
export function expandPath(a: MotionAction): MotionAction | undefined {
  const points = a.path;
  if (
    a.kind !== "path" ||
    a.locked ||
    a.relativePath ||
    !points ||
    points.length < 2 ||
    points.some((p) => p.z != null || p.w != null || p.h != null)
  )
    return;
  const keys: PropertyKeyframe[] = [];
  const point = (t: number, x: number, y: number) => ({ t, value: { x, y } });
  if (points.every((p) => p.t != null)) {
    for (const p of points) keys.push(point(p.t!, p.x, p.y));
  } else {
    if (points.some((p) => p.t != null)) return;
    const { path, dist } = pathSamples(points, a.curve);
    const length = dist[dist.length - 1];
    for (const [i, p] of path.entries()) {
      if (!i || dist[i] > dist[i - 1])
        keys.push(point(i ? dist[i] / length : 0, p.x, p.y));
      if (keys.length > 512) return;
    }
    if (!length) keys.push(point(1, points[0].x, points[0].y));
  }
  const { path, curve, ...rest } = a;
  return {
    ...rest,
    kind: "keyframes",
    property: "position",
    keys,
    preset: { kind: "path", path, curve },
  };
}

// Select the first crossing of a key on a non-monotone motion clock.
// An explicit last key always seeks the final pose, even for spring easing.
export function keyTime(a: MotionAction, t: number) {
  if (t <= 0 || t >= 1 || a.ease === "linear") return t;
  let lo = 0,
    hi = 1;
  for (let i = 1; i <= 256; i++) {
    if (curve(a, i / 256, true) >= t) {
      lo = (i - 1) / 256;
      hi = i / 256;
      break;
    }
  }
  for (let i = 0; i < 25; i++) {
    const mid = (lo + hi) / 2;
    if (curve(a, mid, true) < t) lo = mid;
    else hi = mid;
  }
  return hi;
}

// PowerPoint stores times as hundred-thousandths of the cue. Keep authored
// knots and the left limit of a hold, adding samples only for curved clocks.
export function officeKeys(a: MotionAction) {
  const times = new Set<number>([0, 100000]);
  const keys = a.keys!;
  const eased = a.ease !== "linear";
  const sampled =
    eased ||
    keys.some((k) => k.ease && k.ease !== "linear" && k.ease !== "hold");
  if (sampled)
    for (let i = 1; i < 64; i++) times.add(Math.round((i * 100000) / 64));
  for (const [i, k] of keys.entries()) {
    const t = Math.round(keyTime(a, k.t) * 100000);
    times.add(t);
    if (i && t > 0 && keys[i - 1].ease === "hold") times.add(t - 1);
  }
  return [...times]
    .sort((x, y) => x - y)
    .map((tm) => {
      const t = curve(a, tm / 100000, true);
      const value = sampleKeys(a.property!, keys, t);
      return {
        tm,
        ...(typeof value === "number"
          ? { [a.property!]: value }
          : (value as Record<string, number>)),
      };
    });
}
