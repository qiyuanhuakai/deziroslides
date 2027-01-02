import type { Obj, Plan, State, Timeline, Frame } from "./plan";
import type { Exploration, Location } from "./plan";
import type { Box, Point } from "./plan";
import type { ShapeGeometry } from "./shapeGeometry";
import type { MotionFrame } from "./motion/types";
import { forget, invoke, mount } from "./wasm";
export { release } from "./wasm";

export type { Exploration };
export type Paint = {
  id: string;
  source: string;
  parents?: string[];
  alpha: number;
  box: Box;
  corners?: Point[];
  z: number;
  transform?: number[];
  back?: boolean;
  flipY?: boolean;
  depth?: number;
  blur?: number;
  outline?: ShapeGeometry;
  text?: string;
  detail?: string;
  wire?: {
    path: number[];
    route?: Point[];
    alpha: number;
    width: number;
    arrow: boolean;
    arrowStart?: number;
    draw: number;
  };
  spawn?: Obj;
  plot?: import("./motion/plot").DataPlot;
  chart?: string;
};
export type View = {
  id: string;
  sceneId: string;
  title: string;
  caption: string;
  description: string;
  accent: string;
  box: Box;
  clip: Box;
  pose: [number, number, number];
  head: number;
  fontSize: number;
  opacity: number;
  priority: number;
  summary: number;
  missing: boolean;
  narrow?: boolean;
  roles?: [string, string][];
  packet?: Packet;
};
type Reference = { scene?: string; steps: number[]; action: number };
type Moment = MotionFrame & { ref?: Reference };
export type Packet = {
  sheet?: import("./sheet").Sheet;
  sequence?: number;
  patch?: {
    slots: number[];
    sources?: number[];
    fields?: string[];
    values?: ArrayLike<number>;
    buffer?: { offset: number; count: number };
  };
  particles?: {
    offset: number;
    count: number;
    blur: number;
    data: Float32Array;
  };
  scene: string;
  step: number;
  time: number;
  state: State;
  background: string;
  camera?: boolean;
  nodes: Paint[];
  panes?: View[];
  layout?: Obj;
  mode?: string;
  composites?: Obj[];
  motion?: Record<string, Moment[]>;
  variables?: Obj;
  settings?: Obj;
  matches?: Obj[];
  misses?: [string, string][];
  issues?: string[];
  events?: Obj[];
  highlights?: Obj[];
  quality?: number;
};
export type BrowserFrame = Frame & {
  packet: Packet;
  paint: Map<string, Paint>;
};

export function sceneDef(p: Plan, id: string): Obj {
  const data = p.document.meta["x-scenes"];
  return data && Object.hasOwn(data, id) ? data[id] : {};
}
export function localTimeline(p: Plan, x?: Exploration) {
  const meta = p.document.meta;
  return (
    !!x &&
    ((x.stack.length > 0 && !x.stack.at(-1)?.route) ||
      (!!meta["x-previewTargets"] && x.local.sceneId !== meta["x-sceneId"]))
  );
}
export function localPlan(p: Plan, sid: string): Plan {
  const subs = p.document.meta["x-subplans"];
  return subs && Object.hasOwn(subs, sid) ? subs[sid] : p;
}
export const rows = (s: Obj): Obj[] => s.views ?? [];
export const stages = (s: Obj): Obj[] => s.stages ?? [];
export const duration = (p: Plan, i: number) => p.steps[i - 1]?.durationMs ?? 0;

export function initExplore(plan: Plan, index: number) {
  return invoke<Exploration>("init", mount(plan), { index });
}
export function atStageTime(
  plan: Plan,
  _info: Obj,
  input: Location,
  ms: number,
): Location {
  return invoke<Location>("stage", mount(plan), { input, ms });
}

let nextTrack = 0;
import type { JourneyUpdate as Update } from "./plan";
export class Journey {
  private track = ++nextTrack;
  constructor(
    readonly plan: Plan,
    readonly keep = false,
  ) {}
  run(previous: Obj, input: Obj): Update {
    const out = invoke<{ state: Update["data"]; exit: boolean }>(
      "journey",
      mount(this.plan),
      {
        previous,
        input,
        keep: this.keep,
        track: this.track,
      },
    );
    return { data: out.state, exit: out.exit };
  }
  destroy() {
    forget(this.plan, this.track);
  }
}

