import assert from "node:assert/strict";
import test from "node:test";
import { Deck, type Plan, type State, type Obj } from "../engine/plan";
import { styles, actions, type MotionAction } from "../engine/motion/types";
import {
  colorMix,
  curve,
  pathAt,
  staggered,
  dataStagger,
} from "../engine/motion/math";
import { ParticleBatch } from "../engine/motion/effects";
import { align } from "../engine/motion/shape";
import { chartDomain, dataPose, seriesFor } from "../engine/motion/data";
import { moment } from "../engine/motion/evaluate";
function plan(...actions: Obj[]): Plan {
  const camera = {
    x: 640,
    y: 360,
    zoom: 1,
    roll: 0,
    perspective: 800,
    tiltX: 0,
    tiltY: 0,
  };
  const order = ["a", "b", "c", "d"];
  const base: State = {
    order,
    camera,
    elements: Object.fromEntries(
      order.map((id, i) => [
        id,
        {
          id,
          type: "shape" as const,
          x: i * 100,
          y: i * 56,
          w: 60 + i * 5,
          h: 30,
          style: { bg: "#001c33" },
        },
      ]),
    ),
  };
  return {
    base,
    document: {
      meta: {},
      steps: actions.map((_, i) => ({ id: String(i), ops: [] })),
    },
    steps: actions.map((op, i) => ({
      durationMs: 500,
      tracks: [],
      motion: [
        {
          start: 0,
          end: 500,
          spec: {
            version: 1,
            id: "m" + i,
            targets: ["a"],
            ...op,
          } as MotionAction,
        },
      ],
    })),
  };
}
test("all styles and channels can be scrambled, serialized and reversed on one timeline", () => {
  assert.equal(Object.keys(actions).length, 52);
  assert.equal(actions.shapePath.channel, "shape");
  for (const [style, s] of Object.entries(styles)) {
    const p = plan(
      { ...s, style, kind: "float" },
      {
        ...s,
        style,
        kind: "path",
        path: [
          { x: 0, y: 0 },
          { x: 100, y: 350 },
          { x: 300, y: 30 },
        ],
      },
      { kind: "unfold", targets: ["a", "b", "c"], axis: "z", spacing: 55 },
      { kind: "camera.move", targets: [], camera: { x: 150, y: 50, zoom: 2 } },
      { kind: "camera.restore", targets: [] },
      { kind: "fadeOut" },
    );
    const d = new Deck(p);
    assert.equal(d.sample(0, 0).state.elements.a.visible, false);
    assert.equal(d.sample(1, 500).state.elements.a.visible, true);
    assert.equal(d.sample(2, 500).state.elements.a.x, 300);
    assert.equal(d.sample(3, 500).state.elements.a.z, -55);
    assert.deepEqual(d.sample(5, 500).state.camera, p.base.camera);
    assert.equal(d.sample(6, 500).state.elements.a.visible, false);
    const stable = d.sample(2, 267);
    for (const h of [24, 60, 120, 165])
      for (let i = 1; i <= 6; i++)
        for (let ms = 0; ms <= 500; ms += 1000 / h) d.sample(i, ms);
    assert.deepEqual(d.sample(2, 267), stable);
    assert.deepEqual(
      new Deck(JSON.parse(JSON.stringify(p))).sample(2, 267),
      stable,
    );
    assert.equal(p.base.elements.a.x, 0);
  }
});
test("motion curves clamp data and use arc length, keyed travel is explicit", () => {
  for (const ease of [
    "spring",
    "bezier",
    "inertia",
    "smooth",
    "smoother",
    "classic",
  ]) {
    for (const damping of [0.2, 20, 100]) {
      const a = {
        ease,
        damping,
        stiffness: 100,
        anticipation: 0.08,
        settle: 0.08,
      };
      assert.equal(curve(a, 0), 0);
      assert.equal(curve(a, 1), 1);
      for (let i = 0; i < 100; i++) {
        const x = curve(a, i * 0.01, true);
        assert.ok(x >= 0 && x <= 1);
      }
    }
  }
  assert.equal(staggered(1, 250, 4, 5, 500), 1);
  assert.equal(colorMix("#00ff0000", "#ff0000ff", 0.5), "#ff000080");
  const pts = [
    { x: 0, y: 0 },
    { x: 5, y: 0 },
    { x: 100, y: 0 },
  ];
  assert.equal(pathAt(pts, 0.5, "linear").x, 50);
  assert.equal(
    pathAt(
      pts.map((p, i) => ({ ...p, t: i / 2 })),
      0.5,
    ).x,
    5,
  );
  assert.ok(Math.abs(pathAt(pts, 0.25).x - 25) < 0.01);
});
test("timestamped paths preserve the incoming segment on ties and reverse seeks", () => {
  const track = (times: number[]) =>
    times.map((t, i) => ({ t, x: i * 10, y: 0 }));
  const timed = track([0, 0.1, 0.5, 0.5, 0.9, 1]);
  for (const t of [1, 0.5, 0.49, 0, 0.1, 0.75, 0.5, -1, 2]) {
    const i = Math.max(
      1,
      timed.findIndex((p) => p.t >= Math.max(0, Math.min(1, t))),
    );
    const a = timed[i - 1],
      b = timed[i];
    const x =
      a.x +
      (b.x - a.x) *
        Math.max(0, Math.min(1, (t - a.t) / Math.max(1e-7, b.t - a.t)));
    assert.equal(pathAt(timed, t).x, x);
  }
  assert.equal(pathAt(track([0, 0.8, 0.2, 1]), 0.4).x, 5);
  assert.equal(pathAt(track([0, 0.25, 0.5, 1]), 0.5).x, 20);
});
test("branch identities and source visibility are recovered on reverse seek", () => {
  const split = new Deck(
    plan(
      { kind: "split", to: ["b", "c"] },
      { kind: "merge", targets: ["b", "c"], to: "d" },
    ),
  );
  const before = split.sample(0, 0);
  assert.equal(before.state.elements.b.visible, false);
  assert.equal(split.sample(1, 250).state.elements.b.x, 50);
  assert.equal(split.sample(1, 500).state.elements.c.visible, true);
  assert.equal(split.sample(2, 500).state.elements.d.visible, true);
  assert.equal(split.sample(2, 500).state.elements.c.visible, false);
  assert.deepEqual(split.sample(0, 0), before);
  const cp = new Deck(plan({ kind: "copyTransform", to: "b" })).sample(1, 500);
  assert.notEqual(cp.state.elements.a.visible, false);
  assert.equal(cp.state.elements.b.visible, true);
});
test("keyed data, signed bars and missing values are independent of the projected length", () => {
  const rows = [
    { id: "east", values: { name: "A", v: -5 } },
    { id: "west", values: { name: "B", v: 23 } },
    { id: "north", values: { name: "C", v: null } },
  ];
  const o = {
    "x-dataset": { rows, columns: [{ id: "name" }, { id: "v", unit: "m" }] },
  };
  const data = seriesFor(o),
    domain = chartDomain(data);
  assert.equal(data[2].text, "–");
  assert.ok(Number.isNaN(data[2].v));
  assert.equal(domain.peak, 23);
  assert.ok(domain.min < 0 && domain.max >= 23);
  const sample = (i: number) =>
    dataPose(i, 3, data[i].v, domain, "bars", "cards", 1, 900, 500);
  assert.equal(sample(0).y, sample(1).y);
  assert.ok(sample(0).height < 0);
  assert.ok(sample(1).height > 0);
  rows[0].values.v = 55;
  rows.reverse();
  assert.equal(chartDomain(seriesFor(o)).peak, 55);
  assert.equal(seriesFor(o)[2].id, "east");
  rows.push(rows[2]);
  assert.equal(seriesFor(o).at(-1)?.duplicate, true);
});
test("closed subpaths normalize seam and winding, and open contours never match rings", () => {
  const points = [
    { x: 0, y: 0 },
    { x: 10, y: 0 },
    { x: 10, y: 10 },
    { x: 0, y: 10 },
  ];
  const left = { points, closed: true },
    right = { points: points.slice().reverse(), closed: true };
  const result = align(left, right, 16);
  assert.ok(result);
  assert.deepEqual(result.left, result.right);
  assert.equal(align(left, { ...right, closed: false }), undefined);
});
test("seeded particle trails preserve geometry through changes in sampling rate", () => {
  const p = plan({ kind: "particles", seed: 99, count: 2000, trail: 0.1 });
  const sample = (t: number) => {
    const batch = new ParticleBatch();
    batch.emit(moment({ ...p.steps[0].motion![0], index: 1 }, 1, t), (u) => ({
      x: 1000 * u,
      y: Math.sin(u) * 40,
    }));
    assert.ok(batch.count > 2000);
    return batch.data;
  };
  const before = sample(300);
  assert.notDeepEqual(before, sample(420));
  assert.deepEqual(before, sample(300));
});

