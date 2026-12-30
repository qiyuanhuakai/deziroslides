import type { Obj, Plan, Frame } from "./plan";
import type { Projection } from "./project";
import type { PaintNode } from "./frameIR";
import {
  clamp,
  mix,
  type MotionFrame,
  type MotionAction,
} from "../../engine/motion/types";
import { timedPositions } from "./motion/math";

// Addresses are generated from the bound plan by the receiving evaluator.
// They are valid only in that VM. A scene or element name alone would alias
// its other instances (and unrelated documents with the same local IDs).
export type CueAddress = {
  scenes?: string[];
  steps: number[];
  action: number;
  series?: {
    key: "path" | "controlPoints";
    fields: string;
    index: number;
    ordered?: boolean;
  }[];
};

// Most curves are painted by Go. Only materialize their full object form
// if a draft, generated action or generic sampler actually reads it.
function bindSeries(
  a: MotionAction,
  key: "path" | "controlPoints",
  fields: string,
  series: number[] | ArrayBuffer,
  ordered?: boolean,
) {
  const data = Array.isArray(series) ? series : new Float64Array(series);
  const width = fields.length,
    count = data.length / width;
  Object.defineProperty(a, key, {
    configurable: true,
    enumerable: true,
    get() {
      const rows = [];
      for (let i = 0; i < data.length; i += width) {
        const row: Obj = {};
        for (let j = 0; j < width; j++) row[fields[j]] = data[i + j];
        rows.push(row);
      }
      Object.defineProperty(a, key, {
        configurable: true,
        enumerable: true,
        writable: true,
        value: rows,
      });
      return rows;
    },
  });
  // Only the native index can set this flag. It has already verified
  // the uniform txy/txyz rows, both endpoints and strict time order.
  if (!ordered) return;
  // Same incoming segment, clamping and interpolation as pathAt. Preserve
  // optional Z and all float64 values, including retrograde seeks.
  timedPositions.set(a, (t) => {
    let lo = 1,
      hi = count - 1;
    const q = clamp(t);
    while (lo < hi) {
      const mid = (lo + hi) >>> 1;
      if (data[mid * width] < q) lo = mid + 1;
      else hi = mid;
    }
    const right = lo * width,
      left = right - width;
    const f = clamp(
      (t - data[left]) / Math.max(1e-7, data[right] - data[left]),
    );
    const x = mix(data[left + 1], data[right + 1], f),
      y = mix(data[left + 2], data[right + 2], f);
    return width === 3
      ? { x, y }
      : { x, y, z: mix(data[left + 3], data[right + 3], f) };
  });
}

export class MotionCatalog {
  private ids = new WeakMap<Obj, number>();

  constructor(
    root: Plan,
    addresses: CueAddress[],
    numbers?: (number[] | ArrayBuffer)[],
  ) {
    addresses.forEach((address, index) => {
      let plan = root;
      for (const id of address.scenes ?? [])
        plan = plan.document.meta["x-subplans"][id];
      let step = plan.steps[address.steps[0]];
      for (let i = 1; i < address.steps.length; i++)
        step = step.span![address.steps[i]];
      const spec = step.motion![address.action].spec;
      for (const s of address.series ?? [])
        bindSeries(
          spec as MotionAction,
          s.key,
          s.fields,
          numbers![s.index],
          s.ordered,
        );
      this.ids.set(spec, index + 1);
    });
  }

  rows(items: MotionFrame[]) {
    const out: number[][] = [];
    for (const m of items) {
      const ref = this.ids.get(m.a);
      // Generated or modified actions have fresh identities. Serialize
      // those in full, including their actual geometry for this time.
      if (!ref) return;
      out.push([
        ref,
        m.r,
        m.raw,
        m.t,
        m.duration,
        m.future ? -1 : m.past ? 1 : 0,
      ]);
    }
    return out;
  }
}