// The paint adapter always sees a complete immutable snapshot. A discarded
// response cannot be the base of a later delta, even when a single plan is
// shared by the current view, a speaker preview and the atlas.
function restore(packet: Packet, base?: Packet) {
  if (packet.patch) {
    const slots = packet.patch.slots;
    if (!base || slots.length !== packet.nodes.length)
      throw Error("INVALID_FRAME_BASE");
    packet.state.order = base.state.order;
    packet.state.elements = {
      ...base.state.elements,
      ...packet.state.elements,
    };
    const sources = packet.patch.sources;
    const nodes = sources
      ? sources.map((index) => base.nodes[index])
      : base.nodes.slice();
    for (let i = 0; i < slots.length; i++) {
      const at = slots[i];
      if (sources?.[at] !== -1 && nodes[at]?.id !== packet.nodes[i].id)
        throw Error("INVALID_FRAME_BASE");
      nodes[at] = packet.nodes[i];
    }
    if (sources && nodes.some((n) => !n)) throw Error("INVALID_FRAME_BASE");
    // Numeric records from internal/webplayer/delta.go refer to the same
    // acknowledged order. Never mutate objects retained by another frame.
    const data = packet.patch.values;
    if (data) {
      for (let i = 0; i < data.length;) {
        const op = data[i++],
          at = data[i++];
        if (op === 3) {
          const id = base.state.order[at],
            mask = data[i++],
            fields = packet.patch.fields;
          if (
            !fields ||
            !Object.hasOwn(base.state.elements, id) ||
            !mask ||
            mask >>> fields.length
          )
            throw Error("INVALID_FRAME_PATCH");
          const el = (packet.state.elements[id] = {
            ...base.state.elements[id],
          });
          for (let j = 0; j < fields.length; j++)
            if (mask & (1 << j)) el[fields[j]] = data[i++];
          if (i > data.length) throw Error("INVALID_FRAME_PATCH");
          continue;
        }
        if (op === 4 && nodes[at] && i < data.length) {
          nodes[at] = { ...nodes[at], z: data[i++] };
          continue;
        }
        if ((op !== 1 && op !== 2) || !nodes[at])
          throw Error("INVALID_FRAME_PATCH");
        const n = (nodes[at] = { ...nodes[at], alpha: data[i++] });
        if (op === 2) {
          n.transform = [
            data[i++],
            data[i++],
            data[i++],
            data[i++],
            data[i++],
            data[i++],
            data[i++],
            data[i++],
          ];
          n.box = [data[i++], data[i++], data[i++], data[i++]];
          n.corners = [
            [data[i++], data[i++]],
            [data[i++], data[i++]],
            [data[i++], data[i++]],
            [data[i++], data[i++]],
          ];
        }
        if (i > data.length) throw Error("INVALID_FRAME_PATCH");
      }
    }
    packet.nodes = nodes;
    delete packet.patch;
  }
  packet.panes?.forEach((v, i) => {
    if (v.packet) restore(v.packet, base?.panes?.[i]?.packet);
  });
}

// A subdeck borrows the root handle: video, clock and undo state remain
// associated with the same presentation when a pane changes its size.
export class Deck {
  readonly width: number;
  readonly height: number;
  private readonly session: number;
  private readonly children = new Map<string, Deck>();
  constructor(
    readonly plan: Plan,
    private readonly parent?: Deck,
    private readonly sid?: string,
  ) {
    const viewport = plan.document.meta.viewport;
    this.width = viewport?.width ?? 1280;
    this.height = viewport?.height ?? 720;
    this.session = parent?.session ?? mount(plan);
  }
  child(sid: string): Deck {
    if (this.parent) return this.parent.child(sid);
    const plan = localPlan(this.plan, sid);
    if (plan === this.plan) return this;
    let sub = this.children.get(sid);
    if (!sub) {
      const meta = this.plan.document.meta;
      sub = new Deck(
        {
          ...plan,
          document: {
            ...plan.document,
            meta: {
              ...plan.document.meta,
              "x-sceneId": sid,
              "x-scenes": meta["x-scenes"],
              "x-assets": meta["x-assets"] ?? plan.document.meta["x-assets"],
              "x-tables": meta["x-tables"],
              "x-variables": meta["x-variables"],
              "x-links": meta["x-links"],
              "x-subplans": meta["x-subplans"],
            },
          },
        },
        this,
        sid,
      );
      this.children.set(sid, sub);
    }
    return sub;
  }
  replay(index: number, ms: number, options: Obj = {}) {
    return invoke<Update["data"] | undefined>("replay", this.session, {
      index,
      ms,
      options,
      subplan: this.sid,
    });
  }
  render(
    index: number,
    ms: number,
    options: Obj = {},
    previous?: Packet | null,
    sheet?: number,
  ) {
    const packet = invoke<Packet>("frame", this.session, {
      index,
      ms,
      options,
      subplan: this.sid,
      retain: sheet !== undefined,
      sheet,
      stream: previous !== undefined,
      base: previous?.sequence,
    });
    restore(packet, previous ?? undefined);
    return packet;
  }
  pathExtent(index: number, sheet: number) {
    return this.parent
      ? undefined
      : invoke<[number, number]>("pathExtent", this.session, { index, sheet });
  }
  prepare(index: number, sheet: number) {
    if (!this.parent) invoke("prepare", this.session, { index, sheet });
  }
  private action(ref: Reference) {
    const root = this.parent?.plan ?? this.plan;
    const plan = ref.scene ? localPlan(root, ref.scene) : root;
    let step: Timeline = plan.steps[ref.steps[0]];
    for (const index of ref.steps.slice(1)) step = step.span![index];
    return step.motion![ref.action].spec;
  }
  unpack(packet: Packet): BrowserFrame {
    const motion = new Map(Object.entries(packet.motion ?? {}));
    for (const items of motion.values())
      for (const m of items) if (m.ref) m.a = this.action(m.ref);
    return {
      packet,
      paint: new Map(packet.nodes.map((n) => [n.id, n])),
      timeMs: packet.time,
      state: packet.state,
      fx: new Map(),
      motion,
      quality: packet.quality ?? 0,
      constrained: true,
    };
  }
}
export const subdeck = (root: Deck, sid: string) => root.child(sid);
