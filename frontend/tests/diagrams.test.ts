import test from "node:test";
import assert from "node:assert/strict";
import { sampleGraph, type Vertex } from "./reference/graphSampler";
import { diagramState } from "./reference/diagrams";
import { type Obj, type State, Deck } from "./reference/plan";
import { evaluate } from "./reference/expressions";
import { initExplore } from "./reference/journey";
import { fieldReader, liveBoundary, liveFrame } from "./reference/live";

const box = { x: 0, y: 0, w: 600, h: 400 };
function checkGap(points: Vertex[], x: number) {
  for (let i = 1; i < points.length; i++) {
    if (!points[i].move)
      assert.ok(
        points[i - 1].x >= x || points[i].x <= x,
        "false chord across " + x,
      );
  }
}
test("graph sampling preserves explicit and undefined gaps", () => {
  for (const b of [[], [0]]) {
    const a = sampleGraph([-3, 3], b, box, (t) => ({
      x: t * 100 + 300,
      y: 200 - 100 / t,
    }));
    assert.ok(
      a.points.some((p) => p.x < 300) && a.points.some((p) => p.x > 300),
    );
    assert.ok(a.points.filter((p) => p.move).length >= 2);
    checkGap(a.points, 300);
  }
  const sq = sampleGraph([-3, 3], [], box, (t) => ({
    x: t * 100 + 300,
    y: 200 - 100 * Math.sqrt(t),
  }));
  assert.ok(sq.points.length > 2 && sq.points.every((p) => p.x >= 300));
  const lines = sampleGraph([-3, 3], [0.25], box, (t) => ({
    x: t * 100 + 300,
    y: 120,
  }));
  assert.equal(lines.points.filter((p) => p.move).length, 2);
  const alias = sampleGraph(
    [0, 1],
    [],
    box,
    (t) => ({
      x: t * 600,
      y: 200 - 100 * Math.sin(16384 * Math.PI * t),
      phases: [16384 * Math.PI * t],
    }),
    0.5,
    64,
  );
  assert.ok(alias.samples <= 64 && alias.uncertain > 0);
  assert.ok(
    alias.points.every(
      (p, i) => p.move || Math.abs(p.x - alias.points[i - 1].x) < 0.1,
    ),
  );
});
test("readouts and curves never retain stale samples", () => {
  const target = { type: "shape", ...box };
  const state = {
    camera: {},
    order: [],
    elements: {
      frame: target,
      line: target,
      point: target,
      label: { type: "text", content: "old" },
      warning: { type: "text", visible: false },
    },
  } as unknown as State;
  const graph = {
    frameId: "frame",
    id: "test",
    warningId: "warning",
    xRange: [-2, 2],
    yRange: [-2, 2],
    items: [
      {
        targetId: "line",
        kind: "curve",
        id: "line",
        expr: { op: "div", args: [1, { input: "x" }] },
      },
      {
        targetId: "point",
        kind: "point",
        id: "p",
        curveId: "line",
        x: { var: "a" },
      },
      {
        targetId: "label",
        kind: "readout",
        id: "value",
        template: "y={{y}}",
        slots: [{ name: "y", expr: { pointId: "p", coordinate: "y" } }],
      },
    ],
  };
  const pending: string[] = [];
  const ok = diagramState(state, [graph], { vars: { a: 1 } }, pending);
  assert.equal(ok.elements.label.content, "y=1.00");
  const bad = diagramState(state, [graph], { vars: { a: 0 } }, pending);
  assert.equal(bad.elements.label.visible, false);
  assert.equal(bad.elements.point.visible, false);
  assert.equal(bad.elements.warning.visible, true);
  assert.equal(state.elements.label.content, "old");
  assert.ok(pending.length >= 2);
});
test("vector projections, angle units and expression limits", () => {
  const calc = (op: string, ...args: any[]) => ({ op, args });
  const q = (x: any) => evaluate(x, { vars: {}, memberIndex: 7 });
  assert.equal(q(calc("sinDeg", 90)), 1);
  assert.equal(q(calc("sinRad", Math.PI / 2)), 1);
  assert.equal(q(calc("dot", calc("vec", 2, 3), calc("vec", 4, 5))), 23);
  assert.equal(q(calc("norm", calc("vec", 3, 4))), 5);
  assert.equal(
    q(
      calc(
        "vx",
        calc("vadd", calc("vec", 2, 0), calc("vec", { memberIndex: true }, 0)),
      ),
    ),
    9,
  );
  assert.throws(() => q(calc("sqrt", -2)));
  assert.throws(() => q(calc("eval", "unknown")));
  assert.equal(q(calc("if", true, 3, calc("div", 1, 0))), 3);
});
test("inserted stops preserve continuous progress and reset step milliseconds", () => {
  const plan = {
    base: { elements: {}, camera: {}, order: [] },
    document: { meta: {} },
    steps: [
      { durationMs: 400, window: { offset: 0, ahead: 1, total: 1000 } },
      { durationMs: 600, window: { offset: 400, ahead: 0, total: 1000 } },
    ],
  };
  const d = new Deck(plan as any);
  const at = (i: number, ms: number) => d.sample(i, ms).clock as Obj;
  assert.equal(at(1, 400).sceneMs, 400);
  assert.equal(at(1, 400).progress, at(2, 0).progress);
  assert.equal(at(2, 0).stepMs, 0);
  assert.equal(at(2, 300).progress, 0.7);
  assert.equal(at(2, 300).localMs, 700);
  assert.equal(at(2, 300).stepProgress, 0.5);
});