interface Snapshot {
  sequence: number;
  scene: string;
  order: string[];
  nodes: Map<string, Obj>;
  views?: Map<string, Snapshot>;
}

const equalRow = (a?: unknown[], b?: unknown[]) => {
  if (a === b) return true;
  if (!a || !b || a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
  return true;
};
const equalTable = (a?: number[][], b?: number[][]) => {
  if (a === b) return true;
  if (!a || !b || a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) if (!equalRow(a[i], b[i])) return false;
  return true;
};

function sameObject(a: Obj, b: Obj) {
  for (const key in a) {
    if (
      a[key] === b[key] ||
      key === "transform" ||
      key === "box" ||
      key === "quad" ||
      key === "motionCues"
    )
      continue;
    if (key === "parents" && equalRow(a.parents, b.parents)) continue;
    return false;
  }
  for (const key in b)
    if (b[key] !== undefined && a[key] === undefined) return false;
  return true;
}

// Keep non-axis-aligned, skewed or rounded-off projections in full. Even
// when the shape size appears constant its far edge can round differently.
function aligned(n: Obj) {
  const t = n.transform,
    q = n.quad,
    b = n.box;
  if (t[1] !== 0 || t[2] !== 0 || t[6] !== 0 || t[7] !== 0) return;
  const x = t[4],
    y = t[5],
    u = q[2][0],
    v = q[2][1];
  if (
    q[0][0] === x &&
    q[0][1] === y &&
    q[1][0] === u &&
    q[1][1] === y &&
    q[3][0] === x &&
    q[3][1] === v &&
    b[0] === x &&
    b[1] === y &&
    b[2] === u - x &&
    b[3] === v - y
  )
    return [x, y, u, v, t[0], t[3]];
}

// The receiver names a fully reconstructed snapshot on every request.
// It may skip arbitrary samples. Keep that base and at most two candidates.
// Losing any old base is harmless: the next response is a full snapshot.
export class FrameStream {
  private confirmed?: Snapshot;
  private candidates: Snapshot[] = [];

  encode(frame: Obj, sequence: number, base: number) {
    const prior =
      base === this.confirmed?.sequence
        ? this.confirmed
        : this.candidates.find((s) => s.sequence === base);
    const { snapshot, packet } = this.project(frame, sequence, prior);
    this.confirmed = prior;
    this.candidates.push(snapshot);
    if (this.candidates.length > 2) this.candidates.shift();
    return packet;
  }

  private project(
    frame: Obj,
    sequence: number,
    prior?: Snapshot,
  ): { snapshot: Snapshot; packet: Obj } {
    const last = prior?.scene === frame.scene ? prior : undefined;
    const nodes = new Map<string, Obj>();
    const order: string[] = [];
    let sameOrder = !!last && last.order.length === frame.nodes.length;
    const replacements: Obj[] = [],
      changes: Obj[] = [];
    for (const n of frame.nodes) {
      if (sameOrder && last!.order[order.length] !== n.id) sameOrder = false;
      order.push(n.id);
      nodes.set(n.id, n);
      const prev = last?.nodes.get(n.id);
      if (prev === n) continue;
      if (!prev || !sameObject(n, prev)) {
        replacements.push(n);
        continue;
      }
      const timing = !equalTable(n.motionCues, prev.motionCues);
      const moved =
        !equalRow(n.transform, prev.transform) ||
        !equalRow(n.box, prev.box) ||
        !equalTable(n.quad, prev.quad);
      if (!moved && !timing) continue;
      // Never infer translation by adding a delta to a rounded coordinate.
      // Absolute values preserve the original float32 projection on the Go side.
      if (
        (moved && (!n.transform || !n.quad || !n.box)) ||
        (timing && !n.motionCues)
      ) {
        replacements.push(n);
        continue;
      }
      const a = moved ? aligned(n) : undefined;
      const full = moved && !a;
      changes.push({
        i: n.id,
        m: timing ? n.motionCues : undefined,
        a,
        t: full ? n.transform : undefined,
        b: full ? n.box : undefined,
        q: full ? n.quad : undefined,
      });
    }
    const snapshot: Snapshot = { sequence, scene: frame.scene, nodes, order };
    const packet: Obj = {
      ...frame,
      nodes: replacements,
      sequence,
      base: last?.sequence ?? 0,
      order: sameOrder ? undefined : order,
      changes: changes.length ? changes : undefined,
    };
    // Pane order changes on focus, compare and reverse seek. Scope the base
    // by view and scene, even when two panes instantiate the same subplan.
    if (frame.panes?.length) {
      const views = (snapshot.views = new Map<string, Snapshot>());
      const children: (Obj | null)[] = [];
      packet.panes = frame.panes.map((pane: Obj) => {
        if (!pane.frame) {
          children.push(null);
          return pane;
        }
        const key = JSON.stringify([pane.id, pane.sceneId]);
        const child = this.project(pane.frame, sequence, last?.views?.get(key));
        views.set(key, child.snapshot);
        children.push(child.packet);
        return { ...pane, frame: undefined };
      });
      packet.children = children;
    }
    return { snapshot, packet };
  }
}

// A projection memo is a pure computation cache. It is separate from
// transport acknowledgements: even a dropped sample may populate it.
// Deck snapshots are copy-on-write. We only reuse independent, unchanged
// elements, with the same camera, layer visibility and render settings.
export class NativeMemo {
  private inputs = "";
  private entries = new Map<
    string,
    { o: Obj; p: Projection; node?: PaintNode }
  >();
  prepare(f: Frame, step: number, settings: Obj, flat: boolean) {
    if (f.mix || f.parallax || f.state.order.length < 32) return;
    const signature = JSON.stringify([
      step,
      flat,
      f.state.camera,
      f.layers,
      f.quality,
      settings,
    ]);
    if (this.inputs !== signature) {
      this.entries.clear();
      this.inputs = signature;
    }
    const geo = new Map<string, Projection>();
    const ready = new Map<string, PaintNode>();
    const eligible: string[] = [];
    for (const id of f.state.order) {
      const o = f.state.elements[id];
      if (
        o.type === "edge" ||
        o.type === "group" ||
        o.parentId ||
        o["x-anchor"] ||
        o["x-appearance"] ||
        f.fx.has(id)
      )
        continue;
      const old = this.entries.get(id);
      eligible.push(id);
      if (!old || old.o !== o) continue;
      geo.set(id, old.p);
      if (old.node && !f.motion?.has(id)) ready.set(id, old.node);
    }
    return {
      geo,
      ready,
      save: (nodes: PaintNode[]) => {
        const next = new Map<
          string,
          { o: Obj; p: Projection; node?: PaintNode }
        >();
        for (const id of eligible) {
          const p = geo.get(id);
          if (p) next.set(id, { o: f.state.elements[id], p });
        }
        for (const n of nodes) {
          const hit = next.get(n.id);
          if (
            hit &&
            !n.back &&
            !(n as Obj).comparisonOnly &&
            !f.motion?.has(n.id) &&
            !hit.o["x-kind"] &&
            !hit.o["x-semanticZoom"] &&
            !hit.o["x-slice"]
          )
            hit.node = n;
        }
        this.entries = next;
      },
    };
  }
}

// The bundled VM supplies a millisecond wall clock. Read it only on an
// explicit diagnostic run. A missing clock is different from a zero span.
export class SampleProbe {
  private start = Date.now();
  readonly times = [0, 0, 0, 0, 0, 0];
  mark(slot: number) {
    const end = Date.now();
    this.times[slot] += Math.max(0, end - this.start);
    this.start = end;
  }
  finish(result: Obj) {
    this.mark(4);
    const data = JSON.stringify(result);
    this.mark(5);
    return (
      data.slice(0, -1) + ',"sampleTimes":' + JSON.stringify(this.times) + "}"
    );
  }
}
