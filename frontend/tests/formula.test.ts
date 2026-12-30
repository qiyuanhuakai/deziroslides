import { test } from "node:test";
import assert from "node:assert/strict";
import { typstMath, inlineMath, formulaProblem } from "./reference/formula";
import katex from "katex";

test("Typst math source is explicit and remains separate from TeX", () => {
  assert.equal(inlineMath("a / b", false), "a / b");
  assert.equal(inlineMath("Typst: a / b", false), "\\frac{a}{b}");
  assert.equal(typstMath("$ (a+b)/c $", true), "\\frac{a + b}{c}");
  for (const source of [
    "sqrt(x^2 + y^2)",
    "lr((a/b))",
    "sum_(i=1)^n i",
    "mat(a,b; c,d)",
    "cases(x & x>=0, -x & x<0)",
    'x + "a & b_1"',
    '"温度" = 20',
    'op("argmax")',
    '"a # b % c"',
    '"a \\\" b"',
  ]) {
    const tex = typstMath(source, true);
    assert.ok(
      katex
        .renderToString(tex, {
          displayMode: true,
          output: "mathml",
          trust: false,
          throwOnError: true,
          strict: "ignore",
        })
        .includes("<math"),
    );
  }
});
test("Invalid Typst markup returns source positions and never evaluates code", () => {
  for (const s of [
    "sqrt(",
    "a /",
    "a ^",
    "a / / b",
    "/ x",
    '#read("test")',
    '"no end',
    "a /* b */",
    "a $ b",
    "a".repeat(8193),
    "(".repeat(49) + ")".repeat(49),
  ])
    assert.throws(() => typstMath(s, false));
  const raw = '"𐀀" + sqrt(';
  let pos = -1;
  try {
    typstMath(raw, false);
  } catch (err) {
    pos = formulaProblem(err, raw, raw, true).offset;
  }
  assert.equal(pos, Array.from(raw).length - 1);
});
