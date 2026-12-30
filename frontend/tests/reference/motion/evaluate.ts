import { shapeAt } from "./shapePath";
import { applyKeys } from "./keyframes";
import {
  fork,
  type Obj,
  type Frame,
  type State,
  type ElementData,
} from "../plan";
import { fitCamera } from "../spatial";
import {
  clamp,
  mix,
  list,
  type MotionAction,
  type MotionFrame,
  type Cue,
} from "../../../engine/motion/types";
import { curve, staggered, colorMix, pathAt, positionAt } from "./math";

const enter = new Set(["fade", "float", "wipe", "reveal"]);
// Keep grouped targets and their clocks intact. An author may elect to
// show individual objects before their first entrance. The other objects
// keep their original stagger indices and later exits still run.
const entryParts = new Set([
  "paragraphs",
  "levels",
  "rows",
  "columns",
  "grow",
  "line",
  "trace",
  "write",
  "mask",
]);
function presentAtEntry(a: Cue["spec"], id: string) {
  const ids = a["x-entryVisible"];
  return (
    Array.isArray(ids) &&
    ids.includes(id) &&
    (enter.has(a.kind) || (entryParts.has(a.kind) && !a.reverse))
  );
}
const transforms = new Set([
  "transform",
  "match",
  "merge",
  "split",
  "copyTransform",
]);
const transient = new Set([
  "indicate",
  "surround",
  "pulse",
  "color",
  "underline",
  "spotlight",
  "magnify",
  "rowHighlight",
  "max",
  "particles",
  "shadow",
  "flow",
  "glow",
  "blur",
]);
const series = new Set([
  "paragraphs",
  "levels",
  "rows",
  "columns",
  "grow",
  "line",
  "count",
  "dataMorph",
  "trace",
  "write",
  "mask",
]);

