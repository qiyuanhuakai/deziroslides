import assert from "node:assert/strict";
import test from "node:test";
import { firstFormula, inlineFormula } from "../engine/mathSource";
import type { Plan, Obj } from "../engine/plan";

function base(...items: Obj[]) {
  const order = items.map((_, i) => String(i));
  return {
    order,
    elements: Object.fromEntries(
      items.map((o, i) => [
        order[i],
        { id: order[i], type: "text" as const, ...o },
      ]),
    ),
    camera: {},
  };
}
const plan = (data: Obj): Plan => ({
  base: base(),
  steps: [],
  document: { meta: {}, steps: [] },
  ...data,
});
test("math preparation finds projected formulas and honors syntax at the correct time", () => {
  const source = String.raw`e^{i\theta}`;
  const page = base(
    { type: "text", content: "opening" },
    { "x-kind": "equation", "x-source": source, "x-data": { display: false } },
  );
  assert.deepEqual(
    firstFormula(plan({ steps: [{ transition: { base: page } }] })),
    { source, display: false, typst: false },
  );
  assert.deepEqual(
    firstFormula(
      plan({
        steps: [
          { span: [{ tracks: [{ patch: { content: "$Typst: x/y$" } }] }] },
        ],
      }),
    ),
    { source: " x/y", display: false, typst: true },
  );
  assert.deepEqual(
    firstFormula(
      plan({
        base: base({ content: "$$latex: C$$", style: { mathSyntax: "typst" } }),
      }),
    ),
    { source: " C", typst: false, display: true },
  );
  assert.equal(inlineFormula("$x$", true).typst, true);
});
test("opening plain slides never traverses notes, code, media or dense coordinates to warm math", () => {
  const p = plan({
    base: base(
      { content: "cost $4" },
      { "x-kind": "code", content: "$PWD$" },
      { "x-kind": "image", content: "$x$" },
      { "x-kind": "equation", content: "x".repeat(1025) },
    ),
    steps: [
      {
        tracks: [],
        get motion() {
          throw Error("motion scanned");
        },
      },
    ],
    get document() {
      return {
        meta: {
          get "x-assets"() {
            throw Error("metadata scanned");
          },
        },
        steps: [{ note: "$x$" }],
      };
    },
  });
  assert.equal(firstFormula(p), undefined);
});
