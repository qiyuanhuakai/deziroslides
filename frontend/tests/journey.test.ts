import "./boot";
import { test } from "node:test";
import assert from "node:assert/strict";
import { evaluate, resolveBindings } from "./reference/expressions";
import { Journey } from "./reference/journey";
import { Leader, validInput, validState } from "../overlay/protocol";
import type { Plan, Obj } from "./reference/plan";
import { stagePosition } from "./reference/stages";

function build(events: Obj[] = [], other: Obj = {}): Plan {
  const plan = {
    document: { meta: {}, steps: [{ id: "advance" }] },
    steps: [{ durationMs: 900 }],
    stops: [
      { key: "", sceneId: "root", stepId: "", stepIndex: 0, slideId: "page" },
      {
        key: "advance",
        sceneId: "root",
        stepId: "advance",
        stepIndex: 1,
        slideId: "page",
      },
    ],
  } as unknown as Plan;
  plan.document.meta = {
    "x-variables": [
      { id: "n", type: "number", initial: 0 },
      { id: "shared", type: "boolean", scope: "session" },
    ],
    "x-scenes": { root: { events }, sub: other },
    "x-subplans": { sub: { document: { steps: [], meta: {} }, steps: [] } },
  };
  return plan;
}
const set = (v: unknown) => ({
  type: "setVariable",
  variableId: "n",
  value: v,
});
const event = (id: string, type: string, ...actions: Obj[]) => ({
  id,
  on: { type },
  actions,
});
const click = { type: "event", event: { type: "activate", elementId: "a" } };

test("isolated previews follow declared page jumps, including local steps, without a return frame", () => {
  const p = build([
    event("go", "activate", {
      type: "jump",
      slideId: "other",
      stepId: "there",
    }),
  ]);
  delete p.stops;
  const meta = p.document.meta;
  meta["x-sceneId"] = "root";
  meta["x-previewTargets"] = { other: "sub" };
  const sub = meta["x-subplans"].sub;
  sub.document.steps = [{ id: "there" }];
  sub.steps = [{ durationMs: 1200 }];
  const j = new Journey(p);
  const initial = j.run({}, { type: "start" }).data;
  const r = j.run(initial, click).data;
  assert.equal(r.explore.problem, undefined);
  assert.equal(r.explore.stack.length, 0);
  assert.equal(r.explore.local.sceneId, "sub");
  assert.equal(r.explore.local.step, 1);
  assert.equal(r.positionMs, 1200);
  assert.equal(j.run(r, { type: "next" }).data.status, "ended");
  assert.equal(
    j.run(r, { type: "jump", value: 1 }).data.explore.local.sceneId,
    "root",
  );
  assert.equal(initial.explore.local.sceneId, "root");
});

