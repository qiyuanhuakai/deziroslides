import { test } from "node:test";
import assert from "node:assert/strict";
import { FrameStream } from "../engine/frames";
import type { FrameIR, PaintNode } from "../engine/frameIR";
const node = (id: string, alpha = 1): PaintNode => ({
  id,
  source: "s/" + id,
  kind: "text",
  alpha,
  z: 2,
  box: [4, 2, 8, 12],
});
const frame = (time: number, nodes: PaintNode[]): FrameIR => ({
  version: 1,
  width: 100,
  height: 80,
  scene: "s",
  step: 1,
  time,
  background: "#fff",
  nodes,
  issues: [],
});
const tick = () => new Promise((resolve) => setImmediate(resolve));
test("delta base is acknowledged, never an overwritten sample", async () => {
  const delivered: any[] = [];
  let next!: () => void;
  const stream = new FrameStream(
    (text) =>
      new Promise((resolve) => {
        delivered.push(JSON.parse(text));
        next = () => resolve("ok");
      }),
    () => assert.fail("unexpected fallback"),
  );
  stream.submit(frame(0, [node("a"), node("b")]), {});
  stream.submit(frame(10, [node("a", 0.5), node("b")]), {});
  stream.submit(frame(20, [node("a", 0.5), node("b")]), {});
  assert.equal(delivered.length, 1);
  next();
  await tick();
  assert.equal(delivered.length, 2);
  assert.deepEqual(delivered[1].nodes, [node("a", 0.5)]);
  assert.equal(delivered[1].time, 20);
  assert.equal(delivered[1].base, 1);
  assert.equal(delivered[1].order, undefined);
  next();
  await tick();
  stream.submit(frame(30, [node("b")]), {});
  assert.deepEqual(delivered[2].order, ["b"]);
  assert.deepEqual(delivered[2].nodes, []);
  next();
  await tick();
  stream.submit({ ...frame(0, [node("b")]), step: 0 }, {});
  assert.equal(delivered[3].base, 0);
  assert.deepEqual(delivered[3].nodes, [node("b")]);
  next();
});
test("surface failure stops all deltas and hands off once", async () => {
  let handoffs = 0;
  const stream = new FrameStream(
    async () => "web",
    () => {
      handoffs++;
    },
  );
  stream.submit(frame(1, []), {});
  stream.submit(frame(2, []), {});
  await tick();
  assert.equal(handoffs, 1);
  assert.equal(stream.closed, true);
});
