// Rebuild public format fixtures in an empty directory. Rendering covers
// requires WebView2 or WebKitGTK and a display. IDs are fresh on each run.
import { execFileSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  writeFileSync,
  unlinkSync,
  rmdirSync,
} from "node:fs";
import { join, resolve } from "node:path";
import { tmpdir } from "node:os";

const [, , binary, out = "examples/dzs"] = process.argv;
if (!binary) throw Error("node scripts/dzs-samples.mjs APP [OUTPUT]");
const run = (...args) =>
  execFileSync(resolve(binary), args, {
    windowsHide: true,
    encoding: "utf8",
    timeout: 150000,
  });
const temp = mkdtempSync(join(tmpdir(), "dzs-samples-"));
const first = join(temp, "minimal.deziro.json");
const blue = "#173967",
  coral = "#D9492F",
  tint = "#7390A6";
const shape = (id, shape, x, y, w, h, bg) => ({
  id,
  type: "shape",
  shape,
  x,
  y,
  w,
  h,
  style: { bg, radius: 0 },
});
const text = (
  id,
  content,
  x,
  y,
  w,
  h,
  fontSize,
  color = blue,
  fontWeight = 500,
) => ({
  id,
  type: "text",
  x,
  y,
  w,
  h,
  content,
  style: {
    fontFamily: "system-ui",
    fontSize,
    color,
    fontWeight,
    lineHeight: 1.25,
  },
});
const doc = {
  schemaVersion: "2.0.0",
  meta: {
    title: "寻找中点 · Midpoint",
    viewport: { width: 1280, height: 720 },
    themeId: "linen",
  },
  themes: [
    { id: "linen", title: "Linen", background: "#F8F6EF", accent: coral },
  ],
  masters: [
    {
      id: "rule",
      title: "Ruler",
      elements: [
        shape("dash", "rect", 84, 77, 46, 6, coral),
        text("series", "GEOMETRY    /    01", 151, 65, 440, 37, 21, blue, 700),
        shape("rule_line", "rect", 84, 637, 1112, 2, "#CCD2D6"),
        text(
          "subject",
          "线段    /    LINE SEGMENT",
          84,
          657,
          800,
          38,
          19,
          tint,
          600,
        ),
      ],
    },
  ],
  sections: [{ id: "section_1", slideIds: ["midpoint"] }],
  slides: [
    { id: "midpoint", sceneId: "ruler", title: "寻找中点", masterId: "rule" },
  ],
  scenes: [
    {
      id: "ruler",
      base: {
        elements: [
          text(
            "question",
            "0 和 1 的中点在哪里？",
            80,
            136,
            1130,
            115,
            76,
            blue,
            700,
          ),
          shape("line", "rect", 160, 414, 960, 5, blue),
          ...Array.from({ length: 11 }, (_, i) =>
            shape(
              "tick" + i,
              "rect",
              158 + 96 * i,
              i % 5 === 0 ? 390 : 402,
              4,
              i % 5 === 0 ? 54 : 29,
              i % 5 === 0 ? blue : tint,
            ),
          ),
          text("a", "0", 145, 466, 80, 70, 41),
          text("b", "1", 1104, 466, 80, 70, 41),
          shape("marker", "ellipse", 136, 393, 48, 48, coral),
          text("position", "0.5", 600, 308, 160, 85, 52, coral, 700),
        ].map((el) => (el.id === "position" ? { ...el, opacity: 0 } : el)),
      },
      steps: [
        {
          id: "step_1",
          title: "沿线移动一半",
          ops: [
            {
              op_id: "move",
              action: "update",
              targetId: "marker",
              at: 0,
              set: { x: 616 },
              anim: { type: "morph", duration: 740 },
            },
            {
              op_id: "label",
              action: "update",
              targetId: "position",
              at: 660,
              set: { opacity: 1 },
              anim: { type: "morph", duration: 300 },
            },
          ],
        },
      ],
    },
  ],
};
mkdirSync(out, { recursive: true });
writeFileSync(first, JSON.stringify(doc, null, 2) + "\n");
const sample = (name) => join(out, name);
function create(name, ...args) {
  const path = sample(name);
  const result = JSON.parse(run(...args, path, "--json"));
  run("validate", path, "--full");
  if (result.previews < 2) throw Error("No rendered slide for " + name);
  console.log(name, result.kind, result.pageCount, result.previews);
}
try {
  create("minimal.dzs", "convert", first);
  create("minimal.dzst", "template", sample("minimal.dzs"));
  create("minimal.dzss", "extract", sample("minimal.dzs"), "--scene", "ruler");
  for (const name of ["traversal", "route", "geometry", "explore"])
    create(name + ".dzs", "convert", "examples/" + name + ".deziro.json");
} finally {
  unlinkSync(first);
  rmdirSync(temp);
}
