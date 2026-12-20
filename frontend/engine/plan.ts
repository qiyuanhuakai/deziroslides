import { eases } from "animejs";
import type { Stop } from "../generated";
export type Obj = Record<string, any>;
export type ElementData = Obj & {
  id: string;
  type: "text" | "shape" | "edge" | "group";
};
export type State = {
  camera: Obj;
  elements: Record<string, ElementData>;
  order: string[];
};
export type Track = {
  id: string;
  action: string;
  temp?: boolean;
  opId?: string;
  start: number;
  end: number;
  patch?: Obj;
  anim?: Obj;
};
export type Transition = { type: string; direction?: string; base: State };
export type Timeline = {
  durationMs: number;
  tracks: Track[];
  transition?: Transition;
};
export type Plan = {
  base: State;
  document: {
    meta: Obj;
    steps: {
      id: string;
      title?: string;
      note?: string;
      advanceMs?: number;
      ops: Obj[];
    }[];
  };
  steps: Timeline[];
  stops?: Stop[];
};
export type Snapshot = { S: State; P: State };
export type Effects = {
  scale?: number;
  alpha?: number;
  dx?: number;
  dy?: number;
  draw?: number;
  spawn?: Track;
  progress?: number;
};
export type Mix = {
  from: State;
  to: State;
  prev: Map<string, string>;
  pairs: Map<string, string>;
  ratio: number;
  dx: number;
  dy: number;
};
export type Frame = {
  state: State;
  fx: Map<string, Effects>;
  mix?: Mix;
  background?: string;
  spatial?: Obj;
  layers?: Record<string, boolean>;
  continuous?: boolean;
  quality?: number;
  parallax?: [number, number];
  viewportScale?: number;
};
export const emptyFrame = (state: State): Frame => ({ state, fx: new Map() });
export const size = (p: Plan) =>
  p.document.meta.viewport ?? { width: 1280, height: 720 };
