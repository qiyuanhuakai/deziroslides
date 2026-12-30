import { constrain } from "./constraints";
import { applyMotion } from "./motion/evaluate";
import type { Cue, MotionAction, MotionFrame } from "../../engine/motion/types";
import { colorMix } from "./motion/math";
import { eases } from "animejs";
import type { Stop } from "../../engine/protocol";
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
export type Transition = {
  matches?: { from: string; to: string; disabled?: boolean }[];
  type: string;
  direction?: string;
  base: State;
};
export type Timeline = {
  span?: Timeline[];
  holdMs?: number;
  window?: { ahead: number; offset: number; total: number };
  motion?: import("../../engine/motion/types").MotionTrack[];
  enter?: boolean;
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
  labelOffset?: { x: number; y: number };
  controlOffset?: { x: number; y: number };
  draw?: number;
  spawn?: Track;
  progress?: number;
};
export type Mix = {
  misses?: [string, string][];
  mode?: string;
  width?: number;
  height?: number;
  from: State;
  to: State;
  sourceFrame?: Frame;
  targetFrame?: Frame;
  prev: Map<string, string>;
  pairs: Map<string, string>;
  ratio: number;
  dx: number;
  dy: number;
};
export type Frame = {
  constrained?: boolean;
  motion?: Map<string, MotionFrame[]>;
  layout?: MotionFrame;
  timeMs?: number;
  clock?: Record<string, number>;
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
      if (
        typeof v === "string" &&
        typeof w === "string" &&
        v.startsWith("#") &&
        w.startsWith("#")
      )
        result[k] = colorMix(v, w, r);
      else if (c && d)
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
export function crossPage(
  deck: Deck,
  i: number,
  transition: Transition,
  ms: number,
  project?: (frame: Frame, index: number) => Frame,
): Frame {
  const endpoints = deck.boundary(i, transition);
  const { pairKeys, misses } = endpoints;
  const sourceFrame = project
    ? project(endpoints.sourceFrame, i - 1)
    : endpoints.sourceFrame;
  const targetFrame = project
    ? project(endpoints.targetFrame, i)
    : endpoints.targetFrame;
  const a = sourceFrame.state,
    b = targetFrame.state,
    stops = deck.plan.stops;
  if (ms <= 0)
    return {
      ...sourceFrame,
      background: stops?.[i - 1].background ?? "#ffffff",
    };
  const ratio = eases.inOutQuad(ms / deck.plan.steps[i - 1].durationMs);
  const state = fork(b);
  state.order = [];
  const prev = new Map<string, string>(),
    pairs = new Map<string, string>(),
    map = new Map<string, string>();
  if (transition.type === "morph") {
    for (const [to, id] of pairKeys) {
      const el = a.elements[id],
        dest = b.elements[to];
      pairs.set(to, id);
      map.set(id, to);
      state.elements[to] = {
        ...dest,
        ...interpolate(el, dest, ratio),
        ...(el["x-crop"] || dest["x-crop"]
          ? {
              "x-crop": interpolate(
                { x: 0, y: 0, width: 1, height: 1, ...el["x-crop"] },
                { x: 0, y: 0, width: 1, height: 1, ...dest["x-crop"] },
                ratio,
              ),
            }
          : {}),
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
    if (o["x-anchor"]?.targetId)
      o["x-anchor"] = {
        ...o["x-anchor"],
        targetId: map.get(o["x-anchor"].targetId),
      };
    state.order.push(key);
    state.elements[key] = o;
  }
  state.order.push(...b.order);
  const slide = ["slide", "cover"].includes(transition.type),
    dir = transition.direction ?? "left";
  const dx = slide
    ? deck.width * (dir === "left" ? -1 : dir === "right" ? 1 : 0)
    : 0;
  const dy = slide
    ? deck.height * (dir === "up" ? -1 : dir === "down" ? 1 : 0)
    : 0;
  const frame = emptyFrame(state);
  const motion = new Map(targetFrame.motion ?? []);
  for (const [id, items] of sourceFrame.motion ?? []) {
    const next = map.get(id);
    if (next && !pairs.has(next)) motion.set(next, items);
  }
  for (const [to, id] of pairs) {
    const el = a.elements[id],
      dest = b.elements[to];
    const text =
      el.type === "text" &&
      !el["x-kind"] &&
      (el.content !== dest.content || el.text !== dest.text);
    const svg = el["x-kind"] === "svg" && el["x-assetId"] !== dest["x-assetId"];
    if (svg || text) {
      const shared = state.elements[to];
      state.elements[to] = {
        ...shared,
        "x-assetId": el["x-assetId"],
        content: el.content,
        text: el.text,
      };
      motion.set(to, [
        ...(motion.get(to) ?? []),
        {
          a: {
            version: 1,
            id: "match-" + to,
            kind: "match",
            match: svg ? "path" : "word",
            targets: [to],
            destination: dest,
          },
          duration: deck.plan.steps[i - 1].durationMs,
          active: true,
          raw: ratio,
          r: ratio,
          t: ms,
          past: false,
          future: false,
        },
      ]);
    }
  }
  frame.motion = motion;
  for (const id of state.order)
    if (state.elements[id].type === "edge")
      frame.fx.set(id, { alpha: slide ? 1 : prev.has(id) ? 1 - ratio : ratio });
  const from = stops?.[i - 1]?.background || "#ffffff",
    to = stops?.[i]?.background || "#ffffff";
  frame.background =
    interpolate({ fill: from }, { fill: to }, ratio, true).fill ??
    (ratio < 0.5 ? from : to);
  frame.mix = {
    misses,
    from: a,
    to: b,
    sourceFrame,
    targetFrame,
    prev,
    pairs,
    ratio,
    dx,
    dy,
    mode: transition.type,
    width: deck.width,
    height: deck.height,
  };
  return frame;
}
// Lower the Go compiler's absolute tracks into independent, seekable JS
// timelines. The same evaluator runs in the editor and the offline file.
export class Deck {
  private expanded?: Deck;
  private draftIndex?: number;
  private ends: number[] = [0];
  readonly states: Snapshot[] = [];
  readonly tracks: Track[][] = [[]];
  readonly cues: Cue[][] = [];
  readonly elapsed: number[] = [];
  readonly width: number;
  readonly height: number;
  private endpoints = new Map<
    number,
    {
      sourceFrame: Frame;
      targetFrame: Frame;
      pairKeys: Map<string, string>;
      misses: [string, string][];
    }
  >();
  boundary(i: number, transition: Transition) {
    const cached = this.endpoints.get(i);
    if (cached) return cached;
    const sourceFrame = this.sample(i - 1, Infinity);
    const targetFrame = this.pose(i, 0, emptyFrame(transition.base));
    targetFrame.clock = {
      sceneMs: 0,
      stepMs: 0,
      localMs: 0,
      progress: 0,
      stepProgress: 0,
    };
    const a = sourceFrame.state,
      b = targetFrame.state;
    const pairKeys = new Map<string, string>();
    const misses: [string, string][] = [];
    if (transition.type === "morph") {
      const manual = new Map(
        transition.matches?.map((m) => [m.from, m.disabled ? "" : m.to]),
      );
      const stable = (state: State) => {
        const map = new Map<string, string>();
        for (const id of state.order) {
          const key = state.elements[id]["x-continuityId"];
          if (key) map.set(key, map.has(key) ? "" : id);
        }
        return map;
      };
      const src = stable(a),
        dest = stable(b),
        reserved = new Set(manual.values());
      for (const id of a.order) {
        const el = a.elements[id],
          key = el["x-continuityId"];
        const to =
          manual.get(id) ?? (src.get(key) === id ? dest.get(key) : undefined);
        if (
          !to ||
          !Object.hasOwn(b.elements, to) ||
          pairKeys.has(to) ||
          (reserved.has(to) && !manual.has(id))
        )
          continue;
        // Track actual discarded pairs, using the same decisions as playback.
        // Explicitly disabled matches and unrelated objects are intentional.
        if (el.type === "edge" && !manual.has(id)) continue;
        misses.push([id, to]);
        const target = b.elements[to],
          kind = el["x-kind"];
        if (
          el.type === "edge" ||
          target.type !== el.type ||
          el.shape !== target.shape ||
          target["x-kind"] !== kind
        )
          continue;
        if (kind !== "svg" && target["x-assetId"] !== el["x-assetId"]) continue;
        if (
          ["x-cells", "x-dataset", "backContent"].some(
            (k) =>
              target[k] !== el[k] &&
              JSON.stringify(el[k]) !== JSON.stringify(target[k]),
          )
        )
          continue;
        if (
          kind &&
          kind !== "svg" &&
          kind !== "image" &&
          target["x-source"] !== el["x-source"]
        )
          continue;
        if (
          el.type !== "text" &&
          (el.text !== target.text || el.content !== target.content)
        )
          continue;
        misses.pop();
        pairKeys.set(to, id);
      }
    }
    const out = { sourceFrame, targetFrame, pairKeys, misses };
    this.endpoints.set(i, out);
    return out;
  }
  constructor(readonly plan: Plan) {
    const { width, height } = size(plan);
    this.width = width;
    this.height = height;
    if (plan.steps.some((s) => s.span?.length)) {
      const steps: Timeline[] = [];
      const stops = plan.stops?.slice(0, 1);
      for (const [idx, st] of plan.steps.entries()) {
        const span = st.span?.length ? st.span : [st];
        for (const [j, item] of span.entries()) {
          steps.push(item);
          const stop = plan.stops?.[idx + 1];
          if (stop)
            stops?.push({
              ...stop,
              stepIndex: stop.stepIndex - span.length + j + 1,
            });
        }
        this.ends.push(steps.length);
      }
      const full = (this.expanded = new Deck({ ...plan, steps, stops }));
      for (const [i, n] of this.ends.entries()) {
        this.states.push(full.states[n]);
        this.cues.push(full.cues[n]);
        this.elapsed.push(full.elapsed[n]);
        if (i) this.tracks.push(full.tracks[n]);
      }
      return;
    }
    let cues: Cue[] = [];
    this.cues.push(cues);
    this.elapsed.push(0);
    let elapsed = 0;
    plan.steps.forEach((st, j) => {
      if (st.transition) {
        cues = [];
        elapsed = 0;
      }
      this.cues.push(cues);
      this.elapsed.push(elapsed);
      if (!st.transition) elapsed += st.durationMs;
      for (const t of st.motion ?? []) cues.push({ ...t, index: j + 1 });
    });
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
  pose(i: number, ms: number, base: Frame) {
    // A lagged dependency can be visited by more than one follower.
    // Rebuild only its ancestry, with a per-sample cache and a depth bound.
    let delayed: Map<string, ElementData | undefined> | undefined,
      depth = 0;
    const previous = (id: string, t: number): ElementData | undefined => {
      if (depth >= 64) return;
      const key = t + "/" + id;
      delayed ??= new Map();
      if (delayed.has(key)) return delayed.get(key);
      depth++;
      const previousFrame = applyMotion(
        this.raw(i, t),
        this.cues[i],
        i,
        t,
        this.width,
        this.height,
        previous,
        id,
      );
      depth--;
      const value = previousFrame.state.elements[id];
      delayed.set(key, value);
      return value;
    };
    const frame = applyMotion(
      base,
      this.cues[i],
      i,
      ms,
      this.width,
      this.height,
      previous,
    );
    frame.timeMs =
      this.elapsed[i] -
      (this.plan.steps[i - 1]?.window?.offset ?? 0) +
      (this.plan.steps[i - 1]?.transition
        ? 0
        : Math.min(
            ms,
            this.plan.steps[i - 1]?.window?.total ??
              this.plan.steps[i - 1]?.durationMs ??
              0,
          ));
    return constrain(
      frame,
      this.plan.stops?.[i]?.stepIndex ?? i,
      this.width,
      this.height,
    );
  }
  // Local editor overlays inherit the compiled scene. Clone only arrays for
  // the addressed step. No authoring switch may affect a later sample.
  draft(
    i: number,
    ms: number,
    changes: {
      id: string;
      op?: boolean;
      skip?: boolean;
      start?: number;
      end?: number;
      spec?: MotionAction;
    }[],
  ): Frame {
    if (!i || !changes?.length) return this.sample(i, ms);
    const target = i + (this.plan.steps[i - 1].window?.ahead ?? 0);
    const edits = new Map(changes.map((x) => [(x.op ? "o" : "m") + x.id, x]));
    const alt: Deck = Object.create(this);
    alt.draftIndex = target;
    function adjust<T extends { start: number; end: number }>(
      t: T,
      id: string,
    ): T[] {
      const edit = edits.get(id);
      if (!edit) return [t];
      if (edit.skip) return [];
      return [
        {
          ...t,
          start: edit.start ?? t.start,
          end: edit.end ?? t.end,
          ...(edit.spec
            ? { spec: { ...(t as unknown as Cue).spec, ...edit.spec } }
            : {}),
        },
      ];
    }
    const byTime = (a: { start: number }, b: { start: number }) =>
      a.start - b.start;
    const cues = this.cues[target]
      .flatMap((t) => (t.index === target ? adjust(t, "m" + t.spec.id) : [t]))
      .sort((a, b) => a.index - b.index || byTime(a, b));
    const tracks = this.tracks[target]
      .flatMap((t) => adjust(t, "o" + t.opId))
      .sort(byTime);
    // Inherit the other rows without allocating a second plan or evaluator.
    Object.assign(alt, {
      cues: Object.assign(Object.create(this.cues), { [target]: cues }),
      tracks: Object.assign(Object.create(this.tracks), { [target]: tracks }),
    });
    return alt.sample(i, ms);
  }
  sample(i: number, ms: number, before?: Track): Frame {
    if (this.expanded) {
      let k = i ? this.ends[i - 1] + 1 : 0;
      const end = this.ends[i];
      while (k < end && ms >= this.expanded.plan.steps[k - 1].durationMs) {
        ms -= this.expanded.plan.steps[k - 1].durationMs;
        k++;
      }
      return this.expanded.sample(k, ms, before);
    }
    const interval = this.plan.steps[i - 1],
      w = interval?.window;
    if (interval?.holdMs && !before)
      ms = Math.min(ms, interval.durationMs - interval.holdMs);
    if (w && !before) {
      ms = w.offset + Math.min(ms, interval.durationMs);
      i += w.ahead;
    }
    const base = this.raw(i, ms, before);
    if (
      i > 0 &&
      this.plan.steps[i - 1].transition &&
      ms < this.plan.steps[i - 1].durationMs
    )
      return base;
    const frame = this.pose(i, ms, base);
    // Offsets are measured on the unsplit action. A new stop changes only
    // step time. Seeking to either side of it gives the same motion progress.
    // Page arrival is the next scene's initial frame, not its first
    // completed teaching step. A transition must not advance a graph clock.
    const length = interval?.transition ? 0 : (interval?.durationMs ?? 0),
      total = w?.total ?? length;
    const localMs = Math.max(0, Math.min(total, ms)),
      stepMs = Math.max(0, Math.min(length, localMs - (w?.offset ?? 0)));
    frame.clock = {
      sceneMs: frame.timeMs ?? 0,
      stepMs,
      localMs,
      progress: total ? localMs / total : 0,
      stepProgress: length ? stepMs / length : 0,
    };
    return frame;
  }
  private raw(i: number, ms: number, before?: Track): Frame {
    if (
      !i ||
      (!before &&
        i !== this.draftIndex &&
        ms >=
          (this.plan.steps[i - 1].window?.total ??
            this.plan.steps[i - 1].durationMs))
    )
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
