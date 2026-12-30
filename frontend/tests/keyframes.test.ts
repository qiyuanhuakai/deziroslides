import assert from "node:assert/strict";
import test from "node:test";
import { Deck, type Obj, type Plan } from "./reference/plan";
import { applyKeys, sampleKeys } from "./reference/motion/keyframes";
import {
  properties,
  type MotionAction,
  type Property,
} from "../engine/motion/types";
import { expandPath } from "./reference/author/keyframes";
import { foldedClock, splitKey } from "./reference/author/splitKey";
import { makeRows } from "./reference/author/model";

const camera = {
  x: 500,
  y: 300,
  zoom: 1,
  roll: 0,
  tiltX: 0,
  tiltY: 0,
  perspective: 800,
};
function presentation(...actions: Obj[][]) {
  const base = {
    camera,
    order: ["a", "b"],
    elements: {
      a: {
        id: "a",
        type: "shape",
        x: 10,
        y: 20,
        w: 30,
        h: 40,
        style: { bg: "#ffaa00" },
      },
      b: { id: "b", type: "shape", x: 100, y: 140, w: 35, h: 45 },
    },
  };
  return {
    base,
    document: {
      meta: { viewport: { width: 1000, height: 600 } },
      steps: actions.map((_, i) => ({ id: String(i), ops: [] })),
    },
    steps: actions.map((group, j) => ({
      durationMs: 800,
      tracks: [],
      motion: group.map((a, i) => ({
        start: a.at ?? 0,
        end: a.end ?? 800,
        spec: {
          version: 1,
          id: "m" + j + "-" + i,
          targets: ["a"],
          ease: "linear",
          ...a,
        },
      })),
    })),
  } as unknown as Plan;
}
function keys(property: Property, from: unknown, to: unknown, extra: Obj = {}) {
  return {
    kind: "keyframes",
    property,
    keys: [
      { t: 0, value: from },
      { t: 1, value: to },
    ],
    ...extra,
  };
}
test("properties are allowlisted and resolve at arbitrary times without mutating earlier frames", () => {
  const p = presentation(
    [
      keys(
        "transform",
        { x: 0, y: 0, scale: 1, rotateZ: 0 },
        { x: 80, y: 160, scale: 2, rotateZ: 180 },
      ),
      keys("style.bg", "#000000", "#ffffff"),
      keys("visible", true, false),
      keys("anchor.offset", { x: 2, y: -2 }, { x: 10, y: 6 }),
      keys("opacity", 1, 0),
      keys(
        "camera.focus",
        { x: 500, y: 300 },
        { x: 300, y: 120 },
        { targets: [] },
      ),
      keys("camera.zoom", 1, 3, { targets: [] }),
    ],
    [keys("rotateZ", 180, 90)],
  );
  const before = JSON.stringify(p);
  const d = new Deck(p);
  const find = (ms: number) => d.sample(1, ms);
  assert.equal(d.sample(0, 0).state.elements.a.x, 10);
  const mid = find(400);
  const a = mid.state.elements.a;
  assert.deepEqual(
    [a.x, a.y, a.scale, a.rotateZ, a.style.bg, a.opacity, a.visible],
    [40, 80, 1.5, 90, "#808080ff", 0.5, true],
  );
  assert.deepEqual(mid.fx.get("a")?.labelOffset, { x: 6, y: 2 });
  assert.deepEqual(mid.state.camera, { ...camera, x: 400, y: 210, zoom: 2 });
  assert.equal(find(800).state.elements.a.visible, false);
  assert.equal(d.sample(2, 400).state.elements.a.rotateZ, 135);
  assert.equal(d.sample(2, 400).state.elements.a.x, 80);
  assert.deepEqual(find(400), mid);
  assert.equal(JSON.stringify(p), before);
  for (const [property, spec] of Object.entries(properties)) {
    const o: Obj = {},
      f = {};
    applyKeys(
      {
        ...keys(property as Property, spec.default, spec.default),
        id: "e",
        version: 1,
        targets: ["a"],
      } as MotionAction,
      0.5,
      o,
      f,
    );
    assert.ok(Object.keys(o).length + Object.keys(f).length > 0, property);
  }
  const obj: Obj = {};
  for (const property of [
    "__proto__",
    "constructor",
    "prototype",
    "style.__proto__",
    "style.private",
    "content",
  ]) {
    applyKeys(
      { property, keys: [{ t: 0, value: 9 }] } as unknown as MotionAction,
      0,
      obj,
    );
  }
  assert.deepEqual(obj, {});
});
test("outgoing interval tangents, exact stops, overshoot limits and discrete changes", () => {
  const r = [
    { t: 0, value: 0, ease: "hold" },
    { t: 0.4, value: 80, ease: "bezier", bezier: [0.5, 0, 0.5, 0] },
    { t: 1, value: 0 },
  ];
  assert.equal(sampleKeys("x", r, 0.399), 0);
  assert.equal(sampleKeys("x", r, 0.4), 80);
  assert.ok(Math.abs(Number(sampleKeys("x", r, 0.7)) - 70) < 0.001);
  assert.equal(
    sampleKeys(
      "style.bg",
      [
        { t: 0, value: "#ff000000" },
        { t: 1, value: "#0000ff" },
      ],
      0.5,
    ),
    "#0000ff80",
  );
  const d = new Deck(
    presentation([
      {
        ...keys("opacity", 0, 1),
        keys: [
          { t: 0, value: 0, ease: "bezier", bezier: [0.25, 8, 0.75, 8] },
          { t: 1, value: 1 },
        ],
      },
    ]),
  );
  assert.equal(d.sample(1, 400).state.elements.a.opacity, 1);
});
test("sorted lanes, additive deltas and stagger are deterministic before and after a seek", () => {
  const d = new Deck(
    presentation(
      [
        keys("position", { x: 0, y: 10 }, { x: 80, y: 90 }),
        keys("x", 0, 40, { blend: "add" }),
        keys("y", 40, 60, { at: 400, blend: "replace" }),
        keys("opacity", 1, 0.25, { targets: ["a", "b"], staggerMs: 200 }),
      ],
      [],
    ),
  );
  const at = (ms: number) => d.sample(1, ms).state.elements;
  assert.deepEqual([at(200).a.x, at(200).a.y], [30, 30]);
  assert.equal(at(100).b.opacity, 1);
  assert.deepEqual([at(600).a.x, at(600).a.y], [90, 50]);
  assert.equal(d.sample(2, 800).state.elements.a.x, 120);
  assert.equal(at(200).a.x, 30);
});
test("a planar preset expands only on request, preserving its exact timed or arc-length trajectory", () => {
  for (const route of [
    {
      path: [
        { x: 1, y: 1 },
        { x: 30, y: 92 },
        { x: 80, y: -45 },
        { x: 121, y: 50 },
      ],
    },
    {
      path: [
        { x: 1, y: 1 },
        { x: 30, y: 92 },
        { x: 80, y: -45 },
      ],
      curve: "linear",
    },
    {
      path: [
        { x: 1, y: 1, t: 0 },
        { x: 24, y: 23, t: 0.22 },
        { x: 29, y: 90, t: 1 },
      ],
    },
    {
      path: [
        { x: 9, y: 9 },
        { x: 9, y: 9 },
      ],
    },
  ]) {
    const preset = {
      id: "jump",
      version: 1,
      kind: "path",
      targets: ["a", "b"],
      staggerMs: 90,
      ease: "smooth",
      ...route,
    } as MotionAction;
    const before = JSON.stringify(preset);
    const expanded = expandPath(preset)!;
    assert.equal(JSON.stringify(preset), before);
    assert.deepEqual(expanded.preset.path, preset.path);
    const a = new Deck(presentation([preset])),
      b = new Deck(presentation([expanded]));
    for (const ms of [
      0,
      800,
      146,
      321,
      ...Array.from({ length: 101 }, (_, i) => i * 8),
    ]) {
      for (const id of ["a", "b"]) {
        const left = a.sample(1, ms).state.elements[id],
          right = b.sample(1, ms).state.elements[id];
        assert.ok(Math.hypot(left.x - right.x, left.y - right.y) < 1e-7);
      }
    }
    assert.equal(expandPath({ ...preset, locked: true }), undefined);
    assert.equal(
      expandPath({
        ...preset,
        path: [
          { x: 0, y: 1, z: 1 },
          { x: 2, y: 1, z: 3 },
        ],
      }),
      undefined,
    );
  }
  const a = makeRows(
    "keyframes",
    [],
    [],
    "en",
    false,
    [],
    { base: { camera } },
    { meta: {} },
  )[0].action;
  assert.deepEqual(a.targets, []);
  assert.equal(a.property, "camera.zoom");
});