export function fork(s: State): State {
  return {
    elements: Object.assign(Object.create(null), s.elements),
    camera: { ...s.camera },
    order: [...s.order],
  };
}
function write(s: State, t: Track, data: Obj, reset?: State) {
  const o = t.id ? s.elements[t.id] : s.camera;
  const out = { ...o, ...data };
  if (data.style) {
    const st = { ...o.style, ...data.style };
    for (const k in data.style) if (data.style[k] === null) delete st[k];
    out.style = st;
    if (o["x-role"] && o["x-styleSources"]) {
      const origins = { ...o["x-styleSources"] };
      for (const key of Object.keys(data.style)) {
        const owner = reset
          ? reset.elements[t.id]?.["x-styleSources"]?.[key]
          : "step";
        if (owner) origins[key] = owner;
        else delete origins[key];
      }
      out["x-styleSources"] = origins;
    }
    if (reset && !reset.elements[t.id]?.style && !Object.keys(st).length)
      delete out.style;
  }
  if (reset) for (const k in data) if (data[k] === null) delete out[k];
  if (t.id) s.elements[t.id] = out as ElementData;
  else s.camera = out;
}
function commit(s: State, t: Track, reset: State) {
  switch (t.action) {
    case "create":
      s.elements[t.id] = t.patch as ElementData;
      s.order.push(t.id);
      return;
    case "delete":
      delete s.elements[t.id];
      s.order.splice(s.order.indexOf(t.id), 1);
      return;
    default:
      write(s, t, t.patch!, t.action === "restore" ? reset : undefined);
  }
}
const defaults: Obj = {
  z: 0,
  rotateX: 0,
  rotateY: 0,
  rotateZ: 0,
  pivotX: 0,
  pivotY: 0,
  opacity: 1,
  scale: 1,
  visible: true,
};
function rgb(x: unknown) {
  if (typeof x !== "string" || !/^#([0-9a-f]{3}|[0-9a-f]{6})$/i.test(x)) return;
  const hex =
    x.length === 4
      ? x
          .slice(1)
          .split("")
          .map((y) => y + y)
          .join("")
      : x.slice(1);
  return [0, 2, 4].map((i) => parseInt(hex.slice(i, i + 2), 16));
}
function interpolate(a: Obj, b: Obj, r: number, style = false): Obj {
  const result: Obj = {};
  for (const k of Object.keys(b)) {
    const v = a[k] ?? (style ? undefined : defaults[k]),
      w = b[k] ?? (style ? undefined : defaults[k]);
    if (k === "style" && !style) {
      result.style = interpolate(a.style || {}, b.style, r, true);
      continue;
    }
    if (typeof v === "number" && typeof w === "number")
      result[k] = v + (w - v) * r;
    else if (style) {
      const c = rgb(v),
        d = rgb(w);
      if (c && d)
        result[k] =
          "rgb(" +
          c.map((x, i) => Math.round(x + r * (d[i] - x))).join(",") +
          ")";
    }
  }
  return result;
}
const easing = new Map<string, (r: number) => number>();
function ease(t: Track, r: number) {
  const key =
    t.anim?.ease ?? (t.action === "camera" ? "outCubic" : "inOutQuad");
  let fn = easing.get(key);
  if (!fn) {
    const [name, param] = key.split("("),
      f = (eases as Obj)[name];
    fn = name.endsWith("Back") ? f(param ? parseFloat(param) : 1.70158) : f;
    easing.set(key, fn!);
  }
  return fn!(Math.max(0, Math.min(r, 1)));
}
function animate(frame: Frame, t: Track, ms: number) {
  const { state: s, fx } = frame,
    raw = (ms - t.start) / (t.end - t.start),
    r = ease(t, raw),
    o = t.id ? s.elements[t.id] : s.camera;
  const v = fx.get(t.id) ?? {};
  const entering = t.action === "create" || t.action === "show";
  if (
    t.action === "restore" ||
    t.action === "update" ||
    t.action === "camera"
  ) {
    write(s, t, interpolate(o, t.patch!, r));
    if (t.action === "restore" && "visible" in t.patch!) {
      const visible = t.patch!.visible ?? true;
      write(s, t, { visible: true });
      v.alpha = visible ? r : 1 - r;
    }
  }
  const q = entering ? r : 1 - r;
  switch (t.anim?.type) {
    case "fade":
      v.alpha = q;
      break;
    case "scale":
      v.scale = q;
      break;
    case "draw":
      v.draw = q;
      break;
    case "slide": {
      const dir = t.anim?.direction ?? "left",
        d = 32 * (1 - q);
      v.dx = dir === "left" ? -d : dir === "right" ? d : 0;
      v.dy = dir === "up" ? -d : dir === "down" ? d : 0;
      break;
    }
    case "highlight":
      v.scale = 1 + 0.08 * Math.sin(Math.PI * raw);
      break;
    case "spawnFrom":
      v.spawn = t;
      v.progress = r;
      break;
  }
  fx.set(t.id, v);
}
// ID scope ends at a scene boundary. Give outgoing nodes temporary unique
// keys, even if a slide has been duplicated with identical local IDs.
function crossPage(
  deck: Deck,
  i: number,
  transition: Transition,
  ms: number,
): Frame {
  const a = deck.states[i - 1].S,
    b = transition.base,
    stops = deck.plan.stops;
  if (ms <= 0)
    return {
      ...emptyFrame(a),
      background: stops?.[i - 1].background ?? "#ffffff",
    };
  const ratio = eases.inOutQuad(ms / deck.plan.steps[i - 1].durationMs);
  const state = fork(b);
  state.order = [];
  const prev = new Map<string, string>(),
    pairs = new Map<string, string>(),
    map = new Map<string, string>();
  if (transition.type === "morph") {
    const continuity = new Map<string, string>();
    for (const id of b.order) {
      const cid = b.elements[id]["x-continuityId"];
      if (cid) continuity.set(cid, id);
    }
    for (const id of a.order) {
      const el = a.elements[id],
        to = continuity.get(el["x-continuityId"]);
      if (!to) continue;
      const dest = b.elements[to];
      if (
        el.type === "edge" ||
        dest.type !== el.type ||
        dest.shape !== el.shape ||
        [
          "x-kind",
          "x-assetId",
          "x-cells",
          "x-dataset",
          "content",
          "text",
          "backContent",
        ].some((k) => el[k] !== dest[k])
      )
        continue;
      pairs.set(to, id);
      map.set(id, to);
      state.elements[to] = {
        ...dest,
        ...interpolate(el, dest, ratio),
        style: {
          ...dest.style,
          ...interpolate(el.style ?? {}, dest.style ?? {}, ratio, true),
        },
      };
    }
  }
  for (const id of a.order) {
    if (map.has(id)) continue;
    let tmp = "@" + id;
    while (Object.hasOwn(state.elements, tmp) || prev.has(tmp)) tmp = "@" + tmp;
    prev.set(tmp, id);
    map.set(id, tmp);
  }
  for (const [key, id] of prev) {
    const o: ElementData = { ...a.elements[id], id: key };
    for (const k of ["parentId", "from", "to"] as const)
      if (o[k]) o[k] = map.get(o[k]);
    state.order.push(key);
    state.elements[key] = o;
  }
  state.order.push(...b.order);
  const slide = transition.type === "slide",
    dir = transition.direction ?? "left";
  const dx = slide
    ? deck.width * (dir === "left" ? -1 : dir === "right" ? 1 : 0)
    : 0;
  const dy = slide
    ? deck.height * (dir === "up" ? -1 : dir === "down" ? 1 : 0)
    : 0;
  const frame = emptyFrame(state);
  for (const id of state.order)
    if (state.elements[id].type === "edge")
      frame.fx.set(id, { alpha: slide ? 1 : prev.has(id) ? 1 - ratio : ratio });
  const from = stops?.[i - 1]?.background || "#ffffff",
    to = stops?.[i]?.background || "#ffffff";
  frame.background =
    interpolate({ fill: from }, { fill: to }, ratio, true).fill ??
    (ratio < 0.5 ? from : to);
  frame.mix = { from: a, to: b, prev, pairs, ratio, dx, dy };
  return frame;
}
// Lower the Go compiler's absolute tracks into independent, seekable JS
// timelines. The same evaluator runs in the editor and the offline file.
export class Deck {
  readonly states: Snapshot[] = [];
  readonly tracks: Track[][] = [[]];
  readonly width: number;
  readonly height: number;
  constructor(readonly plan: Plan) {
    const { width, height } = size(plan);
    this.width = width;
    this.height = height;
    this.states.push({ P: plan.base, S: plan.base });
    for (const step of plan.steps) {
      if (step.transition) {
        const base = step.transition.base;
        this.states.push({ P: base, S: base });
        this.tracks.push([]);
        continue;
      }
      const prev = this.states.at(-1)!,
        P = fork(prev.P),
        S = fork(prev.S);
      const sorted = (step.tracks ?? [])
        .slice()
        .sort((a, b) => a.start - b.start);
      this.tracks.push(sorted);
      for (const t of sorted) {
        if (!t.temp && t.action !== "restore") commit(P, t, prev.P);
        commit(S, t, P);
      }
      this.states.push({ P, S });
    }
  }
  sample(i: number, ms: number, before?: Track): Frame {
    if (!i || (!before && ms >= this.plan.steps[i - 1].durationMs))
      return emptyFrame(this.states[i].S);
    const transition = this.plan.steps[i - 1].transition;
    if (transition) return crossPage(this, i, transition, ms);
    const prev = this.states[i - 1],
      state = fork(prev.S),
      frame = emptyFrame(state);
    for (const t of this.tracks[i]) {
      if (t === before || ms < t.start) break;
      if (ms >= t.end) {
        commit(state, t, this.states[i].P);
        continue;
      }
      if (
        t.action === "create" ||
        t.action === "show" ||
        t.action === "reparent"
      )
        commit(state, t, prev.P);
      animate(frame, t, ms);
    }
    return frame;
  }
}