test("base fields and clocks are scoped to the scene on both sides of a transition", () => {
  const base = (x: number): State => ({
    camera: {},
    order: ["label"],
    elements: {
      label: {
        id: "label",
        type: "text",
        x,
        y: 1,
        w: 80,
        h: 24,
        content: "raw",
      },
    },
  });
  const bindings = [
    {
      targetId: "label",
      property: "y",
      expr: { targetId: "label", field: "x", read: "base" },
    },
    { targetId: "label", property: "content", expr: { time: "progress" } },
  ];
  const plan: any = {
    document: {
      meta: {
        "x-subplans": { side: { base: base(401) } },
        "x-scenes": { a: { bindings }, b: { bindings } },
      },
      steps: [{ id: "one" }, { id: "two" }],
    },
    base: base(11),
    steps: [
      { tracks: [], durationMs: 700 },
      {
        transition: { type: "fade", base: base(201) },
        tracks: [],
        durationMs: 400,
      },
    ],
    stops: [
      { sceneId: "a", stepIndex: 0 },
      { sceneId: "a", stepIndex: 1 },
      { sceneId: "b", stepIndex: 0 },
    ],
  };
  const d = new Deck(plan),
    x = initExplore(plan, 2),
    issues: string[] = [];
  const final = d.sample(2, 400);
  assert.equal(final.clock?.progress, 0);
  assert.equal(final.clock?.stepMs, 0);
  const landed = liveFrame(plan, final, x.local, x, issues, 1280, 720);
  assert.equal(landed.state.elements.label.y, 201);
  assert.equal(landed.state.elements.label.content, "0");
  const mix = liveBoundary(plan, d, 2, 200, x.local, x, issues, 1)?.mix;
  assert.equal(mix?.from.elements.label.y, 11);
  assert.equal(mix?.from.elements.label.content, "1");
  assert.equal(mix?.to.elements.label.y, 201);
  assert.equal(mix?.to.elements.label.content, "0");
  assert.equal(fieldReader(plan, base(999), "side")("label", "x", "base"), 401);
  assert.equal(
    fieldReader(plan, base(999), "side")("label", "x", "final"),
    999,
  );
  assert.equal(
    fieldReader(plan, base(999), "absent")("label", "x", "base"),
    undefined,
  );
  assert.equal(plan.base.elements.label.content, "raw");
  assert.deepEqual(issues, []);
});