test("delay reads the target's keyed pose and catches up at the stop", () => {
  const p = plan({
    kind: "path",
    ease: "linear",
    path: [
      { x: 0, y: 0, w: 60, h: 30 },
      { x: 500, y: 250, w: 90, h: 60 },
    ],
  });
  p.steps[0].motion!.push({
    start: 0,
    end: 500,
    spec: {
      kind: "follow",
      id: "f",
      version: 1,
      targets: ["b"],
      followId: "a",
      lagMs: 100,
      ease: "linear",
      origin: { x: 20, y: 0 },
    },
  });
  const deck = new Deck(p);
  const mid = deck.sample(1, 250).state.elements;
  assert.equal(mid.a.x, 250);
  assert.equal(mid.a.w, 75);
  assert.equal(mid.a.h, 45);
  assert.equal(mid.b.x, 135); // half way from 100 towards the pose at 150, plus a 20-unit offset
  assert.equal(deck.sample(1, 500).state.elements.b.x, 520);
  assert.deepEqual(deck.sample(1, 250).state.elements, mid);
  assert.equal(deck.sample(0, 0).state.elements.b.x, 100);
});
test("an explicit return match never hides its source before the first action", () => {
  const d = new Deck(
    plan(
      { kind: "transform", to: "b" },
      { kind: "match", targets: ["b"], to: "a" },
    ),
  );
  assert.notEqual(d.sample(0, 0).state.elements.a.visible, false);
  assert.equal(d.sample(0, 0).state.elements.b.visible, false);
  assert.equal(d.sample(1, 500).state.elements.b.visible, true);
  assert.equal(d.sample(2, 0).state.elements.b.visible, true);
  assert.equal(d.sample(2, 500).state.elements.a.visible, true);
  assert.equal(d.sample(2, 500).state.elements.b.visible, false);
  const cp = new Deck(plan({ kind: "copyTransform", to: "c" }));
  assert.equal(cp.sample(1, 0).state.elements.c.visible, false);
});
test("radial projection stays continuous at the flat endpoint down to machine epsilon", () => {
  const data = seriesFor({
    "x-dataset": {
      columns: [{ id: "k" }, { id: "v" }],
      rows: [{ id: "i", values: { k: "alpha", v: 20 } }],
    },
  });
  const at = (r: number) =>
    dataPose(0, 10, 20, chartDomain(data), "radial", "bars", r, 1200, 700);
  for (const t of [Number.EPSILON, 1e-10, 1e-8, 1e-6]) {
    const a = at(t),
      b = at(0);
    assert.ok(Math.hypot(a.x - b.x, a.y - b.y) < 0.002);
  }
});

