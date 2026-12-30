import test from "node:test";
import assert from "node:assert/strict";
import { integrate } from "./reference/dynamics";
import {
  recordSimulationInput,
  resetSimulationInputs,
  scenePosition,
  simulationVars,
  type SimulationTrack,
} from "./reference/simulationInput";
import type { Obj, Plan } from "./reference/plan";
const spring = (): Obj => ({
  id: "mass",
  kind: "spring",
  initial: { x: 125, y: -11, vx: 0, vy: 2 },
  params: { omega: 4, damping: 0.07 },
  rate: 120,
  seed: 22,
  plotId: "graph",
  durationMs: 8500,
  stopsMs: [3100],
  controls: [{ variableId: "decay", property: "damping" }],
});
const scene = {
  variables: [{ id: "decay", initial: 0.07 }],
  simulations: [spring()],
};
test("spring: direct, checkpoint, reverse and fractional video sampling agree", () => {
  const m = spring();
  const expected = integrate(spring(), scene, 6217.4);
  for (let frame = 0; frame < 370; frame++)
    integrate(m, scene, (frame * 1000) / 60);
  const video = integrate(m, scene, 6217.4);
  assert.deepEqual(video.body, expected.body);
  assert.deepEqual(video.samples, expected.samples);
  assert.ok(video.fromTick > 700);
  for (let at = 8000; at > 2500; at -= 161.3) {
    const state = integrate(m, scene, at);
    assert.deepEqual(state.body, integrate(spring(), scene, at).body);
    assert.deepEqual(integrate(m, scene, at).body, state.body);
  }
  assert.equal(integrate(m, scene, 3125).fromTick, 372);
  assert.deepEqual(integrate(m, scene, 6217.4).body, expected.body);
  const simple = {
    ...spring(),
    initial: { x: 1 },
    params: { omega: 3, damping: 0 },
    controls: [],
  };
  assert.ok(
    Math.abs(integrate(simple, {}, 5210).body.x - Math.cos(3 * 5.21)) < 1e-6,
  );
});
test("seeded noise and control changes preserve the past and discard only invalid checkpoints", () => {
  const m = spring();
  m.params.jitter = 125;
  const preview = integrate(m, scene, 7500);
  const track: SimulationTrack = {};
  recordSimulationInput(track, scene, 3200, "decay", 0.45);
  recordSimulationInput(track, scene, 3200, "decay", 0.85);
  assert.equal(track.simulationInputs?.length, 1);
  const after = integrate(m, scene, 7500, track.simulationInputs);
  assert.equal(after.fromTick, 372);
  assert.notDeepEqual(after.body, preview.body);
  assert.deepEqual(
    integrate(m, scene, 3199.9, track.simulationInputs).body,
    integrate({ ...m }, scene, 3199.9).body,
  );
  assert.deepEqual(
    after.body,
    integrate(
      { ...m, events: [{ atMs: 3200, property: "damping", value: 0.85 }] },
      scene,
      7500,
    ).body,
  );
  recordSimulationInput(track, scene, 2200, "decay", 0.4);
  assert.deepEqual(track.simulationInputs, [
    { variableId: "decay", atMs: 2200, value: 0.4 },
  ]);
  const vars = { decay: 0.4 };
  resetSimulationInputs(track, scene, vars);
  assert.equal(vars.decay, 0.07);
  assert.deepEqual(
    integrate(m, scene, 7500, track.simulationInputs).body,
    preview.body,
  );
  assert.notDeepEqual(
    integrate({ ...m, seed: m.seed + 1 }, scene, 7500).body,
    preview.body,
  );
  assert.equal(
    integrate(m, { variables: [{ id: "decay", initial: 0.5 }] }, 7500).fromTick,
    0,
  );
});
test("scene time excludes transitions; a free particle has an analytic solution; field follows arrows", () => {
  const plan = {
    steps: [
      { durationMs: 90 },
      { transition: {}, durationMs: 250 },
      { durationMs: 220 },
      { durationMs: 600, holdMs: 50 },
    ],
  } as Plan;
  assert.equal(scenePosition(plan, 2, 210), 0);
  assert.equal(scenePosition(plan, 4, 150), 370);
  assert.equal(scenePosition(plan, 4, 600), 770);
  const p = integrate(
    {
      kind: "particle",
      initial: { vx: 10, y: 1 },
      speed: 2,
      params: { ay: 3 },
      startMs: 500,
    },
    {},
    1500,
  );
  assert.equal(p.analytic, true);
  assert.deepEqual(p.body, { x: 20, y: 7, vx: 10, vy: 6 });
  const field = integrate(
    { kind: "field", initial: { x: 150 }, params: { spin: Math.PI / 2 } },
    {},
    1000,
  );
  assert.ok(
    Math.abs(field.body.x) < 1e-6 && Math.abs(field.body.y + 150) < 1e-6,
  );
  assert.throws(
    () => integrate({ kind: "particle", durationMs: 1e9 }, {}, 5),
    /SIMULATION_LIMIT/,
  );
});

test("a control follows the selected time without changing the recorded branch", () => {
  const saved = {
    ...scene,
    simulations: [
      {
        ...spring(),
        events: [{ atMs: 1100, property: "damping", value: 0.2 }],
      },
    ],
  };
  const track: SimulationTrack & { vars: Obj } = {
    vars: { decay: 0.55, title: "untouched" },
  };
  assert.throws(
    () => recordSimulationInput(track, saved, 2500, "decay", 2.5),
    /INVALID_SIMULATION_PARAMETER/,
  );
  assert.equal(track.simulationInputs, undefined);
  recordSimulationInput(track, saved, 2500, "decay", 0.55);
  assert.equal(simulationVars(track, saved, 2499).decay, 0.2);
  assert.equal(simulationVars(track, saved, 1100).decay, 0.2);
  assert.equal(simulationVars(track, saved, 500).decay, 0.07);
  assert.deepEqual(simulationVars(track, saved, 2500), {
    decay: 0.55,
    title: "untouched",
  });
  assert.equal(track.vars.decay, 0.55);
});
