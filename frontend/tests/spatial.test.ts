import test from "node:test";
import assert from "node:assert/strict";
import {
  poseFor,
  poseState,
  spatialOps,
  rootSelection,
  type SpaceOptions,
} from "./reference/spatial";
import type { State } from "./reference/plan";
const source: State = {
  camera: {
    x: 200,
    y: 100,
    zoom: 1.75,
    perspective: 1000,
    tiltX: 33,
    tiltY: 19,
    roll: -21,
  },
  elements: {
    shelf: { id: "shelf", type: "group", x: 5, z: 17.375 },
    child: { id: "child", type: "text", parentId: "shelf", z: 1 },
    face: {
      id: "face",
      type: "shape",
      x: 123,
      z: 20,
      rotateX: 25,
      backContent: "back",
    },
    end: { id: "end", type: "shape", x: -14, z: -8.125 },
  },
  order: ["shelf", "child", "face", "end"],
};
const ids = source.order;
const pose = (opts: Partial<SpaceOptions>) =>
  poseFor(source, 400, 200, { ids, action: "explode", spacing: 100, ...opts });
test("spreading a group moves the root once and restores the original local depth", () => {
  assert.deepEqual(rootSelection(source, ids), ["shelf", "face", "end"]);
  const { to, before } = pose({});
  const next = poseState(source, to);
  assert.equal(next.elements.shelf.z, 17.375);
  assert.equal(next.elements.end.z, 191.875);
  assert.equal(next.elements.child, source.elements.child);
  assert.deepEqual({ ...poseState(next, before).elements }, source.elements);
  assert.equal(pose({ centered: true }).to.elements.shelf.z, -82.625);
  assert.equal(pose({ axis: "x", reverse: true }).to.elements.end.x, -114);
});
test("stack is absolute and peel staggers movement in author order", () => {
  const stack = pose({ action: "stack", reverse: true });
  assert.deepEqual(
    Object.values(stack.to.elements).map((o) => o.z),
    [0, 100, 200],
  );
  const peeled = pose({ action: "peel", spacing: -9 });
  assert.equal(peeled.to.elements.shelf.z, 8.375 - 9);
  const ops = spatialOps(
    { action: "peel", ids },
    peeled.to,
    500,
    "linear",
    "demo",
  );
  assert.deepEqual(
    ops.map((o) => o.at),
    [0, 360, 720],
  );
  assert.equal(new Set(ops.map((o) => o.op_id)).size, 3);
});
test("flip installs the back face before rotating and camera presets do not mutate the input", () => {
  const opts: SpaceOptions = {
    ids: ["face"],
    action: "flip",
    axis: "x",
    back: "new",
  };
  const needle = pose(opts);
  const ops = spatialOps(opts, needle.to, 250, "linear", "turn");
  assert.deepEqual(ops[0].set, { backContent: "new" });
  assert.equal(ops[1].set.rotateX, 205);
  assert.equal(ops[1].anim.axis, "X");
  assert.equal(needle.before.elements.face.backContent, "back");
  const reset = pose({ action: "front" });
  const next = poseState(source, reset.to);
  assert.equal(next.camera.tiltX, 0);
  assert.equal(next.camera.zoom, 1.75);
  assert.deepEqual(poseState(next, reset.before).camera, source.camera);
  assert.equal(source.camera.tiltX, 33);
});