test("browser leader freezes a mid-step exploration and restores the local snapshot, shared variables, timer and direction", () => {
  const child = {
    events: [
      event("inside", "enter", set(300), {
        type: "setVariable",
        variableId: "shared",
        value: true,
      }),
    ],
  };
  const p = build(
    [
      event("one", "enter", set(5)),
      event("two", "activate", { type: "openScene", sceneId: "sub" }),
    ],
    child,
  );
  const leader = new Leader(p, false, "sid");
  leader.state.timer.running = true;
  const start = (leader.state.sentAt = 0);
  leader.dispatch({ type: "next", inputId: "go" }, start);
  leader.dispatch({ ...click, inputId: "inspect" }, start + 380);
  leader.dispatch({ ...click, inputId: "inspect" }, start + 392);
  const seen = leader.snapshot(start + 540);
  assert.equal((seen.explore as any).stack.length, 1);
  assert.equal((seen.explore as any).local.vars.n, 300);
  leader.dispatch(
    { type: "event", event: { type: "return" }, inputId: "pop" },
    start + 590,
  );
  const current = leader.snapshot(start + 700);
  assert.equal(current.status, "paused");
  assert.equal(current.positionMs, 380);
  assert.equal(current.timer.valueMs, 700);
  assert.equal((current.explore as any).local.vars.n, 5);
  assert.equal((current.explore as any).shared.shared, true);
  assert.equal((seen.explore as any).stack.length, 1);
  assert.ok(validState(current, p));
  leader.dispatch({ type: "prev", inputId: "reverse" }, start + 800);
  assert.equal(leader.snapshot(start + 900).positionMs, 280);
  leader.dispatch({ type: "next", inputId: "forward" }, start + 900);
  assert.equal(leader.snapshot(start + 950).positionMs, 330);
  assert.ok(validInput({ ...click, inputId: "a".repeat(32) }));
  assert.ok(!validInput({ type: "event", inputId: "a".repeat(32) }));
});
test("guards read the same snapshot and sequential assignments see earlier actions", () => {
  const when = { op: "eq", var: "n", value: 0 };
  const plan = build([
    { ...event("one", "activate", set(6)), when },
    {
      ...event("two", "activate", set({ op: "add", args: [{ var: "n" }, 4] })),
      when,
    },
  ]);
  const j = new Journey(plan);
  let x = j.run({}, { type: "start" }).data;
  x = j.run(x, click).data;
  assert.equal(x.explore.local.vars.n, 10);
  const last = j.run(x, { type: "event", event: { type: "undo" } }).data;
  assert.equal(last.explore.local.vars.n, 0);
});
test("conflicting navigation and recursively selected objects roll back the entire batch", () => {
  const open = { type: "openScene", sceneId: "sub" };
  for (const [problem, events] of [
    [
      "MULTIPLE_NAVIGATION",
      [event("a", "activate", set(5), open), event("b", "activate", open)],
    ],
    [
      "EVENT_LOOP",
      [
        event("a", "activate", set(5), { type: "select", ids: ["a"] }),
        event("repeat", "selection", { type: "select", ids: ["b"] }),
      ],
    ],
    ["VARIABLE_TYPE", [event("a", "activate", set(8), set("bad"))]],
  ] as const) {
    const j = new Journey(build([...events]));
    const init = j.run({}, { type: "start" }).data;
    const result = j.run(init, click).data;
    assert.equal(result.explore.problem, problem);
    assert.equal(result.explore.local.vars.n, 0);
    assert.equal(result.explore.stack.length, 0);
    assert.equal(result.explore.undoDepth, 0);
    assert.deepEqual(result.explore.local.selected, []);
  }
});
test("binding dependencies, numeric data references, lazy conditions and fallback diagnostics", () => {
  const ctx = {
    vars: { shown: true },
    tables: { table: { rows: [{ id: "r", values: { col: "7.5" } }] } },
  };
  const issues: string[] = [];
  const output = resolveBindings(
    {
      bindings: [
        {
          targetId: "total",
          property: "x",
          expr: { op: "mul", args: [{ ref: "value.x" }, 2] },
        },
        {
          targetId: "value",
          property: "x",
          expr: {
            op: "if",
            args: [
              { var: "shown" },
              { datasetId: "table", rowId: "r", columnId: "col" },
              { var: "unknown" },
            ],
          },
        },
        {
          targetId: "bad",
          property: "text",
          expr: { op: "div", args: [1, 0] },
          fallback: "—",
        },
        { targetId: "missing", property: "visible", expr: { var: "missing" } },
      ],
    },
    ctx,
    issues,
  );
  assert.equal(output["total.x"], 15);
  assert.equal(output["bad.text"], "—");
  assert.equal(output["missing.visible"], false);
  assert.deepEqual(issues, [
    "DIVIDE_BY_ZERO bad.text",
    "MISSING_VALUE missing.visible",
  ]);
  assert.throws(() => evaluate({ var: "constructor" }, ctx), /MISSING_VALUE/);
  assert.throws(
    () => evaluate({ op: "eval", args: ["1+1"] }, ctx),
    /INVALID_OPERATOR/,
  );
  assert.equal(
    evaluate({ op: "contains", args: [["A", "C"], "C"] }, ctx),
    true,
  );
});
test("ranges use elapsed time rather than equal slices, and blank stages are explicit", () => {
  const plan = build();
  plan.steps.push({ durationMs: 100, tracks: [] });
  plan.document.steps.push({ id: "end", ops: [] });
  assert.deepEqual(stagePosition(plan, ["advance", "end"], 0.95), {
    step: 2,
    ms: 50,
  });
  assert.deepEqual(stagePosition(plan, [1, 2], 0.5), { step: 1, ms: 500 });
  plan.steps[0].durationMs = 0;
  assert.deepEqual(stagePosition(plan, [1, 1], 0.2), { step: 1, ms: 0 });
  assert.equal(stagePosition(plan, null, 1).missing, true);
});

test("authored controls use typed session state, step ranges and the declared event", () => {
  const p = build([
    event("run", "control", set(9)),
    event("another", "control", set(99)),
  ]);
  p.document.meta["x-scenes"].root.controls = [
    {
      id: "scale",
      kind: "slider",
      variableId: "n",
      min: 0,
      max: 10,
      step: 0.5,
    },
    { id: "go", kind: "button", eventId: "run" },
    { id: "show", kind: "switch", variableId: "shared" },
  ];
  const j = new Journey(p),
    start = j.run({}, { type: "start" }).data;
  const next = (s: typeof start, controlId: string, value?: unknown) =>
    j.run(s, { type: "event", event: { type: "widget", controlId, value } })
      .data;
  const a = next(start, "scale", 2.3);
  assert.equal(a.explore.local.vars.n, 2.5);
  const b = next(a, "go");
  assert.equal(b.explore.local.vars.n, 9);
  assert.equal(next(b, "scale", 20).explore.problem, "INVALID_RANGE");
  const c = next(b, "show", true);
  assert.equal(c.explore.shared.shared, true);
  const d = j.run(c, { type: "event", event: { type: "resetControls" } }).data;
  assert.equal(d.explore.local.vars.n, 0);
  assert.equal(d.explore.shared.shared, false);
  assert.equal(c.explore.local.vars.n, 9);
  assert.equal(start.explore.local.vars.n, 0);
  assert.equal(next(d, "unknown").explore.problem, "DANGLING_CONTROL");
});