export function moment(cue: Cue, i: number, ms: number): MotionFrame {
  const { spec: a, start, end, index } = cue,
    duration = end - start;
  const future = i < index || (i === index && ms < start),
    past = i > index || (i === index && ms >= end);
  const t = future ? 0 : past ? duration : ms - start;
  const raw = future ? 0 : past ? 1 : t / Math.max(1, duration);
  return {
    a,
    duration,
    t,
    raw,
    r: curve(a, raw),
    active: !past && !future,
    future,
    past,
  };
}
export function frameData(cues: Cue[], index: number, ms: number) {
  return cues.map((c) => moment(c, index, ms));
}
function progress(m: MotionFrame, i: number, n: number) {
  return curve(m.a, staggered(m.raw, m.duration, i, n, m.a.staggerMs), true);
}
function patch(s: State, id: string, data: Obj) {
  const o = s.elements[id];
  if (o) s.elements[id] = { ...o, ...data };
}
function styleTween(s: Obj, e: Obj, r: number) {
  const out = { ...s };
  for (const k of ["bg", "fill", "color", "border", "stroke"]) {
    if (s[k] && e[k]) out[k] = colorMix(s[k], e[k], clamp(r));
  }
  for (const k of [
    "strokeWidth",
    "fontSize",
    "radius",
    "borderWidth",
    "letterSpacing",
  ]) {
    if (e[k] != null && s[k] != null) out[k] = mix(s[k], e[k], r);
  }
  return out;
}
function moveFromTo(src: Obj, dest: Obj, q: number) {
  const out: Obj = {};
  for (const k of [
    "x",
    "y",
    "z",
    "w",
    "h",
    "scale",
    "rotateX",
    "rotateY",
    "rotateZ",
    "pivotX",
    "pivotY",
  ]) {
    if (!Number.isFinite(src[k]) && !Number.isFinite(dest[k])) continue;
    const def = (o: Obj) =>
      k === "scale"
        ? 1
        : k === "pivotX"
          ? (o.w ?? 0) / 2
          : k === "pivotY"
            ? (o.h ?? 0) / 2
            : 0;
    const from = src[k] ?? (k === "w" || k === "h" ? dest[k] : def(src));
    const into = dest[k] ?? (dest.id ? def(dest) : from);
    out[k] = mix(from, into, q);
  }
  if (dest.style) out.style = styleTween(src.style ?? {}, dest.style, q);
  if (src["x-crop"] || dest["x-crop"]) {
    const crop: Obj = {};
    for (const k of ["x", "y", "width", "height"]) {
      const fallback = k === "width" || k === "height" ? 1 : 0;
      crop[k] = mix(
        src["x-crop"]?.[k] ?? fallback,
        dest["x-crop"]?.[k] ?? fallback,
        clamp(q),
      );
    }
    out["x-crop"] = crop;
  }
  return out;
}
function morph(
  s: State,
  m: MotionFrame,
  add: (id: string, fx: MotionFrame) => void,
  seen: Set<string>,
) {
  const { a, future } = m,
    to = list(a.to),
    from = a.targets;
  for (const id of from) seen.add(id);
  if (!to.length) {
    if (future) return;
    for (const id of from) {
      const o = s.elements[id];
      if (!o) continue;
      if (a.rect) patch(s, id, moveFromTo(o, a.rect, clamp(m.r)));
      if (a.controlPoints?.length) add(id, m);
    }
    return;
  }
  // Only the first use can introduce a hidden destination. A later
  // reverse mapping must leave the original source visible before the cue.
  if (future) {
    for (const id of to) {
      if (!seen.has(id)) patch(s, id, { visible: false });
      seen.add(id);
    }
    return;
  }
  for (const id of to) seen.add(id);
  if (m.raw === 0) {
    for (const id of to) patch(s, id, { visible: false });
    return;
  }
  const sources = from.map((id) => s.elements[id]),
    dest = to.map((id) => s.elements[id]);
  const N = Math.max(from.length, to.length);
  for (let i = 0; i < N; i++) {
    const si = i % from.length,
      ti = i % to.length,
      old = sources[si],
      next = dest[ti];
    if (!old || !next) continue;
    const r = progress(m, i, N);
    const copy = a.kind === "copyTransform",
      split = to.length > from.length;
    // Draw a separate instance only when the action asks for an independent
    // branch or copy. Object identity switches at the exact endpoint.
    if (copy || split) {
      if (!copy) patch(s, old.id, { visible: false });
      patch(s, next.id, {
        ...moveFromTo(next, old, 1 - r),
        visible: true,
        opacity: mix(old.opacity ?? 1, next.opacity ?? 1, r),
      });
      continue;
    }
    const target = next.id;
    if (!r) {
      patch(s, target, { visible: false });
      continue;
    }
    if (r >= 1) {
      patch(s, old.id, { visible: false });
      patch(s, target, { visible: true });
      continue;
    }
    const line = moveFromTo(old, next, r);
    const content =
      old["x-kind"] !== next["x-kind"] ||
      old.content !== next.content ||
      old.text !== next.text ||
      old["x-assetId"] !== next["x-assetId"];
    const vector = old["x-kind"] === "svg" && next["x-kind"] === "svg";
    const text =
      content &&
      !old["x-kind"] &&
      !next["x-kind"] &&
      ["word", "glyph", "paragraph", "group"].includes(a.match);
    if (content && !vector && !text) {
      patch(s, old.id, { ...line, opacity: (old.opacity ?? 1) * (1 - r) });
      patch(s, target, {
        ...moveFromTo(next, old, 1 - r),
        visible: true,
        opacity: (next.opacity ?? 1) * r,
      });
    } else {
      patch(s, old.id, {
        ...line,
        opacity: mix(old.opacity ?? 1, next.opacity ?? 1, r),
      });
      patch(s, target, { visible: false });
      if (vector || text)
        add(old.id, { ...m, r, a: { ...a, destination: next } });
    }
  }
}
function cameraFor(
  s: State,
  w: number,
  h: number,
  frames: MotionFrame[],
  base: Obj,
) {
  let camera = { ...base };
  const stack: Obj[] = [];
  for (const m of frames) {
    if (m.future) continue;
    const { a } = m,
      k = a.kind;
    const r = curve(a, m.raw, true);
    if (k === "keyframes") {
      applyKeys(a, r, camera);
      continue;
    }
    const src = { ...camera };
    let dest = { ...camera };
    if (k === "camera.restore") dest = stack.pop() ?? base;
    else {
      stack.push(src);
      if (k === "camera.front")
        Object.assign(dest, { tiltX: 0, tiltY: 0, roll: 0 });
      if (k === "camera.orbit")
        Object.assign(dest, { tiltY: a.angle ?? -26, tiltX: a.tilt ?? 16 });
      const ids = a.targets.filter((id) => s.elements[id] !== undefined);
      if (ids.length) {
        const pad = a.padding ?? 56;
        const fit = fitCamera({ ...s, camera: dest }, w, h, {
          ids,
          action: k === "camera.orbit" ? "orbit" : "focus",
          angleX: dest.tiltX,
          angleY: dest.tiltY,
          padding: pad,
        });
        if (k === "camera.track") fit.zoom = dest.zoom;
        Object.assign(dest, fit);
      }
      if (a.rect) {
        const { x, y, w: b = 0, h: d = 0 } = a.rect,
          pad = a.padding ?? 48;
        dest.x = x + b / 2;
        dest.y = y + d / 2;
        if (b && d)
          dest.zoom = clamp(
            Math.min((w - 2 * pad) / b, (h - 2 * pad) / d),
            0.001,
            128,
          );
      }
      Object.assign(dest, a.camera);
    }
    for (const key of [
      "x",
      "y",
      "zoom",
      "tiltX",
      "tiltY",
      "roll",
      "perspective",
    ])
      camera[key] = mix(src[key], dest[key] ?? src[key], r);
    if (a.path?.length) Object.assign(camera, pathAt(a.path, r, a.curve));
    if (a.lookPath?.length) {
      const focus = pathAt(a.lookPath, r, a.curve);
      const dz = Math.max(1, camera.perspective - (focus.z ?? 0));
      camera.tiltY = clamp(
        (Math.atan2(camera.x - focus.x, dz) * 180) / Math.PI,
        -85,
        85,
      );
      camera.tiltX = clamp(
        (Math.atan2(focus.y - camera.y, dz) * 180) / Math.PI,
        -85,
        85,
      );
    }
    camera.zoom = clamp(camera.zoom, 0.001, 128);
    camera.perspective = Math.max(100, camera.perspective);
  }
  return camera;
}
export function applyMotion(
  frame: Frame,
  cues: Cue[],
  index: number,
  ms: number,
  w: number,
  h: number,
  delayed?: (target: string, time: number) => ElementData | undefined,
  followOnly?: string,
) {
  if (!cues.length) return frame;
  const s = fork(frame.state);
  const out: Frame = { ...frame, state: s, fx: new Map(frame.fx) };
  const motion = (out.motion = new Map<string, MotionFrame[]>());
  const add = (id: string, f: MotionFrame) => {
    const list = motion.get(id);
    if (list) list.push(f);
    else motion.set(id, [f]);
  };
  const cameras: MotionFrame[] = [],
    followers = new Map<string, MotionFrame>();
  const visibility = new Set<string>(),
    parts = new Set<string>();
  const times = frameData(cues, index, ms);
  for (const [j, m] of times.entries()) {
    const a = m.a,
      k = a.kind;
    if (k === "layout") {
      if (!m.future || !out.layout) {
        const prev = out.layout?.a;
        out.layout = {
          ...m,
          a: {
            ...a,
            fromLayout: a.fromLayout ?? prev?.layout,
            fromViewIds: a.fromViewIds ?? prev?.viewIds,
            fromRegion: a.fromRegion ?? prev?.region,
          },
        };
      }
      continue;
    }
    if (k === "camera.depth") {
      if (!m.future) {
        out.spatial = {
          ...out.spatial,
          depthOfField: true,
          focusZ: mix(a.fromValue ?? 0, a.value ?? 0, clamp(m.r)),
          focusIds: a.targets,
        };
      }
      continue;
    }
    if (
      k.startsWith("camera.") ||
      (k === "keyframes" && a.property?.startsWith("camera."))
    ) {
      cameras.push(m);
      continue;
    }
    if (transforms.has(k)) {
      morph(s, m, add, visibility);
      continue;
    }
    if (
      transient.has(k) &&
      (m.future || (m.past && !(a.hold && index === cues[j].index)))
    )
      continue;
    for (const [i, id] of a.targets.entries()) {
      const o = s.elements[id];
      if (!o) continue;
      const n = a.targets.length;
      const r = progress(m, i, n);
      const fx = { ...out.fx.get(id) };
      if (k === "shapePath") {
        if (m.future) continue;
        const geometry = shapeAt(a.shapeKeys, a.reverse ? 1 - r : r, o.w, o.h);
        geometry.motionId = a.id;
        geometry.fraction = a.reverse ? 1 - r : r;
        if (geometry.empty) {
          patch(s, id, { visible: false });
          continue;
        }
        patch(s, id, { "x-appearance": { ...o["x-appearance"], geometry } });
        continue;
      }
      if (k === "keyframes") {
        if (m.future) continue;
        const next = { ...o };
        applyKeys(a, r, next, fx);
        s.elements[id] = next;
        if (a.property === "visible") visibility.add(id);
        if (fx.labelOffset || fx.controlOffset) out.fx.set(id, fx);
        continue;
      }
      if (enter.has(k) || k === "collapse" || k === "fadeOut") {
        const entering = enter.has(k);
        if (m.future && (visibility.has(id) || !entering)) continue;
        visibility.add(id);
        const q = entering ? (presentAtEntry(a, id) ? 1 : r) : 1 - r;
        patch(s, id, { visible: q > 0 });
        if (q > 0 && q < 1) {
          if (k === "wipe" || k === "reveal") add(id, { ...m, r });
          else fx.alpha = q;
          if (k === "float") {
            const dir = a.direction ?? "up",
              d = (a.amount ?? h * 0.02) * (1 - q);
            fx.dx = dir === "left" ? d : dir === "right" ? -d : 0;
            fx.dy = dir === "up" ? d : dir === "down" ? -d : 0;
          }
          if (k === "collapse") fx.scale = Math.max(0.001, q);
          out.fx.set(id, fx);
        }
        continue;
      }
      if (k === "unfold" || k === "reflow") {
        if (m.future) continue;
        const axis = a.axis ?? (k === "unfold" ? "z" : "x"),
          gap = a.spacing ?? 84;
        const start = o[axis] ?? 0;
        const dest =
          k === "unfold"
            ? start + (i - (n - 1) * 0.5) * gap
            : (a.origin?.[axis] ?? s.elements[a.targets[0]]?.[axis] ?? 0) +
              i * gap;
        patch(s, id, { [axis]: mix(start, dest, r) });
      } else if (k === "path") {
        if (m.future) continue;
        const p = positionAt(a, r);
        if (!p) continue;
        patch(s, id, {
          x: a.relativePath ? (o.x ?? 0) + p.x : p.x,
          y: a.relativePath ? (o.y ?? 0) + p.y : p.y,
          z: a.relativePath && p.z != null ? (o.z ?? 0) + p.z : (p.z ?? o.z),
          ...(p.w != null ? { w: Math.max(0.001, p.w) } : {}),
          ...(p.h != null ? { h: Math.max(0.001, p.h) } : {}),
        });
      } else if (k === "follow") {
        if (!m.future) followers.set(id, m);
      } else if (k === "pulse") {
        fx.scale =
          (fx.scale ?? 1) *
          (1 +
            (a.intensity ?? 0.075) * (a.hold ? r : Math.sin(m.raw * Math.PI)));
        out.fx.set(id, fx);
      } else if (k === "color") {
        const color = a.color ?? "#1ba890";
        const key = o.type === "shape" ? "bg" : "color";
        patch(s, id, {
          style: {
            ...o.style,
            [key]: colorMix(
              o.style?.[key] ?? (key === "bg" ? "#e6edff" : "#17223b"),
              color,
              a.hold ? r : Math.sin(m.raw * Math.PI),
            ),
          },
        });
      } else {
        if (m.future && !series.has(k)) continue;
        const part =
          id +
          "|" +
          k +
          "|" +
          (a.partKey ?? a.rowId ?? a.columnId ?? a.index ?? "");
        if (m.future && parts.has(part)) continue;
        parts.add(part);
        if (presentAtEntry(a, id)) continue;
        if (k === "trace" && o.type === "edge") {
          fx.draw = a.reverse ? 1 - r : r;
          out.fx.set(id, fx);
        }
        add(id, { ...m, r });
      }
    }
  }
  const resolved = new Set<string>();
  const follow = (id: string) => {
    const m = followers.get(id);
    if (!m || resolved.has(id)) return;
    resolved.add(id);
    const a = m.a,
      target = a.followId ?? list(a.to)[0];
    // Delay samples the author's pose directly. Let the follower catch up
    // before the end, so the last frame is independent of refresh rate.
    const lag = m.active ? Math.min(a.lagMs ?? 0, m.t, m.duration - m.t) : 0;
    if (!lag || !delayed) follow(target);
    const dest =
        (lag && delayed ? delayed(target, ms - lag) : undefined) ??
        s.elements[target],
      o = s.elements[id];
    if (dest && o) {
      const r = curve(a, m.raw, true);
      patch(s, id, {
        x: mix(o.x, dest.x + (a.origin?.x ?? 0), r),
        y: mix(o.y, dest.y + (a.origin?.y ?? 0), r),
        z: mix(o.z ?? 0, (dest.z ?? 0) + (a.origin?.z ?? 0), r),
      });
    }
  };
  if (followOnly) {
    follow(followOnly);
    return out;
  }
  followers.forEach((_, id) => follow(id));
  if (cameras.length) s.camera = cameraFor(s, w, h, cameras, s.camera);
  return out;
}
