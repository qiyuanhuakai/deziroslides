import "./boot";
import { test } from "node:test";
import assert from "node:assert/strict";
import { Leader } from "../overlay/protocol";
import type { Plan } from "./reference/plan";
import {
  proposedHold,
  readTimings,
  timingFormat,
  combineVisits,
} from "../engine/timing";
const plan = {
  document: {
    meta: {
      "x-scenes": {
        root: {
          events: [
            {
              id: "detail",
              on: { type: "activate" },
              actions: [{ type: "openScene", sceneId: "child" }],
            },
          ],
        },
        child: {},
      },
      "x-subplans": { child: { steps: [], document: { steps: [], meta: {} } } },
      "x-advanceMs": 1000,
    },
    steps: [
      { id: "one", advanceMs: 500 },
      { id: "two", advanceMs: 800 },
    ],
  },
  steps: [{ durationMs: 250 }, { durationMs: 0 }],
  stops: ["", "one", "two"].map((stepId, stepIndex) => ({
    slideId: "p1",
    stepId,
    stepIndex,
    sceneId: "root",
  })),
} as unknown as Plan;
test("offline automatic holds match the native leader through child, blackout, duplicate pause and final prompt", () => {
  const l = new Leader(plan, false, "timing");
  l.state.sentAt = 0;
  l.snapshot(10000);
  assert.equal(l.state.stepId, null);
  l.beginTiming(false, 10000);
  l.dispatch(
    { type: "event", inputId: "a", event: { type: "activate" } },
    10400,
  );
  assert.equal(l.snapshot(20000).remainingMs, 600);
  l.dispatch({ type: "event", inputId: "b", event: { type: "return" } }, 20000);
  l.dispatch({ type: "black", inputId: "c" }, 20100);
  l.dispatch({ type: "black", inputId: "d" }, 30100);
  l.dispatch({ type: "auto", inputId: "e" }, 30300);
  l.dispatch({ type: "auto", inputId: "e" }, 30350);
  assert.equal(l.snapshot(35000).remainingMs, 300);
  l.dispatch({ type: "auto", inputId: "resume" }, 35000);
  assert.equal(l.snapshot(35300).status, "playing");
  assert.equal(l.snapshot(35550).remainingMs, 500);
  assert.equal(l.snapshot(36049).remainingMs, 1);
  assert.equal(l.snapshot(36050).stepId, "two");
  assert.equal(l.snapshot(36850).status, "ended");
  assert.equal(l.snapshot(43000).status, "ended");
});
test("rehearsal captures per-stop dwell separately from movement and validates the import", () => {
  const l = new Leader(plan, false, "timing");
  l.beginTiming(true, 12000);
  l.dispatch({ type: "next", inputId: "a" }, 13500);
  l.snapshot(13750);
  l.dispatch(
    { type: "event", inputId: "b", event: { type: "activate" } },
    14250,
  );
  l.dispatch({ type: "event", inputId: "c", event: { type: "home" } }, 15250);
  l.dispatch({ type: "next", inputId: "d" }, 15500);
  l.dispatch({ type: "jump", inputId: "e", value: 0 }, 16000);
  assert.equal(JSON.stringify(l.snapshot(16200)).includes("visits"), false);
  const rows = l.pacing.finish(l.state);
  assert.equal(rows[0].elapsedMs, 1700);
  assert.equal(rows[0].visits, 2);
  assert.equal(rows[1].elapsedMs, 2000);
  assert.equal(rows[1].motionMs, 250);
  assert.equal(rows[2].elapsedMs, 500);
  assert.deepEqual(rows.map(proposedHold), [850, 1750, 500]);
  const grouped = combineVisits(rows.concat(rows[1]));
  assert.equal(grouped.length, 3);
  assert.equal(grouped[1].visits, 2);
  assert.equal(proposedHold(grouped[1]), 1750);
  const raw = (visits: unknown) =>
    JSON.stringify({ format: timingFormat, visits });
  assert.deepEqual(readTimings(raw(rows), plan.stops!), rows);
  assert.throws(
    () => readTimings(raw([...rows, rows[0]]), plan.stops!),
    /INVALID_TIMINGS/,
  );
  assert.throws(
    () => readTimings(raw([{ ...rows[0], motionMs: -1 }]), plan.stops!),
    /INVALID_TIMINGS/,
  );
  assert.throws(
    () => readTimings(raw(rows), plan.stops!.slice(0, 2)),
    /TIMING_MISMATCH/,
  );
});
