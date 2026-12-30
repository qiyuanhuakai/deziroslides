import type { Obj, Plan } from "./plan";

import { own } from "./expressions";
export const simulationLimits = {
  omega: [0.05, 20],
  damping: [0, 2],
  spin: [-10, 10],
  radial: [0, 4],
  drag: [0, 10],
  ax: [-5000, 5000],
  ay: [-5000, 5000],
  jitter: [0, 1000],
};
export function simulationNumber(
  key: keyof typeof simulationLimits,
  value: number,
) {
  if (
    !own(simulationLimits, key) ||
    !Number.isFinite(value) ||
    value < simulationLimits[key][0] ||
    value > simulationLimits[key][1]
  )
    throw Error("INVALID_SIMULATION_PARAMETER");
  return value;
}

export type SimulationInput = {
  variableId: string;
  atMs: number;
  value: number;
};
export type SimulationTrack = { simulationInputs?: SimulationInput[] };

// A scene clock excludes page transitions. Split windows already contribute
// only their own durations, and spans have the duration of their children.
export function scenePosition(plan: Plan, index: number, ms: number) {
  const part = plan.steps[index - 1];
  if (!part || part.transition) return 0;
  let total = Math.min(Math.max(0, ms), part.durationMs - (part.holdMs ?? 0));
  for (let i = index - 2; i >= 0 && !plan.steps[i].transition; i--)
    total += plan.steps[i].durationMs;
  return total;
}

export function recordSimulationInput(
  track: SimulationTrack,
  scene: Obj,
  atMs: number,
  variableId: string,
  value: unknown,
) {
  if (
    typeof value !== "number" ||
    !Number.isFinite(value) ||
    !scene.simulations?.some(
      (m: Obj) =>
        m.controls?.some((c: Obj) => c.variableId === variableId) &&
        atMs <= (m.startMs ?? 0) + (m.durationMs ?? 10000),
    )
  )
    return;
  for (const model of scene.simulations ?? [])
    for (const binding of model.controls ?? []) {
      if (binding.variableId === variableId)
        simulationNumber(binding.property, value);
    }
  // A new gesture on a rewound branch replaces that control's future.
  // Coalesce a drag while paused and retain other simultaneous controls.
  const events = (track.simulationInputs ?? []).filter(
    (e) => e.atMs < atMs || e.variableId !== variableId,
  );
  if (events.length >= 512) throw Error("SIMULATION_LIMIT");
  const next = { atMs, variableId, value };
  const pos = events.findIndex((e) => e.atMs > atMs);
  events.splice(pos < 0 ? events.length : pos, 0, next);
  track.simulationInputs = events;
}

export function resetSimulationInputs(
  track: SimulationTrack,
  scene: Obj,
  vars: Obj,
) {
  delete track.simulationInputs;
  for (const m of scene.simulations ?? [])
    for (const link of m.controls ?? []) {
      const variable = scene.variables?.find(
        (v: Obj) => v.id === link.variableId,
      );
      if (variable) vars[variable.id] = variable.initial;
    }
}

// Read controls on the same clock as the solver. Renderers also sample
// adjacent times (for example the shutter); never mutate the live cursor.
export function simulationVars(
  track: SimulationTrack & { vars: Obj },
  scene: Obj,
  atMs: number,
): Obj {
  if (!scene.simulations?.length) return track.vars;
  const current = new Map<string, { time: number; value: number }>();
  const take = (id: string, time: number, value: number) => {
    if (time <= atMs && time >= (current.get(id)?.time ?? -Infinity))
      current.set(id, { time, value });
  };
  for (const model of scene.simulations) {
    for (const { variableId, property } of model.controls ?? []) {
      const variable = scene.variables?.find((v: Obj) => v.id === variableId);
      if (!variable) continue;
      take(variableId, -1, variable.initial);
      for (const e of model.events ?? [])
        if (e.property === property) take(variableId, e.atMs, e.value);
    }
  }
  for (const e of track.simulationInputs ?? [])
    if (current.has(e.variableId)) take(e.variableId, e.atMs, e.value);
  let vars = track.vars;
  for (const [id, sample] of current) {
    if (vars[id] === sample.value) continue;
    if (vars === track.vars) vars = { ...vars };
    vars[id] = sample.value;
  }
  return vars;
}
