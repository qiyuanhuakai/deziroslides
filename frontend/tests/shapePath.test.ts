import test from "node:test";
import assert from "node:assert/strict";
import { shapeAt, type ShapeKey } from "./reference/motion/shapePath";
import { buildShape } from "../engine/shapeGeometry";

function ring(g: number) {
  return [
    { x: g, y: g },
    { x: 1 - g, y: g },
    { x: 1 - g, y: 1 - g },
    { x: g, y: 1 - g },
  ];
}
const same = (a: number, b: number, epsilon = 0.001) =>
  assert.ok(Math.abs(a - b) < epsilon, a + " != " + b);
test("opposite winding, subpath order and first vertex preserve the cutout", () => {
  const outer = ring(0.04),
    inside = ring(0.3);
  const rotate = (p: typeof outer) => [p[1], p[0], p[3], p[2]];
  const a = [...outer, ...inside.map((p, j) => ({ ...p, move: j === 0 }))];
  const b = [
    ...rotate(inside),
    ...rotate(outer).map((p, j) => ({ ...p, move: j === 0 })),
  ];
  const k = [
    { t: 0, points: a, closed: true },
    { t: 1, points: b, closed: true },
  ];
  const source = JSON.stringify(k);
  const g = shapeAt(k, 0.5, 620, 275);
  assert.equal(g.points.length, 8);
  for (let i = 0; i < 4; i++) {
    same(g.points[i].x, outer[i].x);
    same(g.points[i].y, outer[i].y);
  }
  same(g.points[5].x, 0.3);
  same(g.points[5].y, 0.7);
  const geom = buildShape("freeform", 620, 275, g)!;
  assert.equal(geom.ops.filter((x) => x[0] === 4).length, 2);
  assert.equal(geom.ops.filter((x) => x[0] === 0).length, 2);
  assert.equal(geom.ports.length, 8);
  assert.deepEqual(
    buildShape("freeform", 620, 275, shapeAt(k, 1, 620, 275))!.ports,
    geom.ports,
  );
  assert.equal(JSON.stringify(k), source);
});
test("trim uses distance in slide units, including nonuniform cubic speed", () => {
  const make = (points: ShapeKey["points"]): ShapeKey[] => [
    { t: 0, points, trim: [0, 0] },
    { t: 1, points, trim: [0, 1] },
  ];
  const line = make([
    { x: 0, y: 0 },
    { x: 1, y: 0 },
    { x: 1, y: 1 },
  ]);
  const m = shapeAt(line, 0.5, 300, 100);
  same(m.points.at(-1).x, 2 / 3);
  same(m.points.at(-1).y, 0);
  const curve = make([
    { x: 0, y: 0, outX: 0, outY: 0 },
    { x: 1, y: 0, inX: 0, inY: 0 },
  ]);
  same(shapeAt(curve, 0.5, 1050, 500).points.at(-1).x, 0.5);
  assert.equal(shapeAt(curve, 0, 1050, 500).empty, true);
  const mid = shapeAt(curve, 0.33, 400, 400);
  assert.ok(mid.points[1].inX != null);
  same(mid.points.at(-1).x, 0.33);
});
test("unequal point counts split the cubic without moving its endpoints", () => {
  const a = { x: 0, y: 0, outX: 0.1, outY: 0.7 },
    b = { x: 1, y: 1, inX: 0.9, inY: 0.3 };
  const keys = [
    { t: 0, points: [a, b] },
    { t: 1, points: [b, { x: 0.5, y: 0.5 }, a] },
  ];
  const mid = shapeAt(keys, 0.2, 300, 100);
  assert.equal(mid.points.length, 3);
  same(mid.points[0].x, 0);
  same(mid.points[2].x, 1);
  same(mid.points[1].y, 0.5);
  assert.equal(buildShape("freeform", 300, 100, mid)!.ops[1][0], 3);
});
test("manual subpath correspondence overrides the nearest match", () => {
  const points = [
    { x: 0.2, y: 0 },
    { x: 0.2, y: 1 },
    { x: 0.8, y: 0, move: true },
    { x: 0.8, y: 1 },
  ];
  const keys = [
    { t: 0, points },
    { t: 1, points, order: [1, 0] },
  ];
  const m = shapeAt(keys, 0.5, 100, 100);
  same(m.points[0].x, 0.5);
  same(m.points[2].x, 0.5);
  assert.equal(m.points[2].move, true);
});