test("Interval dynamics use local time and stop at authored values", () => {
  const keys = [
    { t: 0, value: 0, ease: "spring", stiffness: 145, damping: 9 },
    { t: 0.5, value: 20, ease: "inertia", inertia: 6 },
    { t: 1, value: 40 },
  ];
  assert.ok(Number(sampleKeys("x", keys, 0.14)) > 20);
  assert.ok(Number(sampleKeys("x", keys, 0.75)) > 35);
  assert.equal(sampleKeys("x", keys, 0.5), 20);
  assert.equal(sampleKeys("x", keys, 1), 40);
  assert.equal(sampleKeys("x", keys, 0), 0);
});

test("splitting a timed segment preserves both sides and exterior keys", () => {
  for (const easing of [
    { ease: "linear" },
    { ease: "hold" },
    { ease: "smooth" },
    { ease: "in" },
    { ease: "out" },
    { ease: "classic" },
    { ease: "inertia", inertia: 4 },
    { ease: "bezier", bezier: [0.12, 0.02, 0.78, 0.93] },
  ]) {
    const keys = [
      { t: 0, value: 0 },
      { t: 0.1, value: 20, ...easing },
      { t: 0.9, value: 80, ease: "spring" },
      { t: 1, value: 90 },
    ];
    const saved = JSON.stringify(keys);
    const result = splitKey("x", keys, easing.ease === "classic" ? 0.5 : 0.367);
    assert.equal(result.exact, true, easing.ease);
    assert.equal(result.index, 2);
    assert.equal(result.keys[0], keys[0]);
    assert.equal(result.keys[3], keys[2]);
    assert.equal(result.keys[4], keys[3]);
    assert.equal(JSON.stringify(keys), saved);
    for (let i = 0; i <= 700; i++) {
      const x = sampleKeys("x", keys, i / 700) as number;
      const y = sampleKeys("x", result.keys, i / 700) as number;
      assert.ok(
        Math.abs(x - y) < 0.0004,
        easing.ease + " time " + i + " Δ " + (x - y),
      );
    }
  }
});
test("a short split on a steep easing keeps slide-scale coordinates", () => {
  const keys = [
    { t: 0, value: 0 },
    {
      t: 0.14481282248161734,
      value: 10,
      ease: "bezier",
      bezier: [
        0.9784315186552703, 1.327383746067062, 0.36380257084965706,
        0.8785606968682259,
      ],
    },
    { t: 0.9658383940579369, value: 1250 },
    { t: 1, value: 550 },
  ];
  const split = splitKey("x", keys, 0.19394054144259598);
  assert.equal(split.exact, true);
  for (const time of [0.16, 0.20505103981122375, 0.5, 0.94]) {
    const before = Number(sampleKeys("x", keys, time));
    const after = Number(sampleKeys("x", split.keys, time));
    assert.ok(Math.abs(before - after) < 0.000001);
  }
});
test("the inserted value stays in channel coordinates and lossy splits are reported", () => {
  const pair = [
    { t: 0, value: { x: 1, y: 2 }, ease: "smooth" },
    { t: 1, value: { x: 25, y: 32 } },
  ];
  const vector = splitKey("position", pair, 0.25);
  assert.deepEqual(vector.keys[1].value, sampleKeys("position", pair, 0.25));
  for (const ease of ["spring", "smoother", "classic"]) {
    const r = splitKey(
      "x",
      [
        { t: 0, value: 10, ease },
        { t: 1, value: 50 },
      ],
      0.34,
    );
    assert.equal(r.exact, false);
    assert.notDeepEqual(r.before, r.after);
  }
  assert.equal(
    splitKey(
      "style.color",
      [
        { t: 0, value: "#000" },
        { t: 1, value: "#fff" },
      ],
      0.5,
    ).rounded,
    true,
  );
  assert.equal(foldedClock({ ease: "spring" } as MotionAction), true);
  assert.equal(foldedClock({ ease: "smooth" } as MotionAction), false);
  assert.throws(() => splitKey("position", pair, 1));
});
