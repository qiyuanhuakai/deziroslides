import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { Deck, Obj } from "./reference/plan";
const cases = JSON.parse(
  execFileSync("go", ["run", "../cmd/conformance"], {
    input: readFileSync("../schema/conformance-tests/steps.json"),
    encoding: "utf8",
  }),
);
for (const c of cases)
  test(c.id, () => {
    if (c.error) {
      assert.equal(c.failure.code, c.error);
      return;
    }
    const deck = new Deck(c.plan);
    assert.deepEqual(JSON.parse(JSON.stringify(deck.states)), c.states);
    for (let i = c.expect.length; i > 0; i--) {
      const step = c.expect[i - 1];
      for (const { ms, display } of step.samples ?? []) {
        const state = deck.sample(i, ms).state;
        for (const [id, props] of Object.entries(display))
          for (const [key, v] of Object.entries(props as Obj))
            assert.equal(state.elements[id][key], v);
      }
      for (let k = 0; k < 100; k++) {
        deck.sample(i, 0);
        deck.sample(i, step.durationMs / 2);
        deck.sample(i, step.durationMs);
      }
    }
    assert.deepEqual(JSON.parse(JSON.stringify(deck.states)), c.states);
  });
