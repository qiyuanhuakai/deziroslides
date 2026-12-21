import test from "node:test";
import assert from "node:assert/strict";
import {
  WheelGate,
  unitView,
  zoomAt,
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
