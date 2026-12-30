import "./boot";
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { Deck, Journey, release, type Packet } from "../engine/browser";
import { invoke, openDocument } from "../engine/wasm";
import { vectorProgram } from "../engine/motion/shape";
const read = (name: string) =>
  readFileSync(new URL("../../" + name, import.meta.url));

test("WASM opens a local DZS archive without a desktop bridge", () => {
  const root = "examples/dzs/";
  for (const file of readdirSync(new URL("../../" + root, import.meta.url))) {
    if (!/\.dzs[st]?$/.test(file)) continue;
    const plan = openDocument(read(root + file));
    const d = new Deck(plan);
    for (let i = 0; i <= plan.steps.length; i++) {
      const ms = (plan.steps[i - 1]?.durationMs ?? 0) * 0.5;
      const frame = d.unpack(d.render(i, ms));
      assert.ok(frame.state.order);
      assert.equal(frame.packet.step, i);
      for (const list of frame.motion!.values())
        for (const m of list) assert.ok(m.a.kind);
    }
    release(plan);
  }
  assert.throws(() => openDocument(new Uint8Array([80, 75, 1])));
});
test("future and no-op parameter changes preserve all earlier WASM paint data", () => {
  const plan = openDocument(
    read("internal/engine/testdata/particle.deziro.json"),
  );
  assert.ok(!JSON.stringify(plan).includes("private-replay-note"));
  const deck = new Deck(plan),
    journey = new Journey(plan);
  const start = journey.run({}, { type: "start", value: 1, static: true }).data;
  const before = deck.render(1, 400, { explore: start.explore });
  assert.equal(before.state.elements.mass.x, 80);
  assert.match(before.state.elements.meter.content, /80\.0 px/);
  for (const value of [2000, 1000]) {
    const after = journey.run(
      { ...start, positionMs: 1000 },
      {
        type: "event",
        event: { type: "widget", controlId: "acceleration", value },
      },
    ).data;
    assert.equal(after.explore.problem, undefined);
    const options = { explore: after.explore };
    assert.ok(
      Math.abs(
        deck.render(1, 1400, options).state.elements.mass.x -
          (value === 2000 ? 1060 : 980),
      ) < 1e-9,
    );
    assert.deepEqual(deck.render(1, 400, options), before);
  }
  release(plan);
});
test("WASM formulas share one parser and error offsets", () => {
  const math = (source: string, typst = false) =>
    invoke<string>("math", 0, { source, typst, display: true });
  assert.match(math("a / b", true), /<mfrac/);
  assert.match(math("\\frac{a}{b}"), /<mfrac/);
  assert.throws(() => math('"𐀀" + sqrt(', true), { offset: 10 });
  assert.throws(() => math('#read("p")', true), { offset: 0 });
});

test("streamed WASM packets reconstruct full snapshots after seeks and dropped responses", () => {
  let panes = 0,
    reused = 0;
  for (const file of [
    "examples/explore.deziro.json",
    "examples/traversal.deziro.json",
    "internal/engine/testdata/glyphs.deziro.json",
  ]) {
    const data = read(file);
    const deck = new Deck(openDocument(data)),
      ref = new Deck(openDocument(data));
    let last: Packet | null = null;
    for (let i = 0; i <= deck.plan.steps.length; i++) {
      const total = deck.plan.steps[i - 1]?.durationMs ?? 0;
      for (const fraction of [0, 0.4, 0.4, 1, 0.6, 0]) {
        const ms = total * fraction;
        const expected = ref.render(i, ms);
        const next: Packet = deck.render(i, ms, {}, last);
        assert.ok(next.sequence);
        assert.equal(next.patch, undefined);
        const { sequence, ...rest } = next;
        assert.deepEqual(rest, expected, file + " step " + i + " at " + ms);
        if (next.panes?.some((v) => v.packet)) panes++;
        if (last && next.nodes.some((n, j) => last?.nodes[j] === n)) reused++;
        if (fraction === 1) {
          // Deliberately discard one response. The next request carries an
          // older receipt; the core must send a self-contained packet.
          deck.render(i, total * 0.13, {}, next);
        }
        last = next;
      }
    }
    release(deck.plan);
    release(ref.plan);
  }
  assert.ok(panes > 0);
  assert.ok(reused > 0);
});

test("seeded particle trails use an immutable, seekable binary draw buffer", () => {
  const src = JSON.parse(
    read("internal/engine/testdata/glyphs.deziro.json").toString(),
  );
  src.scenes[0].steps = [
    {
      id: "spark",
      ops: [],
      motion: [
        {
          id: "effect",
          kind: "particles",
          version: 1,
          targets: ["label"],
          seed: 99,
          count: 2000,
          trail: 0.1,
          durationMs: 800,
          path: [
            { x: 0, y: 20, t: 0 },
            { x: 500, y: 100, t: 0.1 },
            { x: 1000, y: 20, t: 1 },
          ],
        },
      ],
    },
  ];
  const deck = new Deck(openDocument(Buffer.from(JSON.stringify(src))));
  const sample = (t: number) => {
    const batch = deck.render(1, t).particles!;
    assert.ok(batch.count > 2000);
    assert.equal(batch.data.length, batch.count * 9);
    assert.ok(batch.data.every(Number.isFinite));
    return batch.data;
  };
  const first = sample(300);
  const copy = first.slice();
  assert.notDeepEqual(sample(420), copy);
  assert.deepEqual(sample(300), copy);
  assert.deepEqual(first, copy);
  assert.equal(deck.render(1, 800).particles, undefined);
  release(deck.plan);
});

