import { get } from "./expressions";
import { localPoints, type XY } from "./graphSampler";
import { fork, type Obj, type State } from "./plan";
import {
  simulationLimits as limits,
  simulationNumber as checked,
  type SimulationInput,
} from "./simulationInput";

type Body = { x: number; y: number; vx: number; vy: number };
type Params = {
  omega: number;
  damping: number;
  spin: number;
  radial: number;
  drag: number;
  ax: number;
  ay: number;
  jitter: number;
};
type Change = { tick: number; atMs: number; key: keyof Params; value: number };
type Checkpoint = { tick: number; body: Body; params: Params; cursor: number };
const fallback: Params = {
  omega: 4,
  damping: 0.12,
  spin: 1,
  radial: 0,
  drag: 0,
  ax: 0,
  ay: 0,
  jitter: 0,
};
function startBody(model: Obj): Body {
  const a = model.initial ?? {};
  return { x: a.x ?? 0, y: a.y ?? 0, vx: a.vx ?? 0, vy: a.vy ?? 0 };
}
// A counter-based seeded source: the same two forces on a tick regardless
// of cache hits, reverse seeks, dt of the display or number of RK stages.
function noise(seed: number, k: number) {
  let n = (seed + Math.imul(k + 1, 0x9e3779b9)) | 0;
  n = Math.imul(n ^ (n >>> 16), 0x21f0aaad);
  n = Math.imul(n ^ (n >>> 15), 0x735a2d97);
  return ((n ^ (n >>> 15)) >>> 0) / 2147483648 - 1;
}
function advance(m: Obj, b: Body, p: Params, tick: number, h: number): Body {
  const field = m.kind === "field",
    spring = m.kind === "spring";
  const nx = p.jitter ? noise(m.seed ?? 1, tick * 2) * p.jitter : 0;
  const ny = p.jitter ? noise(m.seed ?? 1, tick * 2 + 1) * p.jitter : 0;
  const friction = spring ? 2 * p.damping * p.omega : p.drag;
  const stiffness = spring ? p.omega * p.omega : 0;
  function slope(x: number, y: number, vx: number, vy: number) {
    if (field)
      return {
        x: p.spin * y - p.radial * x + nx,
        y: -p.spin * x - p.radial * y + ny,
        vx: 0,
        vy: 0,
      };
    return {
      x: vx,
      y: vy,
      vx: (spring ? 0 : p.ax) + nx - stiffness * x - friction * vx,
      vy: (spring ? 0 : p.ay) + ny - stiffness * y - friction * vy,
    };
  }
  const k1 = slope(b.x, b.y, b.vx, b.vy);
  if (m.integrator === "euler") {
    // Symplectic Euler for a second-order problem, explicit for a flow.
    const vx = b.vx + h * k1.vx,
      vy = b.vy + h * k1.vy;
    return {
      x: b.x + h * (field ? k1.x : vx),
      y: b.y + h * (field ? k1.y : vy),
      vx,
      vy,
    };
  }
  function stage(k: Body, dt: number) {
    return slope(
      b.x + dt * k.x,
      b.y + dt * k.y,
      b.vx + dt * k.vx,
      b.vy + dt * k.vy,
    );
  }
  const k2 = stage(k1, h / 2),
    k3 = stage(k2, h / 2),
    k4 = stage(k3, h);
  return {
    x: b.x + (h / 6) * (k1.x + 2 * k2.x + 2 * k3.x + k4.x),
    y: b.y + (h / 6) * (k1.y + 2 * k2.y + 2 * k3.y + k4.y),
    vx: b.vx + (h / 6) * (k1.vx + 2 * k2.vx + 2 * k3.vx + k4.vx),
    vy: b.vy + (h / 6) * (k1.vy + 2 * k2.vy + 2 * k3.vy + k4.vy),
  };
}

