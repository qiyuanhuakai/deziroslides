import { test } from "node:test";
import assert from "node:assert/strict";
import {
  Deck,
  fork,
  emptyFrame,
  type Plan,
  type Timeline,
} from "./reference/plan";
import { comparison, modes, stagePosition } from "./reference/stages";
import { places, resolveLayout } from "./reference/motion/layout";
import { geometry } from "./reference/project";
import {
  constrain,
  constraintDrag,
  freezeLabel,
  placementOffset,
} from "./reference/constraints";
function plan(): Plan {
  const order = ["src", "label", "halo"];
  return {
    base: {
      order,
      elements: Object.fromEntries(
        order.map((id) => [
          id,
          { id, type: "shape" as const, x: 5, y: 3, w: 40, h: 10 },
        ]),
      ),
      camera: {
        x: 640,
        y: 360,
        perspective: 800,
        zoom: 1,
        roll: 0,
        tiltX: 0,
        tiltY: 0,
        "x-constraints": [
          {
            id: "tag",
            type: "follow",
            first: 0,
            last: 3,
            sourceIds: ["src"],
            targetId: "label",
            params: { dx: 30, dy: 3 },
          },
          {
            id: "circle",
            type: "follow",
            first: 0,
            last: 3,
            sourceIds: ["label"],
            targetId: "halo",
            params: { dx: -9, dy: 10 },
          },
        ],
      },
    },
    document: {
      meta: {},
      steps: [
        { id: "a", ops: [] },
        { id: "b", ops: [] },
      ],
    },
    steps: [105, 205].map((x): Timeline => ({
      durationMs: 500,
      tracks: [
        {
          id: "src",
          action: "update",
          start: 0,
          end: 500,
          patch: { x },
          anim: { type: "morph" },
        },
      ],
    })),
  };
}
test("constraint chains follow intermediate motion and never accumulate", () => {
  const d = new Deck(plan());
  const sample = d.sample(1, 250).state;
  assert.ok(sample.elements.src.x > 5 && sample.elements.src.x < 105);
  assert.equal(sample.elements.label.x, sample.elements.src.x + 30);
  assert.equal(sample.elements.halo.x, sample.elements.src.x + 21);
  d.sample(2, Infinity);
  d.sample(0, 0);
  assert.deepEqual(sample, d.sample(1, 250).state);
  assert.equal(d.plan.base.elements.label.x, 5);
});
test("multi-drag keeps a shared offset and moving only a follower adjusts it", () => {
  const s = new Deck(plan()).sample(0, 0).state;
  const preview = fork(s);
  const drag = constraintDrag(s, 0, { label: { x: 45, y: 6, w: 80 } }, preview);
  assert.deepEqual(drag.patches.label, { w: 80 });
  assert.deepEqual(drag.offsets.tag, { dx: 40 });
  assert.equal(
    constrain(emptyFrame(preview), 0, 1280, 720).state.elements.label.x,
    45,
  );
  const group = constraintDrag(s, 0, { src: { x: 15 }, label: { x: 45 } });
  assert.deepEqual(Object.keys(group.offsets), []);
  assert.deepEqual(Object.keys(group.patches), ["src"]);
});
test("condensed stops retain intermediate samples, final poses and seeking", () => {
  const p = plan(),
    full = new Deck(p);
  const d = new Deck({
    ...p,
    steps: [{ durationMs: 1000, tracks: [], span: p.steps }],
  });
  for (const t of [0, 125, 500, 875, 1000, 740, 200, Infinity]) {
    const frame = d.sample(1, t);
    assert.deepEqual(
      frame.state,
      full.sample(t < 500 ? 1 : 2, t < 500 ? t : t - 500).state,
    );
  }
});
test("five stable keys use a balanced 3 + 2 arrangement", () => {
  const views = ["a", "b", "c", "d", "e"].map((id) => ({ id }));
  const grid = places({ views }, 1280, 720, "grid");
  assert.equal(grid.size, 5);
  const [a, b, c, d, e] = Array.from(grid.values());
  assert.equal(a.y, c.y);
  assert.equal(d.y, e.y);
  assert.ok(d.y > a.y + a.h && d.x > a.x && e.x < c.x && b.x > a.x + a.w);
  assert.ok(Math.abs((d.x + e.x + e.w) / 2 - 640) < 0.01);
});

