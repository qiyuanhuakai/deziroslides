import test from "node:test";
import assert from "node:assert/strict";
import {
  WheelGate,
  paperLimit,
  unitView,
  zoomAt,
  type WheelIntent,
  type WheelSample,
  type WheelOptions,
} from "../engine/wheel";
const raw = (ys: number[], extras: Partial<WheelSample> = {}, offset = 0) =>
  ys.map((deltaY, i) => ({
    timeStamp: i * 9 + offset,
    deltaMode: 0,
    deltaX: 0,
    deltaY,
    ...extras,
  }));
const run = (events: WheelSample[], opt: WheelOptions = {}) => {
  const gate = new WheelGate();
  return events
    .map((e) => gate.read(e, opt))
    .filter(Boolean)
    .map((x) => x!.type);
};
test("mouse notches retain discrete intent across browser units", () => {
  for (const [mode, dy] of [
    [0, 100],
    [0, 120],
    [1, 3],
    [2, 1],
  ])
    assert.deepEqual(run(raw([dy, dy, dy, -dy], { deltaMode: mode })), [
      "next",
      "next",
      "next",
      "prev",
    ]);
  assert.deepEqual(run(raw([-100, 100]), { reverseWheel: true }), [
    "next",
    "prev",
  ]);
});
test("precision pad locks decay, changes direction, ignores jitter, horizontal and pinch tails", () => {
  const swipe = raw([1.1, 7, 16, 19, 23, 61.2, 28, 16, 12, 9, 4, -1, 3, 0.8]);
  assert.deepEqual(run(swipe), ["next"]);
  assert.deepEqual(
    run([
      ...swipe,
      ...raw([-12, -28, -23, -60], {}, 135),
      ...raw([-64], {}, 380),
    ]),
    ["next", "prev", "prev"],
  );
  assert.deepEqual(run(raw([1, -1, 3, 2, -8, 6, 10])), []);
  assert.deepEqual(run(raw([12, 70, 16], { deltaX: 85 })), []);
  assert.deepEqual(
    run([
      ...raw([45, 10]),
      ...raw([-6, -5], { ctrlKey: true }, 21),
      ...raw([6, 60, 12, 8], {}, 42),
      ...raw([60], {}, 271),
    ]),
    ["zoom", "zoom", "next"],
  );
  assert.deepEqual(run(raw([120], { altKey: true, ctrlKey: true })), ["zoom"]);
  assert.deepEqual(run(raw([-120], { altKey: true })), ["fan"]);
  assert.deepEqual(run(raw([-120]), { wheelZoom: true, spread: true }), [
    "fan",
  ]);
  assert.deepEqual(run(raw([-120]), { wheelZoom: true }), ["zoom"]);
  assert.deepEqual(run(raw([-120]), { spread: true }), ["prev"]);
  assert.deepEqual(
    new WheelGate().read(raw([3], { shiftKey: true, deltaMode: 1 })[0], {
      editor: true,
    }),
    { type: "pan", x: 60, y: 0 },
  );
});
test("the editor stops at each paper edge before selecting a page", () => {
  const limit = paperLimit(840, 720);
  assert.equal(limit, 116);
  assert.equal(paperLimit(550, 720), 0);
  for (const d of [-1, 1]) {
    const gate = new WheelGate();
    const read = (y: number, t: number): WheelIntent | undefined =>
      gate.read(raw([d * 100], {}, t)[0], {
        editor: true,
        editorPage: { y, limit },
        reverseWheel: true,
        wheelZoom: true,
      });
    assert.deepEqual(read(0, 0), { type: "pan", x: 0, y: d * 100 });
    assert.deepEqual(read(-d * 100, 15), { type: "pan", x: 0, y: d * 16 });
    assert.equal(read(-d * limit, 30)?.type, d === 1 ? "next" : "prev");
    assert.deepEqual(read(d * limit, 45), { type: "pan", x: 0, y: d * 100 });
  }
});

test("only vertical wheel intent turns editor pages, with one turn per trackpad swipe", () => {
  const opt = { editor: true, editorPage: { limit: 0, y: 0 } };
  assert.deepEqual(run(raw([2, 8, 25, 27, 48, 28, 16, -2, 3]), opt), ["next"]);
  assert.deepEqual(run(raw([3, 3, -3], { deltaMode: 1 }), opt), [
    "next",
    "next",
    "prev",
  ]);
  assert.deepEqual(run(raw([1, -1], { deltaMode: 2 }), opt), ["next", "prev"]);
  assert.deepEqual(run(raw([100], { shiftKey: true }), opt), ["pan"]);
  assert.deepEqual(run(raw([100], { deltaX: -150 }), opt), ["pan"]);
  assert.deepEqual(run(raw([100], { altKey: true }), opt), ["pan"]);
  assert.deepEqual(run(raw([100], { ctrlKey: true }), opt), ["zoom"]);
  assert.deepEqual(run(raw([100], { metaKey: true }), opt), ["zoom"]);
  assert.deepEqual(run(raw([120], {}), { editor: true }), ["pan"]);
  const gate = new WheelGate();
  assert.equal(gate.read(raw([75])[0], opt)?.type, "next");
  const nextPage = { editor: true, editorPage: { limit: 225, y: 225 } };
  assert.equal(gate.read(raw([49], {}, 18)[0], nextPage), undefined);
  assert.equal(gate.read(raw([27], {}, 218)[0], nextPage)?.type, "pan");
});

test("zoom preserves the pointer under repeated mixed factors and clamps exactly", () => {
  let v = unitView();
  for (const factor of [1.2, 1.3, 2, 0.8, 4]) {
    const hit = [0.22, 0.75],
      w = zoomAt(v, factor, hit);
    hit.forEach((p, i) =>
      assert.ok(
        Math.abs(
          (v.center[i] + (p - 0.5) / v.zoom - w.center[i]) * w.zoom + 0.5 - p,
        ) < 1e-8,
      ),
    );
    v = w;
  }
  assert.equal(v.zoom, 8);
  assert.deepEqual(zoomAt(v, 0.01, [0, 0]), unitView());
});