// The immutable model is the lifetime and identity of the integrator.
// Never serialize this cache, including in a presenter undo or a DZS.
class Integrator {
  readonly rate: number;
  readonly speed: number;
  readonly stride: number;
  readonly period: number;
  readonly start: number;
  readonly duration: number;
  private changes: Change[] = [];
  private stops: Set<number>;
  private points = new Map<number, Body>();
  private checkpoints = new Map<number, Checkpoint>();
  private last?: Checkpoint;
  private base = "";
  constructor(readonly m: Obj) {
    this.rate = m.rate ?? 120;
    this.speed = m.speed ?? 1;
    this.period = m.checkpointTicks ?? Math.floor(this.rate / 2);
    this.start = m.startMs ?? 0;
    this.duration = m.durationMs ?? 10000;
    const count = this.ticks(this.duration);
    if (
      !Number.isFinite(count) ||
      count <= 0 ||
      count > 28800.00001 ||
      !(this.period >= 6)
    )
      throw Error("SIMULATION_LIMIT");
    this.stride = Math.max(1, Math.ceil(count / 480));
    this.stops = new Set(
      (m.stopsMs ?? []).map((t: number) =>
        Math.floor(this.ticks(t - this.start)),
      ),
    );
  }
  ticks(elapsed: number) {
    return (elapsed * this.speed * this.rate) / 1000;
  }
  private prepare(scene: Obj, inputs: SimulationInput[]) {
    const params = { ...fallback } as Params;
    for (const key of Object.keys(limits) as (keyof Params)[])
      if (this.m.params?.[key] != null)
        params[key] = checked(key, this.m.params[key]);
    const events: Change[] = [];
    const add = (atMs: number, key: keyof Params, value: number) => {
      if (atMs > this.start + this.duration) return;
      // Changes take effect at the first fixed tick on or after the input.
      events.push({
        tick: Math.max(0, Math.ceil(this.ticks(atMs - this.start) - 1e-9)),
        atMs,
        key,
        value: checked(key, value),
      });
    };
    for (const e of this.m.events ?? []) add(e.atMs, e.property, e.value);
    for (const binding of this.m.controls ?? []) {
      const key = binding.property as keyof Params;
      const v = scene.variables?.find((v: Obj) => v.id === binding.variableId);
      if (v) params[key] = checked(key, v.initial);
      for (const e of inputs)
        if (e.variableId === binding.variableId)
          add(Math.max(this.start, e.atMs), key, e.value);
    }
    const base = JSON.stringify(params);
    if (this.base !== base) {
      this.last = undefined;
      this.checkpoints.clear();
      this.points.clear();
      const body = startBody(this.m);
      this.checkpoints.set(0, { tick: 0, body, params, cursor: 0 });
      this.points.set(0, body);
      this.base = base;
      this.changes = [];
    }
    events.sort((a, b) => a.atMs - b.atMs);
    let k = 0;
    while (k < events.length && k < this.changes.length) {
      const a = this.changes[k],
        b = events[k];
      if (a.tick !== b.tick || a.key !== b.key || a.value !== b.value) break;
      k++;
    }
    if (k < this.changes.length || k < events.length) {
      const invalidAfter = Math.min(
        events[k]?.tick ?? Infinity,
        this.changes[k]?.tick ?? Infinity,
      );
      // State at k is the endpoint of k-1, before applying inputs on k.
      for (const n of this.checkpoints.keys())
        if (n > invalidAfter) this.checkpoints.delete(n);
      for (const n of this.points.keys())
        if (n > invalidAfter) this.points.delete(n);
      if (this.last && this.last.tick > invalidAfter) this.last = undefined;
      this.changes = events;
    }
    return params;
  }
  sample(scene: Obj, ms: number, inputs: SimulationInput[], stop: boolean) {
    const m = this.m;
    const elapsed = Math.max(0, Math.min(this.duration, ms - this.start));
    const pos = this.ticks(elapsed),
      target = Math.floor(pos + 1e-9);
    if (!Number.isFinite(pos)) throw Error("INVALID_CLOCK");
    const seconds = (elapsed * this.speed) / 1000;
    const defaults = this.prepare(scene, inputs);
    const trace = !!(m.trailId || m.plotId);
    const samples: { p: Body; t: number }[] = [];
    if (
      m.kind === "particle" &&
      !this.changes.length &&
      !defaults.drag &&
      !defaults.jitter
    ) {
      // Constant acceleration has a closed form. Sampling never integrates it.
      const p = startBody(m);
      const at = (t: number) => ({
        x: p.x + p.vx * t + 0.5 * defaults.ax * t * t,
        y: p.y + p.vy * t + 0.5 * defaults.ay * t * t,
        vx: p.vx + defaults.ax * t,
        vy: p.vy + defaults.ay * t,
      });
      if (trace)
        for (let i = 0; i < pos; i += this.stride)
          samples.push({ p: at(i / this.rate), t: i / this.rate });
      const body = at(seconds);
      if (trace) samples.push({ p: body, t: seconds });
      return {
        body,
        samples,
        seconds,
        params: defaults,
        fromTick: target,
        tick: target,
        analytic: true,
      };
    }
    let saved =
      this.last && this.last.tick <= target
        ? this.last
        : this.checkpoints.get(0)!;
    if (target - saved.tick >= this.period || this.last !== saved) {
      for (
        let i = target - (target % this.period);
        i > saved.tick;
        i -= this.period
      ) {
        const p = this.checkpoints.get(i);
        if (p) {
          saved = p;
          break;
        }
      }
    }
    // Include explicit teaching stops in the short interval after the last
    // periodic checkpoint. Arbitrary mouse seeks do not grow this map.
    for (let i = target; i > saved.tick; i--) {
      const p = this.checkpoints.get(i);
      if (p) {
        saved = p;
        break;
      }
    }
    const fromTick = saved.tick;
    let { tick, body, params, cursor } = saved;
    const consume = () => {
      while (
        cursor < this.changes.length &&
        this.changes[cursor].tick <= tick
      ) {
        const change = this.changes[cursor++];
        params = { ...params, [change.key]: change.value };
      }
    };
    for (; tick < target;) {
      consume();
      body = advance(m, body, params, tick, 1 / this.rate);
      tick++;
      if (!(Math.abs(body.x) <= 1e7 && Math.abs(body.y) <= 1e7))
        throw Error("SIMULATION_OUT_OF_BOUNDS");
      if (trace && tick % this.stride === 0) this.points.set(tick, body);
      if (tick % this.period === 0 || this.stops.has(tick))
        this.checkpoints.set(tick, { tick, body, params, cursor });
    }
    this.last = { tick, body, params, cursor };
    if (stop && this.stops.size < 256) {
      this.stops.add(tick);
      this.checkpoints.set(tick, this.last);
    }
    consume();
    // A fractional frame is a projection only. Never feed it into the next tick.
    if (pos > tick + 1e-9)
      body = advance(m, body, params, tick, (pos - tick) / this.rate);
    if (m.kind === "field")
      body = {
        ...body,
        vx: params.spin * body.y - params.radial * body.x,
        vy: -params.spin * body.x - params.radial * body.y,
      };
    if (trace) {
      for (let i = 0; i < pos - 1e-9; i += this.stride)
        samples.push({ p: this.points.get(i)!, t: i / this.rate });
      samples.push({ p: body, t: seconds });
    }
    return { body, samples, seconds, params, fromTick, tick, analytic: false };
  }
}
const solvers = new WeakMap<Obj, Integrator>();
export function integrate(
  model: Obj,
  scene: Obj,
  ms: number,
  inputs: SimulationInput[] = [],
  stop = false,
) {
  let solver = solvers.get(model);
  if (!solver) {
    solver = new Integrator(model);
    solvers.set(model, solver);
  }
  return solver.sample(scene, ms, inputs, stop);
}