test("paragraphs and table labels use shared easing, filters and explicit data order", () => {
  const req = (a: object, keys = ["b", "a", "new"]) => ({
    a,
    keys,
    raw: 0.25,
    r: 0.25,
    duration: 1000,
  });
  const masks = invoke<number[][]>("parts", 0, [
    req({ kind: "rows", dataOrder: ["a", "b"], staggerMs: 500 }),
    req({ kind: "paragraphs", ease: "linear", staggerMs: 250 }),
    req({ kind: "paragraphs", ease: "in", staggerMs: 250 }),
    req({ kind: "columns", columnId: "a" }),
  ]);
  assert.deepEqual(masks, [
    [0, 0.5, 1],
    [0.5, 0, 0],
    [0.125, 0, 0],
    [-1, 0.25, -1],
  ]);
});

test("binary transform and opacity records coexist with odd-sized particle batches", () => {
  const src = JSON.parse(
    read("internal/engine/testdata/glyphs.deziro.json").toString(),
  );
  const sc = src.scenes[0];
  const step = sc.steps[0];
  step.ops = [];
  for (let i = 0; i < 18; i++) {
    const id = "dot" + i;
    sc.base.elements.push({
      id,
      type: "shape",
      shape: "ellipse",
      x: 40 * i,
      y: 100,
      w: 20,
      h: 24,
    });
    step.ops.push({
      op_id: "edit" + i,
      action: "update",
      at: 0,
      targetId: id,
      set: i < 6 ? { opacity: 0.2 } : { x: i * 40 + 100, y: 200, w: 30, h: 21 },
      anim: { type: "morph", ease: "linear", duration: 800 },
    });
  }
  step.motion = [
    {
      id: "odd",
      kind: "particles",
      version: 1,
      targets: ["label"],
      seed: 111,
      count: 101,
      durationMs: 800,
    },
  ];
  const bytes = Buffer.from(JSON.stringify(src));
  const deck = new Deck(openDocument(bytes));
  const cold = new Deck(openDocument(bytes));
  let prev: Packet | null = null;
  let saved: Packet | undefined;
  let first: Packet | undefined;
  for (const ms of [100, 450, 330, 99, 790, 0, 501, 100]) {
    const options =
      ms === 450 || ms === 0
        ? { edit: { dot1: { opacity: 0 }, dot8: { z: 75 } } }
        : ms === 330
          ? { edit: { dot5: { z: -10 } } }
          : {};
    const result: Packet = deck.render(1, ms, options, prev);
    const { sequence, ...snapshot } = result;
    assert.deepEqual(snapshot, cold.render(1, ms, options));
    if (ms === 450) {
      assert.equal(result.nodes.at(-1)?.id, "dot8");
      assert.ok(!result.nodes.some((n) => n.id === "dot1"));
      assert.ok(result.nodes[0] === prev?.nodes[0]);
    }
    if (!prev) {
      saved = structuredClone(result);
      first = result;
    }
    assert.deepEqual(first, saved);
    prev = result;
  }
  assert.ok(first?.particles?.count);
  release(deck.plan);
  release(cold.plan);
});

test("shared SVG compiler aligns closed subpaths, keeps holes and falls back locally", () => {
  const svg = (s: string) => ({
    mediaType: "image/svg+xml",
    data: Buffer.from('<svg viewBox="0 0 10 10">' + s + "</svg>").toString(
      "base64",
    ),
  });
  const a = svg(
      '<path fill-rule="evenodd" d="M0 0 H10 V10 H0Z M2 2H8 V8 H2 Z"/><path d="M0 0L1 2"/>',
    ),
    b = svg(
      '<path d="M2 2V8 H8 V2Z"/><path fill-rule="evenodd" d="M10 10 V0 H0 V10Z M8 8 V2 H2 V8Z"/>',
    );
  const mapping = [
    { from: "0", to: "1" },
    { from: "1", to: "0" },
  ];
  const program = vectorProgram(a, b, mapping);
  assert.ok(program);
  assert.equal(program, vectorProgram(a, b, mapping));
  assert.equal(program.length, 3);
  assert.equal(program[0].loops.length, 2);
  assert.ok(program[0].evenOdd && program[1].fade && program[2].fade);
  for (const loop of program[0].loops) {
    assert.equal(loop.left.length, 96);
    for (const [i, p] of loop.left.entries()) {
      const q = loop.right![i];
      assert.ok(Math.hypot(p.x - q.x, p.y - q.y) < 1e-8);
    }
  }
  assert.ok(vectorProgram(a, b)![0].fade);
  assert.equal(vectorProgram(a)![0].loops[0].left.length, 4);
  assert.equal(
    vectorProgram(b, svg("<rect width='5' height='5'/><text>label</text>")),
    null,
  );
});