test("tabular anchors preserve source cells and a signed zero in the horizontal summary", () => {
  const d = chartDomain(
    seriesFor({
      "x-dataset": {
        columns: [{ id: "k" }, { id: "v" }],
        rows: [
          { id: "1", values: { v: -8 } },
          { id: "2", values: { v: 16 } },
        ],
      },
    }),
  );
  const cell = { key: [122, 91], value: [412, 91] } as const;
  const point = (n: number, r: number) =>
    dataPose(0, 2, n, d, "summary", "table", r, 820, 390, {
      key: [...cell.key],
      value: [...cell.value],
    });
  const t = point(-8, 0),
    left = point(-8, 1),
    right = point(16, 1);
  assert.equal(t.table, 1);
  assert.deepEqual([t.kx, t.ky], cell.key);
  assert.deepEqual([t.tx, t.ty], cell.value);
  assert.equal(left.angle, Math.PI / 2);
  assert.equal(left.x, right.x);
  assert.ok(left.height < 0 && right.height > 0);
  assert.equal(right.height, -2 * left.height);
  assert.equal(left.summary, 1);
  assert.equal(point(-8, 0.5).tx, (t.tx + left.tx) / 2);
  assert.equal(point(NaN, 1).height, 0);
});

test("splitting a spring with stagger and a concurrent legacy tween preserves every sample", () => {
  const a = plan({
    kind: "path",
    relativePath: true,
    targets: ["a", "b"],
    ease: "spring",
    staggerMs: 130,
    path: [
      { x: 0, y: 0 },
      { x: 240, y: 170 },
      { x: 50, y: 90 },
    ],
  });
  a.steps[0].tracks.push({
    id: "c",
    action: "update",
    opId: "op",
    start: 20,
    end: 400,
    patch: { x: 340 },
    anim: { type: "fade" },
  });
  const full = new Deck(a),
    b = structuredClone(a);
  b.steps[0].window = { offset: 231, ahead: 0, total: 500 };
  b.steps[0].durationMs = 269;
  b.steps.unshift({
    durationMs: 231,
    window: { offset: 0, total: 500, ahead: 1 },
    tracks: [],
  });
  const cut = new Deck(b);
  for (const t of [
    500,
    491,
    231,
    102,
    232,
    230,
    0,
    ...Array.from({ length: 501 }, (_, i) => i),
  ]) {
    const f = cut.sample(t > 231 ? 2 : 1, t > 231 ? t - 231 : t),
      ref = full.sample(1, t);
    assert.deepEqual(f.state, ref.state);
    assert.equal(f.timeMs, ref.timeMs);
  }
  assert.deepEqual(cut.sample(1, Infinity).state, cut.sample(2, 0).state);
  assert.equal(cut.sample(2, Infinity).state.elements.b.x, 150);
});
test("draft mute, retime and path handles never mutate saved cues or settled state", () => {
  const p = plan({
    kind: "path",
    ease: "linear",
    curve: "linear",
    path: [
      { x: 20, y: 0 },
      { x: 80, y: 10 },
    ],
  });
  p.steps[0].tracks.push({
    id: "c",
    action: "update",
    opId: "same",
    start: 20,
    end: 400,
    patch: { x: 340 },
  });
  const deck = new Deck(p);
  assert.equal(
    deck.draft(1, 500, [{ id: "m0", skip: true }]).state.elements.a.x,
    0,
  );
  assert.equal(
    deck.draft(1, 500, [{ id: "same", op: true, skip: true }]).state.elements.c
      .x,
    200,
  );
  assert.equal(
    deck.draft(1, 250, [{ id: "m0", end: 250 }]).state.elements.a.x,
    80,
  );
  assert.equal(deck.sample(1, 250).state.elements.a.x, 50);
  assert.equal(deck.sample(1, 500).state.elements.c.x, 340);
});

