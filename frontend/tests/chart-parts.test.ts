import test from "node:test";
import assert from "node:assert/strict";
import { chartDraft, chartKey, chartSVG } from "./reference/chart";
import { datasetFrom } from "../engine/data";
const dataset = datasetFrom(
  [
    ["City", "Score", "Error"],
    ["Port", 32, 5],
    ["Bay", 24, 2],
    ["Hill", 23, 2],
  ].map((a) => a.map(String)),
  "sheet",
);
const baseline = { w: 700, h: 380, dataset };
test("editing uses one plot for hit geometry, overlays and exposed artwork", () => {
  const cfg = {
    series: ["c2"],
    x: "c1",
    title: "Stations",
    xTitle: "Area",
    yTitle: "Score",
    source: "Demo",
    note: "Spread",
    values: true,
    errorBars: true,
    errorColumn: "c3",
  };
  const draft = chartDraft({ ...baseline, config: cfg });
  assert.equal(draft.svg, chartSVG(baseline, dataset, cfg));
  const kinds = new Set(draft.parts.map((p) => p.kind));
  for (const k of [
    "chartTitle",
    "xAxis",
    "yAxis",
    "xTitle",
    "yTitle",
    "xTick",
    "yTick",
    "legend",
    "errorBar",
    "value",
    "grid",
    "plotArea",
    "chartArea",
    "point",
    "series",
    "note",
    "source",
  ])
    assert.ok(kinds.has(k), k);
  const key = chartKey("point", "c2", "r2"),
    title = chartKey("value", "c2", "r2");
  const edit = {
    ...cfg,
    partStyles: { [key]: { bg: "#ef1766" }, [title]: { dx: 17 } },
    labelOverrides: { [title]: "<not html>" },
  };
  const reordered = chartDraft({
    ...baseline,
    dataset: { ...dataset, rows: [...dataset.rows].reverse() },
    config: edit,
  });
  assert.equal(
    reordered.parts.find((p) => p.key === key)?.style?.bg,
    "#ef1766",
  );
  assert.equal(reordered.parts.find((p) => p.key === title)?.auto, "24");
  assert.match(reordered.svg!, /&lt;not html&gt;/);
  assert.equal(dataset.rows[1].values.c2, "24");
  const hide = chartDraft({
    ...baseline,
    config: edit,
    hide: title,
    hits: false,
  });
  assert.doesNotMatch(hide.svg!, /&lt;not html&gt;/);
  assert.equal(hide.parts.length, 0);
  assert.equal(chartDraft({ ...baseline, image: false }).svg, undefined);
});
test("series type changes preserve the user's keys, including nonrectangular marks", () => {
  const key = chartKey("point", "c2", "r1");
  const config = {
    x: "c1",
    series: ["c2"],
    partStyles: { [key]: { bg: "#cc2200", marker: "diamond" } },
  };
  const pie = chartDraft({
    ...baseline,
    config: { ...config, chartType: "pie", startAngle: 90 },
  });
  const arc = pie.parts.find((p) => p.key === key);
  assert.equal(arc?.shape, "arc");
  assert.equal(arc?.path?.[3], 0);
  const line = chartDraft({
    ...baseline,
    config: { ...config, chartType: "line", axisY: { step: 5, precision: 2 } },
  });
  assert.equal(line.parts.find((p) => p.key === key)?.shape, "diamond");
  assert.equal(line.parts.find((p) => p.key === key)?.style?.bg, "#cc2200");
  assert.match(line.svg!, />10.00</);
  const bad = chartDraft({
    ...baseline,
    config: { ...config, chartType: "scatter" },
  });
  assert.ok(bad.warnings.includes("noData"));
});
