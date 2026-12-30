import { test } from "node:test";
import assert from "node:assert/strict";
import { suggestions, resolved } from "./reference/author/matches";
import { Deck, type State } from "./reference/plan";
import { planSteps, type Row } from "./reference/author/stops";
test("a stable ID is unique at both ends; similar names or geometry only yield suggestions", () => {
  const a = {
    id: "one",
    type: "shape",
    name: "Copy",
    x: 10,
    y: 10,
    w: 70,
    h: 30,
    continuityId: "key",
  };
  const b = { ...a, id: "two", x: 100 };
  assert.equal(resolved([], suggestions([a], [b]), [a], [b]).get("one"), "two");
  assert.equal(
    resolved(
      [{ slideId: "S", from: "one", to: "two", disabled: true }],
      suggestions([a], [b]),
      [a],
      [b],
    ).size,
    0,
  );
  const d = { ...b, id: "third" };
  const offers = suggestions([a], [b, d]);
  assert.equal(offers[0].ambiguous, true);
  assert.equal(resolved([], offers, [a], [b, d]).size, 0);
  const p = [{ slideId: "S", from: "one", to: "third" }];
  assert.equal(resolved(p, offers, [a], [b, d]).get("one"), "third");
  assert.equal(resolved(p, offers, [a], [b]).size, 0);
});
test("a page transition draws a single instance and interpolates crop and color without mutating either end", () => {
  function image(id: string, x: number, src: string): State {
    return {
      camera: {},
      order: [id],
      elements: {
        [id]: {
          id,
          type: "text",
          "x-kind": "image",
          "x-assetId": src,
          "x-crop": { x, width: 1 - x },
          x: x * 100,
          y: 10,
          w: 90,
          h: 90,
          style: { color: x ? "#fff" : "#000" },
        },
      },
    };
  }
  const first = image("a", 0, "file1"),
    second = image("b", 0.4, "file1");
  const make = (from: string, base = second) =>
    new Deck({
      base: first,
      document: { meta: {}, steps: [{ id: "intro", ops: [] }] },
      steps: [
        {
          durationMs: 600,
          tracks: [],
          transition: { base, type: "morph", matches: [{ from, to: "b" }] },
        },
      ],
    });
  const d = make("a"),
    mid = d.sample(1, 300);
  assert.deepEqual(mid.state.order, ["b"]);
  assert.equal(mid.state.elements.b["x-crop"].x, 0.2);
  assert.equal(mid.state.elements.b.style.color, "#808080ff");
  assert.equal(make("missing").sample(1, 300).mix?.pairs.size, 0);
  assert.equal(
    make("a", image("b", 0.4, "different")).sample(1, 300).mix?.pairs.size,
    0,
  );
  assert.deepEqual(mid.mix?.misses, []);
  assert.deepEqual(
    make("a", image("b", 0.4, "different")).sample(1, 300).mix?.misses,
    [["a", "b"]],
  );
  assert.deepEqual(d.sample(1, 0).state, first);
  assert.deepEqual(d.sample(1, 600).state, second);
  assert.deepEqual(mid, d.sample(1, 300));
});
test("with/after form one stop, entry goes first, handwritten steps stay addressable", () => {
  const row = (
    s: string,
    id: string,
    trigger: Row["action"]["trigger"],
    fixed = false,
  ): Row => ({
    step: s,
    fixed,
    name: id,
    action: { id, kind: "fade", version: 1, trigger, targets: [id] },
  });
  const steps = planSteps([
    row("a", "start", "click"),
    row("b", "second", "with"),
    row("c", "third", "after"),
    row("s", "intro", "enter"),
    row("hand", "last", "click", true),
    row("hand", "other", "after", true),
  ]);
  assert.equal(steps.length, 3);
  assert.ok(steps[0].enter);
  assert.equal(steps[1].actions.length, 3);
  assert.equal(steps[2].id, "hand");
  assert.equal(steps[2].actions.length, 2);
});