test("inserting and moving a fifth view preserves a chosen pair and its local stage mappings", () => {
  const views = ["a", "b", "c", "d"].map((id, i) => ({
    id,
    sceneId: "source" + id,
    stages: { phase: i % 2 },
  }));
  const scene = { views, mode: "pair", initialViewIds: ["c", "b"] };
  const old = comparison(scene);
  const extra = { id: "e", sceneId: "sourcee", stages: { phase: 0 } };
  const next = {
    ...scene,
    views: [extra, views[2], views[1], views[3], views[0]],
  };
  const chosen = comparison(next);
  assert.deepEqual(chosen.active, old.active);
  assert.deepEqual(modes(next, "pair", old.active), ["c", "b"]);
  const grid = resolveLayout(next, chosen, undefined, 1280, 720);
  assert.deepEqual(
    [...grid.keys()].filter((id) => grid.get(id)?.opacity === 1),
    ["c", "b"],
  );
  for (const v of views)
    assert.deepEqual(
      stagePosition(plan(), v.stages.phase, 0.4),
      stagePosition(
        plan(),
        next.views.find((a) => a.id === v.id)!.stages.phase,
        0.4,
      ),
    );
  const focus = { ...next, mode: "focus" };
  const spotlight = resolveLayout(
    focus,
    comparison(focus),
    undefined,
    1280,
    720,
  );
  assert.equal(spotlight.size, 5);
  assert.equal(spotlight.get("c")?.priority, 3);
  assert.ok(spotlight.get("e")!.w < spotlight.get("c")!.w);
});

test("binding a nested object preserves its offsets and a released screen anchor keeps its projected corners", () => {
  const s = plan().base;
  Object.assign(s.elements.halo, { x: 110, y: 62, scale: 1.4, rotateZ: 12 });
  Object.assign(s.elements.label, { parentId: "halo", x: 35, y: 22 });
  Object.assign(s.camera, {
    x: 80,
    y: 40,
    zoom: 1.7,
    roll: 4,
    tiltX: 12,
    tiltY: 17,
  });
  const layout = (type: string) => {
    s.camera["x-constraints"] = [
      {
        id: "rel",
        type,
        first: 0,
        last: 1,
        sourceIds: ["src"],
        targetId: "label",
        params: placementOffset(
          s,
          "label",
          "src",
          type === "anchor",
          1280,
          720,
        ),
      },
    ];
    return constrain(emptyFrame(s), 0, 1280, 720);
  };
  const follow = layout("follow").state;
  for (const k of ["x", "y"])
    assert.ok(Math.abs(follow.elements.label[k] - s.elements.label[k]) < 1e-6);
  const center = geometry(emptyFrame(s), 1280, 720)
    .get("label")!
    .point(0.5, 0.5);
  const attached = layout("anchor");
  const box = geometry(attached, 1280, 720).get("label")!;
  assert.ok(
    box.point(0.5, 0.5).every((v, i) => Math.abs(v - center[i]) < 1e-6),
  );
  const fixed = freezeLabel(attached.state, "label", 1280, 720);
  Object.assign(s.elements.label, {
    ...fixed,
    "x-screenFixed": true,
    "x-billboard": true,
  });
  delete s.camera["x-constraints"];
  const released = geometry(emptyFrame(s), 1280, 720).get("label")!;
  for (let k = 0; k < 4; k++)
    assert.ok(Math.abs(box.box[k] - released.box[k]) < 1e-6);
});
