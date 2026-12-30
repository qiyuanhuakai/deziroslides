import { test } from "node:test";
import assert from "node:assert/strict";
import {
  TileIndex,
  nearestSnap,
  visibleChapters,
  playbackMap,
  pageMap,
  inView,
  fit,
  bounds,
  zoomAt,
} from "../engine/atlas";
import { Journey, localTimeline } from "./reference/journey";
import type { Plan } from "./reference/plan";

test("sparse frame tiles retain a local origin at very large coordinates", () => {
  const pages = Array.from({ length: 100 }, (_, i) => ({
    id: "t" + i,
    title: "Item " + i,
    sceneId: "s" + i,
    frame: { x: -1e11 + 1400 * (i % 10), y: 1e11 + 820 * Math.floor(i / 10) },
  }));
  const doc = {
    slides: pages,
    sections: [
      {
        id: "a",
        slideIds: pages.slice(0, 50).map((p) => p.id),
        spaceCollapsed: true,
        spaceOverviewId: "t5",
      },
      {
        id: "b",
        spaceParentId: "a",
        slideIds: pages.slice(50).map((p) => p.id),
      },
    ],
  };
  const tiles = pageMap(doc),
    index = new TileIndex(tiles);
  assert.equal(tiles.length, 100);
  assert.equal(index.visible({ ...tiles[3], w: 800 }).length, 1);
  assert.equal(index.visible(bounds(tiles)).length, 100);
  const overview = visibleChapters(tiles, doc.sections);
  assert.equal(overview.length, 1);
  assert.equal(overview[0].collapsed, 100);
  assert.equal(overview[0].id, "t5");
  assert.deepEqual(nearestSnap(tiles[3], [tiles[4]], 1397, 0, 8), [1400, 0]);
  const a = fit(tiles[19], 900, 600);
  const corner = inView(tiles[19], a, 900, 600);
  const cam = zoomAt(a, 1.8, corner.x - 450, corner.y - 300);
  const b = inView(tiles[19], cam, 900, 600);
  assert(Math.hypot(b.x - corner.x, b.y - corner.y) < 0.01);
});
test("repeated route positions and a paused camera survive nested visits", () => {
  const ids = ["p1", "p2", "p1", "p3"];
  const p = {
    document: {
      meta: { "x-scenes": { p1: {}, p2: {}, p3: {} } },
      steps: ids.slice(1).map((_, j) => ({ id: "k" + j })),
    },
    stops: ids.map((key, i) => ({
      routeIndex: i,
      slideId: key,
      sceneId: key,
      stepIndex: 0,
      number: i + 1,
      title: key,
    })),
    steps: ids.slice(1).map(() => ({ durationMs: 450 })),
  } as unknown as Plan;
  const result = playbackMap(p);
  assert.equal(result.tiles.length, 3);
  assert.equal(result.rows[2].index, 2);
  const j = new Journey(p);
  let s = j.run({}, { type: "start", value: 2 }).data;
  s.status = "paused";
  s.positionMs = 156;
  s.view = { zoom: 1.5, center: [0.85, 0.4] };
  const visit = (e: object) => (s = j.run(s, { type: "event", event: e }).data);
  visit({ type: "visitPage", index: 0 });
  visit({ type: "visitPage", index: 1 });
  assert(!localTimeline(p, s.explore));
  visit({ type: "return" });
  assert.equal(s.explore.index, 0);
  visit({ type: "return" });
  assert.equal(s.explore.index, 2);
  assert.equal(s.positionMs, 156);
  assert.equal(s.view.zoom, 1.5);
  assert.equal(s.status, "paused");
  visit({ type: "visitPage", index: 99 });
  assert.equal(s.explore.problem, "OFF_ROUTE");
  assert.equal(s.explore.index, 2);
});
