import { test } from "node:test";
import assert from "node:assert/strict";
import { detailLevel, PaintBudget } from "../engine/semantics";

test("semantic levels have separate rising and falling thresholds", () => {
  const c = { labelAt: 100, detailAt: 140, hysteresis: 8 };
  assert.equal(detailLevel(101, c), "label");
  assert.equal(detailLevel(101, c, "overview"), "overview");
  assert.equal(detailLevel(108, c, "overview"), "label");
  assert.equal(detailLevel(99, c, "label"), "label");
  assert.equal(detailLevel(91, c, "label"), "overview");
  assert.equal(detailLevel(145, c, "label"), "label");
  assert.equal(detailLevel(135, c, "detail"), "detail");
  assert.equal(detailLevel(130, c, "detail"), "label");
  assert.equal(detailLevel(600, c, "overview"), "detail");
});
test("paint budget ignores quiet periods and sheds effects in successive slow windows", () => {
  const b = new PaintBudget();
  for (let i = 1; i < 40; i++) b.sample(1000 * i);
  assert.equal(b.quality, 0);
  for (let i = 1; i < 160; i++) b.sample(50000 + i * 16);
  assert.equal(b.quality, 0);
  for (let i = 0; i < 3; i++) {
    for (let j = 0; j <= 15; j++) b.sample(60000 + i * 3000 + j * 100);
    assert.equal(b.quality, i + 1);
  }
});
test("recovery needs sustained headroom, with a gap between thresholds", () => {
  const budget = new PaintBudget();
  let now = 1;
  const run = (step: number, count: number) => {
    for (let i = 0; i < count; i++) budget.sample((now += step));
  };
  run(100, 16);
  assert.equal(budget.quality, 1);
  run(16, 200);
  assert.equal(budget.quality, 1);
  run(32, 90);
  assert.equal(budget.quality, 1);
  run(16, 400);
  assert.equal(budget.quality, 0);
});