export function simulationState(
  state: State,
  scene: Obj,
  ms: number,
  inputs: SimulationInput[] = [],
  issues: string[] = [],
  stop = false,
) {
  const next = fork(state);
  const update = (id: string, patch: Obj) => {
    const node = get(next.elements, id);
    if (node) next.elements[id] = { ...node, ...patch };
  };
  const path = (id: string, points: XY[], view?: Obj) => {
    const node = get(state.elements, id);
    if (!node) return;
    if (points.length < 2) {
      update(id, { visible: false });
      return;
    }
    const x = view?.x ?? Math.min(...points.map((p) => p.x)),
      y = view?.y ?? Math.min(...points.map((p) => p.y));
    const box = {
      x,
      y,
      w: Math.max(0.1, view?.w ?? Math.max(...points.map((p) => p.x)) - x),
      h: Math.max(0.1, view?.h ?? Math.max(...points.map((p) => p.y)) - y),
    };
    update(id, {
      ...box,
      shape: "polyline",
      "x-appearance": {
        ...node["x-appearance"],
        geometry: {
          generated: true,
          closed: false,
          points: localPoints(box, points),
        },
      },
    });
  };
  for (const m of scene.simulations ?? []) {
    const node = get(state.elements, m.targetId);
    if (!node) continue;
    try {
      const { body, seconds, samples } = integrate(m, scene, ms, inputs, stop);
      const ox = m.origin?.x ?? node.x + node.w / 2 - (m.initial?.x ?? 0),
        oy = m.origin?.y ?? node.y + node.h / 2 - (m.initial?.y ?? 0);
      const x = ox + body.x,
        y = oy + body.y;
      if (!(Math.abs(x) <= 1e7 && Math.abs(y) <= 1e7))
        throw Error("SIMULATION_OUT_OF_BOUNDS");
      update(m.targetId, { x: x - node.w / 2, y: y - node.h / 2 });
      if (m.trailId)
        path(
          m.trailId,
          samples.map(({ p }) => ({ x: ox + p.x, y: oy + p.y })),
        );
      const plot = m.plotId && get(state.elements, m.plotId);
      if (plot) {
        const max = ((m.durationMs ?? 10000) * (m.speed ?? 1)) / 1000;
        const range =
          m.plotRange ?? Math.max(1, Math.abs(m.initial?.x ?? 0) * 1.2);
        path(
          m.plotId,
          samples.map(({ p, t }) => ({
            x: plot.x + (t / max) * plot.w,
            y: plot.y + (plot.h * (1 - p.x / range)) / 2,
          })),
          plot,
        );
      }
      if (m.coilId) {
        const ax = m.anchor?.x ?? ox - 260,
          ay = m.anchor?.y ?? oy,
          dx = x - ax,
          dy = y - ay;
        const d = Math.max(1, Math.hypot(dx, dy)),
          width = Math.min(15, d / 9);
        const coil = [{ x: ax, y: ay }];
        for (let i = 0; i <= 24; i++) {
          const t = 0.05 + (0.9 * i) / 24,
            offset = i === 0 || i === 24 ? 0 : width * (i % 2 ? 1 : -1);
          coil.push({
            x: ax + t * dx - (dy * offset) / d,
            y: ay + t * dy + (dx * offset) / d,
          });
        }
        coil.push({ x, y });
        path(m.coilId, coil);
      }
      if (m.readoutId)
        update(m.readoutId, {
          content:
            "t = " +
            seconds.toFixed(2) +
            " s     x = " +
            body.x.toFixed(1) +
            " px     y = " +
            body.y.toFixed(1) +
            " px",
        });
    } catch (error) {
      issues.push((error as Error).message + " " + m.id);
      for (const id of [m.coilId, m.trailId, m.plotId, m.readoutId])
        if (id) update(id, { visible: false });
    }
  }
  return next;
}