test("Data stagger is independent of dataset row order", () => {
  const a = { dataOrder: ["B", "A"], staggerMs: 500 };
  assert.equal(dataStagger(a, "B", 0.5, 1000), 1);
  assert.equal(dataStagger(a, "A", 0.5, 1000), 0);
  assert.equal(dataStagger(a, "B", 0.25, 1000), 0.5);
  assert.equal(dataStagger(a, "new", 0, 1000), 1);
});

test("entry visibility keeps stagger siblings, later exits and reverse seeks", () => {
  for (const kind of ["fade", "float", "reveal", "wipe"]) {
    const action = { kind, targets: ["a", "b"], staggerMs: 115 };
    const ref = new Deck(plan(action));
    const page = new Deck(
      plan(
        { ...action, "x-entryVisible": ["a"] },
        { kind: "fadeOut" },
        { kind: "fade" },
      ),
    );
    const before = page.sample(0, 0);
    assert.notEqual(before.state.elements.a.visible, false);
    assert.equal(before.state.elements.b.visible, false);
    assert.equal(page.sample(2, 500).state.elements.a.visible, false);
    assert.equal(page.sample(3, 500).state.elements.a.visible, true);
    for (const time of [0, 125, 240, 500, 78, 0]) {
      const actual = page.sample(1, time),
        base = ref.sample(1, time);
      assert.notEqual(actual.state.elements.a.visible, false);
      assert.equal(actual.fx.get("a")?.alpha, undefined);
      assert.equal(actual.motion?.has("a"), false);
      assert.deepEqual(actual.state.elements.b, base.state.elements.b);
      assert.deepEqual(actual.fx.get("b"), base.fx.get("b"));
      assert.deepEqual(
        actual.motion?.get("b")?.map((x) => x.r),
        base.motion?.get("b")?.map((x) => x.r),
      );
    }
  }
  for (const kind of [
    "write",
    "paragraphs",
    "levels",
    "rows",
    "columns",
    "trace",
    "mask",
    "line",
    "grow",
  ]) {
    const page = new Deck(
      plan({ kind, targets: ["a", "b"], "x-entryVisible": ["a"] }),
    );
    for (const [i, ms] of [
      [0, 0],
      [1, 100],
      [1, 500],
      [0, 0],
    ]) {
      const f = page.sample(i, ms);
      assert.equal(f.motion?.has("a"), false, kind);
      assert.equal(f.motion?.has("b"), true, kind);
    }
  }
});
