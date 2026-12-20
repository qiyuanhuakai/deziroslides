import { test } from "node:test";
import assert from "node:assert/strict";
import { atMode, sequenceMove, timing } from "../editor/timing";

test("timeline timing controls preserve relative anchors and zero", () => {
  for (const at of [undefined, 0, 42, "<", "<<", "+=0", "<<+=350"]) {
    assert.equal(timing(...atMode(at)), at);
  }
});
test("moving a parallel effect to first position preserves its delay and leaves source intact", () => {
  const rows = [
    { op_id: "a", at: 20 },
    { op_id: "b", at: "<<+=45" },
    { op_id: "c", at: "<" },
  ];
  const next = sequenceMove(rows, 1, 0);
  assert.deepEqual(
    next.map((x) => x.op_id),
    ["b", "a", "c"],
  );
  assert.equal(next[0].at, 45);
  assert.equal(rows[1].at, "<<+=45");
  assert.equal(sequenceMove(rows, 2, 0)[0].at, 0);
  assert.equal(sequenceMove(rows, 2, 3), rows);
});
